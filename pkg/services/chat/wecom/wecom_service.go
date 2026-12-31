package wecom

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/internal/httpclient"
	"github.com/nicholas-fedor/shoutrrr/internal/redact"
	"github.com/nicholas-fedor/shoutrrr/internal/redact/configredact"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/standard"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	"github.com/nicholas-fedor/shoutrrr/pkg/util/jsonclient"
)

// Service sends notifications to WeCom.
type Service struct {
	// Standard provides logging and the other shared service functionality.
	standard.Standard

	// client holds the injected HTTP client and the default client.
	client httpclient.Holder

	// Config holds the webhook key and the mention lists.
	Config *Config
	// pkr reads and writes the config props by their query keys.
	pkr format.PropKeyResolver
}

// Constants for the WeCom service configuration and limits.
const (
	// apiURL is the webhook endpoint, formatted with the webhook key.
	apiURL = "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=%s"
	// maxLength is the most bytes the content of a text message can hold.
	maxLength = 2048
	// defaultTime is the send budget of WeCom.
	defaultTime = 30 * time.Second
)

// Error variables for the WeCom service.
var (
	// ErrLargeMessage indicates a message longer than [maxLength] bytes.
	ErrLargeMessage = fmt.Errorf("message exceeds the max length of %d bytes", maxLength)
	// ErrSendFailed indicates a failed request, an error the WeCom API
	// reported, or a reply without an error code.
	ErrSendFailed = errors.New("failed to send notification to WeCom")
	// ErrKeyRequired indicates a send whose params leave the webhook key
	// empty.
	ErrKeyRequired = errors.New("webhook key is required")
)

// Compile-time checks that Service implements the interfaces the router relies on.
var (
	_ types.Service          = (*Service)(nil)
	_ types.ContextSender    = (*Service)(nil)
	_ types.HTTPClientSetter = (*Service)(nil)
	_ types.ServiceTimeout   = (*Service)(nil)
)

// GetID returns the service identifier.
//
// Returns:
//   - string: the service scheme, [Scheme].
func (s *Service) GetID() string {
	return Scheme
}

// Initialize configures the service with a URL and logger.
//
// Parameters:
//   - serviceURL: the service URL.
//   - logger: the logger for service output.
//
// Returns:
//   - error: the error from reading the URL, such as [ErrEmptyKey] or
//     [ErrInvalidKey].
func (s *Service) Initialize(serviceURL *url.URL, logger types.StdLogger) error {
	s.SetLogger(logger)
	s.Config = &Config{}
	s.pkr = format.NewPropKeyResolver(s.Config)

	return s.Config.SetURL(serviceURL)
}

// Send delivers a notification message to WeCom.
//
// It delegates to [Service.SendContext] with [context.Background].
//
// Parameters:
//   - message: the message to send.
//   - params: optional overrides for configuration fields.
//
// Returns:
//   - error: [types.ErrServiceNotInitialized] before Initialize, a validation,
//     params, or send error.
func (s *Service) Send(message string, params *types.Params) error {
	return s.SendContext(context.Background(), message, params)
}

// SendContext delivers a notification message to WeCom. A context without a
// deadline is bounded by the budget that [Service.ServiceTimeout] reports.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - message: the message to send.
//   - params: optional overrides for configuration fields.
//
// Returns:
//   - error: [types.ErrServiceNotInitialized] before Initialize, a validation,
//     params, or send error, such as [ErrInvalidKey] for a key param with
//     characters a webhook key cannot have. A request error matches ctx's error
//     when ctx ends the request.
func (s *Service) SendContext(ctx context.Context, message string, params *types.Params) error {
	if s.Config == nil {
		return types.ErrServiceNotInitialized
	}

	if len(message) > maxLength {
		return ErrLargeMessage
	}

	ctx, cancel := httpclient.BoundContext(ctx, s.ServiceTimeout(params))
	defer cancel()

	config := *s.Config
	if err := format.ApplyParams(&s.pkr, &config, params); err != nil {
		return fmt.Errorf("updating params: %w", err)
	}

	if config.Key == "" {
		return ErrKeyRequired
	}

	// A key param replaces the URL's key, so it is validated here as well.
	if !isValidKey(config.Key) {
		return ErrInvalidKey
	}

	return s.doSend(ctx, config, message)
}

// ServiceTimeout reports the send budget of WeCom.
//
// Returns:
//   - time.Duration: [defaultTime], whatever the params.
func (*Service) ServiceTimeout(*types.Params) time.Duration {
	return defaultTime
}

// SetHTTPClient sets a custom HTTP client for the service. A nil client,
// including a nil *http.Client, selects the default client.
//
// Parameters:
//   - client: the HTTP client to use for requests, or nil for the default.
func (s *Service) SetHTTPClient(client types.HTTPClient) {
	s.client.Set(client)
}

// doSend posts the notification to the WeCom webhook of the config's key.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - config: the configuration for this send, with params applied.
//   - message: the message to send.
//
// Returns:
//   - error: the encoding or request error, or the error the WeCom API
//     reported.
func (s *Service) doSend(ctx context.Context, config Config, message string) error {
	req, err := jsonclient.NewRequest(ctx, http.MethodPost, fmt.Sprintf(apiURL, config.Key), getRequestBody(message, config))
	if err != nil {
		return err
	}

	resp, err := s.client.Client().Do(req)
	if err != nil {
		return fmt.Errorf("%w: making HTTP request: %w", ErrSendFailed, redact.URLError(err))
	}

	resp.Body = httpbody.Limit(resp.Body, resp.ContentLength)
	defer func() { _ = resp.Body.Close() }()

	return s.handleResponse(req, resp, &config)
}

// getRequestBody constructs the request body for the WeCom API, with each
// comma-separated mention list sent as one entry per user ID or mobile number.
//
// Parameters:
//   - message: the message text.
//   - config: the configuration for this send, with params applied.
//
// Returns:
//   - *RequestBody: the request body.
func getRequestBody(message string, config Config) *RequestBody {
	return &RequestBody{
		MsgType: "text",
		Text: TextContent{
			Content:             message,
			MentionedList:       splitMentions(config.MentionedList),
			MentionedMobileList: splitMentions(config.MentionedMobileList),
		},
	}
}

// splitMentions splits a comma-separated mention list into its entries, with
// the spaces around each entry trimmed and empty entries left out.
//
// Parameters:
//   - list: the comma-separated user IDs or mobile numbers, which may include @all.
//
// Returns:
//   - []string: the entries, or nil when the list has none.
func splitMentions(list string) []string {
	var mentions []string

	for mention := range strings.SplitSeq(list, ",") {
		if mention = strings.TrimSpace(mention); mention != "" {
			mentions = append(mentions, mention)
		}
	}

	return mentions
}

// handleResponse processes the API response and checks for errors.
//
// Parameters:
//   - req: the request, whose credentials are removed from the server's message.
//     Its context is passed to the log records.
//   - resp: the API response. At most [httpbody.MaxSize]+1 bytes of its body
//     are read.
//   - config: the config of the send, whose credentials are removed too.
//
// Returns:
//   - error: [ErrSendFailed] for an error status, or for a nonzero or missing
//     error code. Otherwise the error from decoding the body, which wraps
//     [httpbody.ErrTooLarge] for an oversized body.
func (s *Service) handleResponse(req *http.Request, resp *http.Response, config *Config) error {
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: unexpected status %s", ErrSendFailed, redact.Status(resp.StatusCode))
	}

	var response Response
	if err := httpbody.DecodeJSON(resp.Body, &response); err != nil {
		return fmt.Errorf("decoding response: %w", err)
	}

	// WeCom refuses a message with a success status too, so only the error code
	// tells an accepted message from a refused one.
	if response.ErrCode == nil {
		return fmt.Errorf("%w: no error code in the reply", ErrSendFailed)
	}

	if *response.ErrCode != 0 {
		return fmt.Errorf(
			"%w: server returned error code %d: %s",
			ErrSendFailed,
			*response.ErrCode,
			redact.ServerText(response.ErrMsg, req, configredact.Secrets(config)...),
		)
	}

	s.Debug(req.Context(), "notification sent")

	return nil
}

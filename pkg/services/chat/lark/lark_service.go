package lark

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/internal/httpclient"
	"github.com/nicholas-fedor/shoutrrr/internal/jsonopts"
	"github.com/nicholas-fedor/shoutrrr/internal/redact"
	"github.com/nicholas-fedor/shoutrrr/internal/redact/configredact"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/standard"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	"github.com/nicholas-fedor/shoutrrr/pkg/util/jsonclient"
)

// Service sends notifications to Lark.
type Service struct {
	// Standard provides logging and the other shared service functionality.
	standard.Standard

	// client holds the injected HTTP client and the default client.
	client httpclient.Holder

	// Config holds the host, the bot token, and the message options.
	Config *Config
	// pkr reads and writes the config props by their query keys.
	pkr format.PropKeyResolver
}

// Constants for the Lark service configuration and limits.
const (
	// hookPath is the path of the webhook endpoints. The escaped bot token
	// follows it.
	hookPath = "/open-apis/bot/v2/hook/"
	// maxBodySize is the most bytes a custom bot request body can hold, 20 KB.
	maxBodySize = 20 * 1024
	// defaultTime is the send budget of Lark.
	defaultTime = 30 * time.Second
)

// Hosts the custom bot webhooks are served from.
const (
	// larkHost is the host of Lark, the international service.
	larkHost = "open.larksuite.com"
	// feishuHost is the host of Feishu, the service in mainland China.
	feishuHost = "open.feishu.cn"
)

// Error variables for the Lark service.
var (
	// ErrInvalidHost indicates a host other than [larkHost] or [feishuHost].
	ErrInvalidHost = errors.New("invalid host, use 'open.larksuite.com' or 'open.feishu.cn'")
	// ErrNoPath indicates a service URL or send without the bot token.
	ErrNoPath = errors.New(
		"no path, path like 'xxx' in 'https://open.larksuite.com/open-apis/bot/v2/hook/xxx'",
	)
	// ErrLargeMessage indicates a request body larger than [maxBodySize] bytes.
	ErrLargeMessage = fmt.Errorf("message exceeds the max request body size of %d bytes", maxBodySize)
	// ErrMissingHost indicates a send whose configuration has no host.
	//
	// Deprecated: A send with a config without a host uses Lark's host, so no
	// send returns this error. It remains for callers that match it.
	ErrMissingHost = errors.New("host is required but not specified in the configuration")
	// ErrSendFailed indicates a failed request, an error status, or a reply
	// with an error code or without a code.
	ErrSendFailed = errors.New("failed to send notification to Lark")
	// ErrInvalidSignature indicates that the request signature could not be
	// computed.
	ErrInvalidSignature = errors.New("failed to generate valid signature")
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
//   - error: the error from reading the URL, such as [ErrInvalidHost] or
//     [ErrNoPath].
func (s *Service) Initialize(serviceURL *url.URL, logger types.StdLogger) error {
	s.SetLogger(logger)
	s.Config = &Config{}
	s.pkr = format.NewPropKeyResolver(s.Config)

	return s.Config.SetURL(serviceURL)
}

// Send delivers a notification message to Lark.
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

// SendContext delivers a notification message to Lark. A context without a
// deadline is bounded by the budget that [Service.ServiceTimeout] reports.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - message: the message to send.
//   - params: optional overrides for configuration fields.
//
// Returns:
//   - error: [types.ErrServiceNotInitialized] before Initialize, a validation,
//     params, or send error. A request error matches ctx's error when ctx ends
//     the request.
func (s *Service) SendContext(ctx context.Context, message string, params *types.Params) error {
	if s.Config == nil {
		return types.ErrServiceNotInitialized
	}

	// The encoded body is never shorter than the message, so a message over
	// the limit fails before it is encoded.
	if len(message) > maxBodySize {
		return ErrLargeMessage
	}

	config := *s.Config
	if err := format.ApplyParams(&s.pkr, &config, params); err != nil {
		return fmt.Errorf("updating params: %w", err)
	}

	if err := config.prepare(); err != nil {
		return err
	}

	ctx, cancel := httpclient.BoundContext(ctx, s.ServiceTimeout(params))
	defer cancel()

	return s.doSend(ctx, &config, message)
}

// ServiceTimeout reports the send budget of Lark.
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

// doSend sends the notification to Lark using the configured API URL.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - config: the configuration for this send, with the params applied.
//   - message: the message to send.
//
// Returns:
//   - error: a payload error, [ErrLargeMessage] for a request body over
//     [maxBodySize] bytes, or the send error.
func (s *Service) doSend(ctx context.Context, config *Config, message string) error {
	payload, sign, err := s.preparePayload(message, config)
	if err != nil {
		return err
	}

	// The limit applies to the encoded body, so the title, the link, and JSON
	// escapes count toward it.
	if len(payload) > maxBodySize {
		return ErrLargeMessage
	}

	return s.sendRequest(ctx, config, payload, sign)
}

// genSign generates a signature for the request using the secret and timestamp.
//
// The signature is the HMAC-SHA256 of an empty message, keyed with the
// timestamp and the secret joined by a newline, in base64.
//
// Parameters:
//   - secret: the custom bot's signing secret.
//   - timestamp: the request time, in Unix seconds.
//
// Returns:
//   - string: the signature.
//   - error: an error wrapping [ErrInvalidSignature].
func (s *Service) genSign(secret string, timestamp int64) (string, error) {
	stringToSign := fmt.Sprintf("%v\n%s", timestamp, secret)

	h := hmac.New(sha256.New, []byte(stringToSign))
	if _, err := h.Write([]byte{}); err != nil {
		return "", fmt.Errorf("%w: computing HMAC: %w", ErrInvalidSignature, err)
	}

	return base64.StdEncoding.EncodeToString(h.Sum(nil)), nil
}

// getRequestBody constructs the request body for the Lark API.
//
// Without a title the body is a text message. With one it is a post, with a
// "More Info" link when the config sets one. A secret adds the timestamp and
// the signature.
//
// Parameters:
//   - message: the message to send.
//   - config: the configuration for this send, with the title, link, and
//     secret.
//
// Returns:
//   - *RequestBody: the request body.
func (s *Service) getRequestBody(message string, config *Config) *RequestBody {
	body := &RequestBody{}

	if config.Secret != "" {
		ts := time.Now().Unix()
		body.Timestamp = strconv.FormatInt(ts, 10)

		sign, err := s.genSign(config.Secret, ts)
		if err != nil {
			sign = "" // Fallback to empty string on error
		}

		body.Sign = sign
	}

	if config.Title == "" {
		body.MsgType = MsgTypeText
		body.Content.Text = message
	} else {
		body.MsgType = MsgTypePost
		//nolint:exhaustruct_v5 // Item fields are populated inline; Link is optional
		content := [][]Item{{{Tag: TagValueTextContent, Text: message}}}

		if config.Link != "" {
			content = append(content, []Item{{Tag: TagValueLink, Text: "More Info", Link: config.Link}})
		}

		//nolint:exhaustruct_v5 // Post fields are populated inline; Zh is optional
		body.Content.Post = &Post{
			En: &Message{
				Title:   config.Title,
				Content: content,
			},
		}
	}

	return body
}

// handleResponse processes the API response and checks for errors.
//
// Parameters:
//   - req: the request, whose credentials are removed from the server's message.
//     Its context is passed to the log records.
//   - resp: the API response. At most [httpbody.MaxSize]+1 bytes of its body
//     are read.
//   - config: the config of the send, whose credentials are removed too.
//   - sign: the signature in the request's body, which is removed too. A weak
//     secret can be guessed from it.
//
// Returns:
//   - error: [ErrSendFailed] for an error status, or for a nonzero or missing
//     code. Otherwise the error from decoding the body, which wraps
//     [httpbody.ErrTooLarge] for an oversized body.
func (s *Service) handleResponse(req *http.Request, resp *http.Response, config *Config, sign string) error {
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: unexpected status %s", ErrSendFailed, redact.Status(resp.StatusCode))
	}

	var response Response
	if err := httpbody.DecodeJSON(resp.Body, &response); err != nil {
		return fmt.Errorf("decoding response: %w", err)
	}

	code, msg := response.Code, response.Msg
	if code == nil {
		code, msg = response.StatusCode, response.StatusMessage
	}

	// Lark refuses a message with a success status too, so only the code tells
	// an accepted message from a refused one.
	if code == nil {
		return fmt.Errorf("%w: no code in the reply", ErrSendFailed)
	}

	if *code != 0 {
		return fmt.Errorf(
			"%w: server returned code %d: %s",
			ErrSendFailed,
			*code,
			redact.ServerText(msg, req, append(configredact.Secrets(config), sign)...),
		)
	}

	s.Debug(req.Context(), "notification sent")

	return nil
}

// preparePayload constructs and marshals the request payload for the Lark API.
//
// Parameters:
//   - message: the message to send.
//   - config: the configuration for this send, with the title, link, and
//     secret.
//
// Returns:
//   - []byte: the JSON payload.
//   - string: the signature in the payload, or empty without a secret.
//   - error: the encoding error.
func (s *Service) preparePayload(message string, config *Config) ([]byte, string, error) {
	body := s.getRequestBody(message, config)

	data, err := json.Marshal(body, jsonopts.Default)
	if err != nil {
		return nil, "", fmt.Errorf("marshaling payload to JSON: %w", err)
	}

	return data, body.Sign, nil
}

// sendRequest performs the HTTP POST request to the Lark API and handles the response.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - config: the configuration for this send, with the host and the webhook token.
//   - payload: the JSON payload.
//   - sign: the signature in the payload, or empty.
//
// Returns:
//   - error: the request error, or the error the Lark API reported.
func (s *Service) sendRequest(ctx context.Context, config *Config, payload []byte, sign string) error {
	postURL := "https://" + config.Host + hookPath + url.PathEscape(config.Path)

	req, err := jsonclient.NewEncodedRequest(ctx, http.MethodPost, postURL, payload)
	if err != nil {
		return err
	}

	resp, err := s.client.Client().Do(req)
	if err != nil {
		return fmt.Errorf("%w: making HTTP request: %w", ErrSendFailed, redact.URLError(err))
	}

	resp.Body = httpbody.Limit(resp.Body, resp.ContentLength)
	defer func() { _ = resp.Body.Close() }()

	return s.handleResponse(req, resp, config, sign)
}

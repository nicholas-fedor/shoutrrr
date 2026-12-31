package googlechat

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/internal/httpclient"
	"github.com/nicholas-fedor/shoutrrr/internal/redact"
	"github.com/nicholas-fedor/shoutrrr/internal/redact/configredact"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/standard"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	"github.com/nicholas-fedor/shoutrrr/pkg/util/jsonclient"
)

// Service implements a Google Chat notification service.
type Service struct {
	// Standard provides logging and the other shared service functionality.
	standard.Standard

	// Config holds the webhook and the thread to post to.
	Config *Config
	// client holds the injected HTTP client and the default client.
	client httpclient.Holder
	// pkr applies send params to a copy of the config.
	pkr format.PropKeyResolver
}

// ErrUnexpectedStatus indicates an unexpected HTTP status code from the Google Chat API.
var ErrUnexpectedStatus = errors.New("google chat api returned unexpected http status code")

// Compile-time checks that Service implements the interfaces the router relies on.
var (
	_ types.Service          = (*Service)(nil)
	_ types.ContextSender    = (*Service)(nil)
	_ types.HTTPClientSetter = (*Service)(nil)
	_ types.ServiceTimeout   = (*Service)(nil)
)

// GetID returns the identifier for this service.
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
//   - error: the error from reading the URL, such as [ErrMissingKey],
//     [ErrMissingToken], or [ErrMissingPath].
func (s *Service) Initialize(serviceURL *url.URL, logger types.StdLogger) error {
	s.SetLogger(logger)

	s.Config = &Config{}
	s.pkr = format.NewPropKeyResolver(s.Config)

	return s.Config.SetURL(serviceURL)
}

// Send delivers a notification message to Google Chat.
//
// It delegates to [Service.SendContext] with [context.Background].
//
// Parameters:
//   - message: the message to send.
//   - params: per-send config keys, such as threadkey. Any other key is an
//     error.
//
// Returns:
//   - error: [types.ErrServiceNotInitialized] before Initialize, or the error
//     from the params, the config's checks, or the send. A non-success status
//     gives [ErrUnexpectedStatus].
func (s *Service) Send(message string, params *types.Params) error {
	return s.SendContext(context.Background(), message, params)
}

// SendContext delivers a notification message to Google Chat. A context
// without a deadline is bounded by the budget that [Service.ServiceTimeout]
// reports.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - message: the message to send.
//   - params: per-send config keys, such as threadkey. Any other key is an
//     error.
//
// Returns:
//   - error: [types.ErrServiceNotInitialized] before Initialize, or the error
//     from the params, the config's checks, or the send. A non-success status
//     gives [ErrUnexpectedStatus], and a request that ctx ends reports ctx's
//     error.
func (s *Service) SendContext(ctx context.Context, message string, params *types.Params) error {
	if s.Config == nil {
		return types.ErrServiceNotInitialized
	}

	config := *s.Config
	if err := format.ApplyParams(&s.pkr, &config, params); err != nil {
		return fmt.Errorf("updating config from params: %w", err)
	}

	if err := config.prepare(); err != nil {
		return err
	}

	ctx, cancel := httpclient.BoundContext(ctx, s.ServiceTimeout(params))
	defer cancel()

	payload := &JSON{Text: message, Thread: thread{ThreadKey: config.ThreadKey}}

	req, err := jsonclient.NewRequest(ctx, http.MethodPost, getAPIURL(&config), payload)
	if err != nil {
		return err
	}

	resp, err := s.client.Client().Do(req)
	if err != nil {
		return fmt.Errorf("sending notification to Google Chat: %w", redact.URLError(err))
	}

	resp.Body = httpbody.Limit(resp.Body, resp.ContentLength)
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		reply, err := httpbody.DecodeErrorReply[errorReply](resp.Body)

		return httpbody.RefusalError(ErrUnexpectedStatus, resp.StatusCode, redact.ServerText(reply.Error.Message, req, configredact.Secrets(&config)...), err)
	}

	return nil
}

// SetHTTPClient sets a custom HTTP client for the service. A nil client restores
// the default client.
//
// Parameters:
//   - client: the HTTP client to use for requests, or nil for the default.
func (s *Service) SetHTTPClient(client types.HTTPClient) {
	s.client.Set(client)
}

// getAPIURL constructs the webhook URL of a send.
//
// Google Chat ignores a thread key unless the URL names a reply option, so the
// option goes with every thread key.
//
// Parameters:
//   - config: the checked configuration of the send.
//
// Returns:
//   - string: the https webhook URL, with the key and token in its query.
func getAPIURL(config *Config) string {
	query := "key=" + url.QueryEscape(config.Key) + "&token=" + url.QueryEscape(config.Token)
	if config.ThreadKey != "" {
		query += "&messageReplyOption=" + config.MessageReplyOption.String()
	}

	apiURL := url.URL{
		Path:     config.Path,
		Host:     config.Host,
		Scheme:   "https",
		RawQuery: query,
	}

	return apiURL.String()
}

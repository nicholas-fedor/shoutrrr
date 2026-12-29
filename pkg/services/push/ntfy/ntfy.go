package ntfy

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/internal/httpclient"
	"github.com/nicholas-fedor/shoutrrr/internal/logging"
	"github.com/nicholas-fedor/shoutrrr/internal/meta"
	"github.com/nicholas-fedor/shoutrrr/internal/redact"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/standard"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	"github.com/nicholas-fedor/shoutrrr/pkg/util/jsonclient"
)

// Service sends notifications to ntfy.
type Service struct {
	// Standard provides logging and the other shared service functionality.
	standard.Standard

	// Config holds the server, the topic, the credentials, and the message
	// options.
	Config *Config

	// client holds the injected HTTP client and the default clients. A send
	// that skips certificate verification uses the insecure default client.
	client httpclient.Holder
	// pkr reads and writes the config props by their query keys.
	pkr format.PropKeyResolver
	// warnings logs each warning about the service's settings once.
	warnings logging.Once
}

// HTTPTimeout is a request timeout in seconds.
//
// Deprecated: A send is bounded by the budget that [Service.ServiceTimeout]
// reports, so the service does not use HTTPTimeout.
const HTTPTimeout = 10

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
// It warns once about each deprecated key the URL uses. It performs no network
// I/O.
//
// Parameters:
//   - serviceURL: the service URL.
//   - logger: the logger for service output.
//
// Returns:
//   - error: the error from applying the default props or reading the URL,
//     such as [ErrTopicRequired] or [ErrInvalidTopic].
func (s *Service) Initialize(serviceURL *url.URL, logger types.StdLogger) error {
	s.SetLogger(logger)
	s.Config = &Config{}
	s.pkr = format.NewPropKeyResolver(s.Config)
	s.warnings.Reset()

	if err := s.pkr.SetDefaultProps(s.Config); err != nil {
		return fmt.Errorf("setting default props: %w", err)
	}

	if err := s.Config.setURL(&s.pkr, serviceURL); err != nil {
		return err
	}

	s.warnings.DeprecatedKeys(context.Background(), s, s.pkr.DeprecatedKeys())

	return nil
}

// Send delivers a notification message to ntfy. Params apply to this send only.
//
// It delegates to [Service.SendContext] with [context.Background].
//
// Parameters:
//   - message: the message to send.
//   - params: optional overrides for configuration fields.
//
// Returns:
//   - error: [types.ErrServiceNotInitialized] before Initialize, the error
//     from the params or the config's checks, the ntfy API error, or the
//     request error.
func (s *Service) Send(message string, params *types.Params) error {
	return s.SendContext(context.Background(), message, params)
}

// SendContext delivers a notification message to ntfy. Params apply to this send only,
// including disabletls and skiptlsverify. A context without a deadline is
// bounded by the budget that [Service.ServiceTimeout] reports.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - message: the message to send.
//   - params: optional overrides for configuration fields.
//
// Returns:
//   - error: [types.ErrServiceNotInitialized] before Initialize, the error
//     from the params or the config's checks, the ntfy API error, or the
//     request error, which matches ctx's error when ctx ends the request.
func (s *Service) SendContext(ctx context.Context, message string, params *types.Params) error {
	if s.Config == nil {
		return types.ErrServiceNotInitialized
	}

	ctx, cancel := httpclient.BoundContext(ctx, s.ServiceTimeout(params))
	defer cancel()

	config, err := s.sendConfig(ctx, params)
	if err != nil {
		return err
	}

	// Plain HTTP applies to an injected client too, because the URL decides it.
	if config.DisableTLS {
		s.warnings.Plaintext(ctx, s)
	}

	// Execute the API request to send the notification
	if err := s.sendAPI(ctx, &config, message); err != nil {
		return fmt.Errorf("failed to send ntfy notification: %w", err)
	}

	return nil
}

// SetHTTPClient sets a custom HTTP client for the service. A nil client,
// including a nil *http.Client, restores the default client.
//
// Parameters:
//   - client: the HTTP client to use for requests, or nil for the default.
func (s *Service) SetHTTPClient(client types.HTTPClient) {
	s.client.Set(client)
}

// applyLevel sets the priority of a send from its level param, debug to low,
// info to default, warning to high, and error to max. A priority set in the
// service URL or the send params takes precedence.
//
// Parameters:
//   - config: the config for this send, with params already applied.
//   - params: the send params, or nil.
func (s *Service) applyLevel(config *Config, params *types.Params) {
	if params == nil {
		return
	}

	level, ok := params.Level()
	if !ok {
		return
	}

	if levelPriority, mapped := levelPriorities[level]; mapped && s.pkr.KeepsDefault(s.Config, params, "priority") {
		config.Priority = levelPriority
	}
}

// sendAPI sends a notification to the ntfy API. A topic behind a base path is
// published as JSON to the base path, with the topic in the body. A success
// reply that breaks off or is oversized counts as sent, because ntfy reports
// every failure with an error status.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - config: the configuration for this send.
//   - message: the message to send.
//
// Returns:
//   - error: the ntfy API error or the request error.
func (s *Service) sendAPI(ctx context.Context, config *Config, message string) error {
	// Shoutrrr cannot tell whether a proxy strips the base path. Posted to the
	// base path and topic, a message would reach a server hosted at the root
	// as a topic and a sequence ID, and ntfy would publish it to the wrong
	// topic. So a topic behind a base path is published as JSON to the base
	// path itself, which a stripping proxy forwards to ntfy's root and a
	// server hosted at the root answers with "page not found".
	var (
		req         *http.Request
		err         error
		contentType string
	)

	switch basePath, topic := path.Split(config.Topic); {
	case basePath != "":
		contentType = jsonclient.ContentType
		req, err = jsonclient.NewRequest(ctx, http.MethodPost, config.apiURL(basePath),
			&publishRequest{Topic: topic, Message: message, Markdown: config.Markdown})
	default:
		contentType = "text/plain; charset=utf-8"
		if config.Markdown {
			contentType = "text/markdown"
		}

		req, err = jsonclient.NewEncodedRequest(ctx, http.MethodPost, config.apiURL(config.Topic), message)
	}

	if err != nil {
		return fmt.Errorf("posting to ntfy API: %w", err)
	}

	// The request holds its own Content-Type value, written in place.
	req.Header["Content-Type"][0] = contentType
	req.Header.Set("User-Agent", meta.UserAgent())
	addHeaderIfNotEmpty(req.Header, "Title", config.Title)
	addHeaderIfNotEmpty(req.Header, "Priority", config.Priority.String())
	addHeaderIfNotEmpty(req.Header, "Tags", strings.Join(config.Tags, ","))
	addHeaderIfNotEmpty(req.Header, "Delay", config.Delay)
	addHeaderIfNotEmpty(req.Header, "Actions", strings.Join(config.Actions, ";"))
	addHeaderIfNotEmpty(req.Header, "Click", config.Click)
	addHeaderIfNotEmpty(req.Header, "Attach", config.Attach)
	addHeaderIfNotEmpty(req.Header, "X-Icon", config.Icon)
	addHeaderIfNotEmpty(req.Header, "Filename", config.Filename)
	addHeaderIfNotEmpty(req.Header, "Email", config.Email)

	if !config.Cache {
		req.Header.Add("Cache", "no")
	}

	if !config.Firebase {
		req.Header.Add("Firebase", "no")
	}

	// Access tokens use Bearer auth and take precedence over username and password.
	if config.Token != "" {
		req.Header.Set("Authorization", "Bearer "+config.Token)
	} else if config.Username != "" || config.Password != "" {
		req.SetBasicAuth(config.Username, config.Password)
	}

	// The reply is the published message. It is decoded only to reject a reply
	// that is not JSON, such as a page from an intermediate server.
	err = jsonclient.Do(s.sendClient(ctx, config), req, &struct{}{})
	if err != nil && !errors.Is(err, httpbody.ErrReadFailed) {
		// Every ntfy error has a code or a message. A JSON body without either,
		// such as a proxy's, is not ntfy's error.
		response := &apiResponseError{}
		if jsonclient.ErrorResponse(err, response) && (response.Code != 0 || response.Message != "") {
			response.Message = redact.ServerText(response.Message, req)
			response.Link = redact.ServerText(response.Link, req)

			return fmt.Errorf("%w: %w", err, response)
		}

		return fmt.Errorf("posting to ntfy API: %w", err)
	}

	s.Debug(ctx, "notification sent")

	return nil
}

// sendClient returns the client for a send. A send that skips certificate
// verification uses the insecure default client, and the first such send logs
// the shared warning. An injected client is used unchanged and never warned
// about, because its owner controls its TLS settings.
//
// Parameters:
//   - ctx: the context of the send, passed to its warnings.
//   - config: the config for this send.
//
// Returns:
//   - types.HTTPClient: the client to send through.
func (s *Service) sendClient(ctx context.Context, config *Config) types.HTTPClient {
	if config.SkipTLSVerify {
		return s.client.InsecureClient(func() { s.warnings.Insecure(ctx, s) })
	}

	return s.client.Client()
}

// sendConfig returns the config for one send.
//
// Deprecated config fields, such as a Scheme of http set in code, move into
// their replacements before the params apply, so a param can still turn an
// option off. Each deprecated field and param key is warned about once.
//
// Parameters:
//   - ctx: the context of the send, passed to its warnings.
//   - params: the send params, or nil.
//
// Returns:
//   - Config: the config for this send.
//   - error: an error syncing a Scheme set in code to a value other than
//     http or https, a params error, or the error from the config's checks,
//     such as [ErrTopicRequired].
func (s *Service) sendConfig(ctx context.Context, params *types.Params) (Config, error) {
	config := *s.Config

	if err := logging.ApplyDeprecatedFields(ctx, &s.warnings, s, &config); err != nil {
		return config, err
	}

	s.warnings.DeprecatedKeys(ctx, s, s.pkr.DeprecatedParams(s.Config, params))

	if err := format.ApplyParams(&s.pkr, &config, params); err != nil {
		return config, fmt.Errorf("updating config from params: %w", err)
	}

	s.applyLevel(&config, params)

	if err := config.prepare(); err != nil {
		return config, err
	}

	return config, nil
}

// addHeaderIfNotEmpty adds a header to the request if the value is non-empty.
//
// Parameters:
//   - headers: the request headers.
//   - key: the header name.
//   - value: the header value, which is skipped when empty.
func addHeaderIfNotEmpty(headers http.Header, key, value string) {
	if value != "" {
		headers.Add(key, value)
	}
}

package gotify

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"

	"github.com/nicholas-fedor/shoutrrr/internal/httpclient"
	"github.com/nicholas-fedor/shoutrrr/internal/logging"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/standard"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Service implements a Gotify notification service that handles sending push notifications
// to Gotify servers. It manages HTTP client configuration, TLS settings, authentication,
// and payload construction for reliable message delivery.
type Service struct {
	// Standard provides logging and the other shared service functionality.
	standard.Standard

	// Config holds the server, the token, and the message options. It is nil
	// unless the last Initialize read its URL without error.
	Config *Config

	// client holds the injected HTTP client and the default clients. A send
	// that skips certificate verification uses the insecure default client.
	client httpclient.Holder
	// pkr reads and writes the config props by their query keys.
	pkr format.PropKeyResolver
	// warnings logs each warning about the service's settings once.
	warnings logging.Once
}

// Gotify priorities that message levels map to, one from each band of the
// Gotify Android app.
const (
	// priorityIconOnly shows only an icon in the notification bar.
	priorityIconOnly = 2
	// prioritySound adds a sound to the icon.
	prioritySound = 5
	// prioritySoundAndVibration adds a sound and vibration to the icon.
	prioritySoundAndVibration = 8
)

// The range of priorities a send accepts.
const (
	// minPriority is the lowest priority a send accepts.
	minPriority = -2
	// maxPriority is the highest priority a send accepts.
	maxPriority = 10
)

// Compile-time checks that Service implements the interfaces the router relies on.
var (
	_ types.Service          = (*Service)(nil)
	_ types.ContextSender    = (*Service)(nil)
	_ types.HTTPClientSetter = (*Service)(nil)
	_ types.ServiceTimeout   = (*Service)(nil)
)

// levelPriorities maps message levels to the Gotify priority they are sent
// with when neither the URL nor the send params set the priority. Info has no
// entry, so the application's default priority applies.
var levelPriorities = map[types.MessageLevel]int{
	types.Debug:   priorityIconOnly,
	types.Warning: prioritySound,
	types.Error:   prioritySoundAndVibration,
}

// GetID returns the identifier for this service.
//
// Returns:
//   - string: the service scheme, [Scheme].
func (s *Service) GetID() string {
	return Scheme
}

// Initialize configures the service with a URL and logger.
//
// It warns once about each deprecated key the URL uses and performs no network
// I/O. A URL that fails to read leaves the service without a config, so its
// sends fail with [types.ErrServiceNotInitialized].
//
// Parameters:
//   - serviceURL: the service URL with the server, the token, and the options.
//   - logger: the logger for the service's output.
//
// Returns:
//   - error: the error from reading the URL, such as [ErrInvalidToken] or
//     [ErrHostMissing].
func (s *Service) Initialize(serviceURL *url.URL, logger types.StdLogger) error {
	s.SetLogger(logger)

	s.warnings.Reset()

	s.Config = nil

	// Reading the URL sets the defaults of the options it leaves out.
	config := &Config{}
	pkr := format.NewPropKeyResolver(config)

	if err := config.setURL(&pkr, serviceURL); err != nil {
		return fmt.Errorf("failed to set URL: %w", err)
	}

	s.Config, s.pkr = config, pkr

	s.warnings.DeprecatedKeys(context.Background(), s, s.pkr.DeprecatedKeys())

	return nil
}

// Send delivers a notification message to Gotify.
//
// It delegates to [Service.SendContext] with [context.Background].
//
// Parameters:
//   - message: the notification message content to send, which cannot be empty.
//   - params: optional parameters that override configuration settings or provide extras.
//
// Returns:
//   - error: [types.ErrServiceNotInitialized] before Initialize succeeds,
//     [ErrEmptyMessage] for an empty message, or the config or send error.
func (s *Service) Send(message string, params *types.Params) error {
	return s.SendContext(context.Background(), message, params)
}

// SendContext delivers a notification message to Gotify.
//
// A context without a deadline is bounded by the budget that
// [Service.ServiceTimeout] reports.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - message: the notification message content to send, which cannot be empty.
//   - params: optional parameters that override configuration settings or provide extras.
//
// Returns:
//   - error: [types.ErrServiceNotInitialized] before Initialize succeeds,
//     [ErrEmptyMessage] for an empty message, or the config or send error. A
//     request error matches ctx's error when ctx ends the request.
func (s *Service) SendContext(ctx context.Context, message string, params *types.Params) error {
	if s.Config == nil {
		return types.ErrServiceNotInitialized
	}

	if message == "" {
		return ErrEmptyMessage
	}

	config, extras, err := s.processConfig(ctx, params)
	if err != nil {
		return fmt.Errorf("failed to process config: %w", err)
	}

	// Plain HTTP applies to an injected client too, because the URL decides it.
	if config.DisableTLS {
		s.warnings.Plaintext(ctx, s)
	}

	ctx, cancel := httpclient.BoundContext(ctx, s.ServiceTimeout(params))
	defer cancel()

	return s.sendRequest(ctx, s.sendClient(ctx, &config), &config, newMessageRequest(message, &config, extras))
}

// SetHTTPClient allows external injection of a custom HTTP client (for router propagation).
// A nil client, including a nil *http.Client, restores the default client.
//
// Parameters:
//   - client: the HTTP client to use for requests, or nil for the default.
func (s *Service) SetHTTPClient(client types.HTTPClient) {
	s.client.Set(client)
}

// applyLevel sets the priority of a message from its level param. A send calls
// it only when neither the service URL nor the send params set the priority.
// Debug uses 2, which shows only an icon, warning uses 5, which adds a sound,
// and error uses 8, which adds vibration. Info leaves the application's
// default priority.
//
// Parameters:
//   - config: the config for this send, with params already applied.
//   - params: the send params, or nil.
func applyLevel(config *Config, params *types.Params) {
	if params == nil {
		return
	}

	level, ok := params.Level()
	if !ok {
		return
	}

	if levelPriority, mapped := levelPriorities[level]; mapped {
		config.Priority = levelPriority
	}
}

// processConfig returns the config and extras of a send, with its params
// applied and checked.
//
// Deprecated config fields move into their replacements before the params
// apply, so a param can still turn an option off. A priority the params set is
// sent even when it is 0. A date is ignored, because Gotify sets it. Each
// deprecated field, param key, and the date is warned about once.
//
// Parameters:
//   - ctx: the context of the send, passed to its warnings.
//   - params: the send params.
//
// Returns:
//   - Config: the config for this send.
//   - map[string]any: the extras for this send.
//   - error: a params error or the error from the config's checks, such as
//     [ErrHostMissing]. Otherwise [ErrInvalidPriority] for a priority outside
//     -2 to 10.
func (s *Service) processConfig(ctx context.Context, params *types.Params) (Config, map[string]any, error) {
	config := *s.Config

	if err := logging.ApplyDeprecatedFields(ctx, &s.warnings, s, &config); err != nil {
		return config, nil, err
	}

	s.warnings.DeprecatedKeys(ctx, s, s.pkr.DeprecatedParams(s.Config, params))

	// The extras param fills the payload instead of the config.
	if err := format.ApplyParams(&s.pkr, &config, params, extrasKey); err != nil {
		return config, nil, fmt.Errorf("failed to update config from params: %w", err)
	}

	if err := config.validate(); err != nil {
		return config, nil, err
	}

	// A priority the URL or the params set, even 0, is sent as it is. The level
	// chooses one otherwise, which is never 0.
	config.prioritySet = !s.pkr.KeepsDefault(s.Config, params, priorityKey)
	if !config.prioritySet {
		applyLevel(&config, params)
	}

	if config.Priority < minPriority || config.Priority > maxPriority {
		return config, nil, ErrInvalidPriority
	}

	if config.Date != "" {
		s.warnings.Do("date", func() {
			s.Warn(ctx, "date param ignored, because Gotify sets the date of each message")
		})
	}

	extras, err := parseExtras(params, &config)
	if err != nil {
		s.LogAttrs(ctx, slog.LevelWarn, "extras param not parsed, using the configured extras",
			slog.Any(logging.KeyError, err))

		extras = config.Extras
	}

	return config, extras, nil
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

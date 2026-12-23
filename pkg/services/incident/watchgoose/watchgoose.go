package watchgoose

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/nicholas-fedor/shoutrrr/internal/hcping"
	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/internal/httpclient"
	"github.com/nicholas-fedor/shoutrrr/internal/msgtext"
	"github.com/nicholas-fedor/shoutrrr/internal/redact"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/standard"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Service sends heartbeat pings to Watchgoose.
type Service struct {
	// Standard provides base service functionality including logging.
	standard.Standard

	// client holds the injected HTTP client and the default client for pings.
	client httpclient.Holder

	// Config holds the check and the ping options. It is nil unless the last
	// Initialize read its URL without error.
	Config *Config
	// pkr resolves the config's keys for the URL query and the send params.
	pkr format.PropKeyResolver
}

// stateKey is the config key that holds the ping's state.
const stateKey = "state"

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
//   - string: the scheme name "watchgoose".
func (s *Service) GetID() string {
	return Scheme
}

// Initialize configures the service with a URL and logger.
//
// Parameters:
//   - serviceURL: the Watchgoose service URL.
//   - logger: the logger for service output.
//
// Returns:
//   - error: the error [Config.SetURL] documents. The service then has no
//     config.
func (s *Service) Initialize(serviceURL *url.URL, logger types.StdLogger) error {
	s.SetLogger(logger)

	s.Config = nil

	config := &Config{}
	pkr := format.NewPropKeyResolver(config)

	if err := config.setURL(&pkr, serviceURL); err != nil {
		return err
	}

	s.Config, s.pkr = config, pkr

	return nil
}

// Send pings the check with a message as the ping's log.
//
// It delegates to [Service.SendContext] with [context.Background].
//
// Parameters:
//   - message: the text Watchgoose keeps as the ping's log. A ping with
//     neither a message nor a title has no log.
//   - params: optional values for the state, run ID, title, and create keys.
//
// Returns:
//   - error: the error [Service.SendContext] documents.
func (s *Service) Send(message string, params *types.Params) error {
	return s.SendContext(context.Background(), message, params)
}

// SendContext pings the check with a message as the ping's log. A context
// without a deadline is bounded by the budget that [Service.ServiceTimeout]
// reports.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - message: the text Watchgoose keeps as the ping's log. A ping with
//     neither a message nor a title has no log.
//   - params: optional values for the state, run ID, title, and create keys.
//
// Returns:
//   - error: [types.ErrServiceNotInitialized] before Initialize, or the error
//     from the params or the config's checks. A status other than success
//     gives an error wrapping [ErrUnexpectedStatus]. A request error matches
//     ctx's error when ctx ends the request.
func (s *Service) SendContext(ctx context.Context, message string, params *types.Params) error {
	if s.Config == nil {
		return types.ErrServiceNotInitialized
	}

	ctx, cancel := httpclient.BoundContext(ctx, s.ServiceTimeout(params))
	defer cancel()

	config := *s.Config
	if err := format.ApplyParams(&s.pkr, &config, params); err != nil {
		return fmt.Errorf("updating config from params: %w", err)
	}

	// A state set in the service URL or the send params takes precedence over
	// the one the message's level gives.
	if state, ok := hcping.LevelState(params); ok && s.pkr.KeepsDefault(s.Config, params, stateKey) {
		config.State = state
	}

	target, err := config.pingURL()
	if err != nil {
		return err
	}

	return s.ping(ctx, &config, target, msgtext.Titled(config.Title, message))
}

// SetHTTPClient sets a custom HTTP client for the service. A nil client,
// including a nil *http.Client, selects the default client.
//
// Parameters:
//   - client: the HTTP client to use for requests, or nil for the default.
func (s *Service) SetHTTPClient(client types.HTTPClient) {
	s.client.Set(client)
}

// ping posts one ping to Watchgoose.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - config: the config for this send.
//   - target: the ping URL.
//   - body: the text Watchgoose keeps as the ping's log, or empty for none.
//
// Returns:
//   - error: the request error, or the error of [hcping.CheckStatus] for a
//     status other than success.
func (s *Service) ping(ctx context.Context, config *Config, target, body string) error {
	req, err := hcping.NewRequest(ctx, target, body)
	if err != nil {
		return err
	}

	res, err := s.client.Client().Do(req)
	if err != nil {
		return fmt.Errorf("sending ping: %w", redact.URLError(err))
	}

	res.Body = httpbody.Limit(res.Body, res.ContentLength)

	defer func() { _ = res.Body.Close() }()

	// Watchgoose reports a ping's outcome in the status.
	if err := hcping.CheckStatus(res, config.Key); err != nil {
		return err
	}

	if res.StatusCode == http.StatusCreated {
		s.Debug(ctx, "check created")
	}

	return nil
}

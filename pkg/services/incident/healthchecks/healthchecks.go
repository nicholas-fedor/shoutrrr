package healthchecks

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/nicholas-fedor/shoutrrr/internal/hcping"
	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/internal/httpclient"
	"github.com/nicholas-fedor/shoutrrr/internal/logging"
	"github.com/nicholas-fedor/shoutrrr/internal/msgtext"
	"github.com/nicholas-fedor/shoutrrr/internal/redact"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/standard"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Service sends heartbeat pings to Healthchecks.
type Service struct {
	// Standard provides base service functionality including logging.
	standard.Standard

	// Config holds the check's ping URL and the ping options. It is nil unless
	// the last Initialize read its URL without error.
	Config *Config

	// client holds the injected HTTP client and the default clients for pings.
	client httpclient.Holder
	// pkr resolves the config's keys for the URL query and the send params.
	pkr format.PropKeyResolver
	// warnings logs each warning about the service's settings once.
	warnings logging.Once
}

// stateKey is the config key that holds the ping's state.
const stateKey = "state"

// Texts of the replies Healthchecks gives with a success status.
const (
	// recordedReply answers a ping that Healthchecks recorded.
	recordedReply = "OK"
	// createdReply answers a recorded ping that created its check.
	createdReply = "Created"
	// ignoredPrefix starts the reply to a ping that Healthchecks.io did not
	// record. The reason follows in parentheses, as in "OK (not found)".
	ignoredPrefix = "OK ("
	// ignoredSuffix ends that reply.
	ignoredSuffix = ")"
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
//   - string: the scheme name "healthchecks".
func (s *Service) GetID() string {
	return Scheme
}

// Initialize configures the service with a URL and logger.
//
// Parameters:
//   - serviceURL: the Healthchecks service URL.
//   - logger: the logger for service output.
//
// Returns:
//   - error: the error [Config.SetURL] documents. The service then has no
//     config.
func (s *Service) Initialize(serviceURL *url.URL, logger types.StdLogger) error {
	s.SetLogger(logger)
	s.warnings.Reset()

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
//   - message: the text Healthchecks keeps as the ping's log. A ping with
//     neither a message nor a title has no log.
//   - params: optional values for the config's keys, such as the state.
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
//   - message: the text Healthchecks keeps as the ping's log. A ping with
//     neither a message nor a title has no log.
//   - params: optional values for the config's keys, such as the state.
//
// Returns:
//   - error: [types.ErrServiceNotInitialized] before Initialize, or the error
//     from the params or the config's checks. A status other than success
//     gives an error wrapping [ErrUnexpectedStatus]. A ping that Healthchecks
//     answers with success but does not record gives one wrapping
//     [ErrPingIgnored]. A success reply that says neither gives one wrapping
//     [ErrPingUnconfirmed]. One that ends before it can be read gives the read
//     error. An error matches ctx's error when ctx ends the request or the
//     read of the reply.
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

	// Plain HTTP applies to an injected client too, because the URL decides it.
	if config.DisableTLS {
		s.warnings.Plaintext(ctx, s)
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

// ping posts one ping to Healthchecks.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - config: the config for this send.
//   - target: the ping URL.
//   - body: the text Healthchecks keeps as the ping's log, or empty for none.
//
// Returns:
//   - error: the request error, the error of [hcping.CheckStatus] for a
//     status other than success, or the error of the check that Healthchecks
//     recorded the ping.
func (s *Service) ping(ctx context.Context, config *Config, target, body string) error {
	req, err := hcping.NewRequest(ctx, target, body)
	if err != nil {
		return err
	}

	res, err := s.sendClient(ctx, config).Do(req)
	if err != nil {
		return fmt.Errorf("sending ping: %w", redact.URLError(err))
	}

	res.Body = httpbody.Limit(res.Body, res.ContentLength)

	defer func() { _ = res.Body.Close() }()

	_, key, _ := hcping.SplitPath(config.Path)

	if err := hcping.CheckStatus(res, key); err != nil {
		return err
	}

	if err := checkRecorded(res, key); err != nil {
		return err
	}

	if res.StatusCode == http.StatusCreated {
		s.Debug(ctx, "check created")
	}

	return nil
}

// sendClient returns the client for a send. A send that skips certificate
// verification uses the insecure default client. The first such send logs the
// shared warning. An injected client is used unchanged and never warned about,
// because its owner controls its TLS settings.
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

// checkRecorded checks that a success reply says Healthchecks recorded the
// ping.
//
// The status alone does not show this. Healthchecks.io also answers 200 when
// it does not know the check UUID or the ping is over its rate limit. A proxy
// in front of a server can answer 200 with a page of its own.
//
// Parameters:
//   - res: the reply, which has a success status. The start of its body is
//     read.
//   - key: the check's UUID or the ping key, which the error never quotes.
//
// Returns:
//   - error: nil for a recorded ping. A reply that reports an ignored ping
//     gives an error wrapping [ErrPingIgnored] with the reason, such as "not
//     found". Any other reply gives one wrapping [ErrPingUnconfirmed] with the
//     reply's text. Either error leaves out text that [hcping.Reason] does not
//     give. A reply that ends before it can be read gives the read error, which
//     matches the context's error when the context ended the read.
func checkRecorded(res *http.Response, key string) error {
	reply, err := hcping.ReadReply(res.Body)
	if err != nil {
		return err
	}

	if string(reply) == recordedReply || string(reply) == createdReply {
		return nil
	}

	// The whole reply decides the outcome. Whether its text can be quoted
	// changes only the detail of the error.
	outcome, detail := ErrPingUnconfirmed, reply

	inner, prefixed := bytes.CutPrefix(reply, []byte(ignoredPrefix))
	if reason, closed := bytes.CutSuffix(inner, []byte(ignoredSuffix)); prefixed && closed {
		outcome, detail = ErrPingIgnored, reason
	}

	text := hcping.Reason(res.Header, detail, key)
	if text == "" {
		return outcome
	}

	return fmt.Errorf("%w: %s", outcome, text)
}

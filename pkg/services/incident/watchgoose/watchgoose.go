package watchgoose

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/internal/httpclient"
	"github.com/nicholas-fedor/shoutrrr/internal/meta"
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

// Settings for ping requests and their replies.
const (
	// contentType is the type of a ping's body, which Watchgoose keeps as text.
	contentType = "text/plain; charset=utf-8"
	// plainText is the media type of the replies whose text names an error.
	plainText = "text/plain"
	// stateKey is the config key that holds the ping's state.
	stateKey = "state"
	// maxReasonLength is the longest reply, in bytes, that an error quotes.
	maxReasonLength = 100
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

	s.applyLevel(&config, params)

	target, err := config.pingURL()
	if err != nil {
		return err
	}

	return s.ping(ctx, target, msgtext.Titled(config.Title, message))
}

// SetHTTPClient sets a custom HTTP client for the service. A nil client,
// including a nil *http.Client, selects the default client.
//
// Parameters:
//   - client: the HTTP client to use for requests, or nil for the default.
func (s *Service) SetHTTPClient(client types.HTTPClient) {
	s.client.Set(client)
}

// applyLevel makes a message at the Error level a fail ping. A state set in the
// service URL or the send params takes precedence.
//
// Parameters:
//   - config: the config for this send, with params already applied.
//   - params: the send params, or nil.
func (s *Service) applyLevel(config *Config, params *types.Params) {
	if params == nil {
		return
	}

	if level, ok := params.Level(); ok && level == types.Error && s.pkr.KeepsDefault(s.Config, params, stateKey) {
		config.State = stateFail
	}
}

// ping posts one ping to Watchgoose.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - target: the ping URL.
//   - body: the text Watchgoose keeps as the ping's log, or empty for none.
//
// Returns:
//   - error: the request error, or an error wrapping [ErrUnexpectedStatus] for
//     a status other than success.
func (s *Service) ping(ctx context.Context, target, body string) error {
	// A ping without a log needs no body reader.
	var requestBody io.Reader = http.NoBody
	if body != "" {
		requestBody = strings.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, requestBody)
	if err != nil {
		return fmt.Errorf("creating request: %w", redact.URLError(err))
	}

	req.Header.Set("Content-Type", contentType)
	req.Header.Set("User-Agent", meta.UserAgent())

	res, err := s.client.Client().Do(req)
	if err != nil {
		return fmt.Errorf("sending ping: %w", redact.URLError(err))
	}

	res.Body = httpbody.Limit(res.Body, res.ContentLength)

	defer func() { _ = res.Body.Close() }()

	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
		// Watchgoose reports a ping's outcome in the status. A reply that
		// cannot be read changes only what the error can quote.
		//nolint:errcheck // The status decides the outcome.
		reply, _ := httpbody.Read(res.Body, httpbody.MaxSize)

		if reason := replyReason(res.Header, reply); reason != "" {
			return fmt.Errorf("%w: %s: %s", ErrUnexpectedStatus, res.Status, reason)
		}

		return fmt.Errorf("%w: %s", ErrUnexpectedStatus, res.Status)
	}

	if res.StatusCode == http.StatusCreated {
		s.Debug(ctx, "check created")
	}

	return nil
}

// replyReason returns the text of a reply that names why a ping failed, such as
// "not found".
//
// Watchgoose answers a ping with a few words of plain text. Any other reply,
// such as an HTML error page, gives no reason.
//
// Parameters:
//   - header: the reply's header.
//   - reply: the reply's body.
//
// Returns:
//   - string: the reason, or an empty string when the reply is not one line of
//     plain text of at most 100 bytes.
func replyReason(header http.Header, reply []byte) string {
	mediaType, _, err := mime.ParseMediaType(header.Get("Content-Type"))
	if err != nil || mediaType != plainText {
		return ""
	}

	reply = bytes.TrimSpace(reply)
	if len(reply) > maxReasonLength || !utf8.Valid(reply) {
		return ""
	}

	reason := string(reply)

	if strings.ContainsFunc(reason, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return ""
	}

	return reason
}

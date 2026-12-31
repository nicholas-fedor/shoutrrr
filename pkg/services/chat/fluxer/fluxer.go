package fluxer

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/internal/httpclient"
	"github.com/nicholas-fedor/shoutrrr/internal/logging"
	"github.com/nicholas-fedor/shoutrrr/internal/meta"
	"github.com/nicholas-fedor/shoutrrr/internal/msgtext"
	"github.com/nicholas-fedor/shoutrrr/internal/redact"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/standard"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	"github.com/nicholas-fedor/shoutrrr/pkg/util/jsonclient"
)

// Service sends messages to a Fluxer channel through a webhook.
type Service struct {
	// Standard provides base service functionality including logging.
	standard.Standard

	// Config holds the webhook and the message options. It is nil unless the
	// last Initialize read its URL without error.
	Config *Config

	// client holds the injected HTTP client and the default clients.
	client httpclient.Holder
	// pkr resolves the config's keys for the URL query and the send params.
	pkr format.PropKeyResolver
	// warnings logs each warning about the service's settings once.
	warnings logging.Once
}

// Limits on a message's content.
const (
	// maxContentUnits is the most UTF-16 code units of content that every
	// Fluxer instance takes from a webhook. An instance may allow more.
	maxContentUnits = 4000
	// maxUnitsPerCharacter is the most UTF-16 code units one character takes.
	maxUnitsPerCharacter = 2
	// wideLeadBytes holds every byte that can start a character of four bytes
	// in UTF-8. Those are the characters that take two UTF-16 code units.
	wideLeadBytes = "\xf0\xf1\xf2\xf3\xf4"
	// maxSearchCharacters is the most characters to search back from the end
	// of a part for a space or line break to split a long message at.
	maxSearchCharacters = 100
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
//   - string: the scheme name "fluxer".
func (s *Service) GetID() string {
	return Scheme
}

// Initialize configures the service with a URL and logger.
//
// Parameters:
//   - serviceURL: the Fluxer service URL.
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

// Send posts a message to the webhook's channel.
//
// It delegates to [Service.SendContext] with [context.Background].
//
// Parameters:
//   - message: the text to post.
//   - params: optional values for the config's keys, such as the title.
//
// Returns:
//   - error: the error [Service.SendContext] documents.
func (s *Service) Send(message string, params *types.Params) error {
	return s.SendContext(context.Background(), message, params)
}

// SendContext posts a message to the webhook's channel. A context without a
// deadline is bounded by the budget that [Service.ServiceTimeout] reports.
//
// A message longer than 4000 UTF-16 code units is posted as several messages,
// split at spaces and line breaks where it can be. A part that fails does not
// stop the parts after it. They are attempted until the context ends. The
// errors of the parts that failed are joined.
//
// Parameters:
//   - ctx: cancellation and deadline for the requests.
//   - message: the text to post, below the title when one is set.
//   - params: optional values for the config's keys, such as the title.
//
// Returns:
//   - error: [types.ErrServiceNotInitialized] before Initialize, or the error
//     from the params or the config's checks. [ErrMessageMissing] for a send
//     with neither a title nor a line of text. A status other than success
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

	target, err := config.postURL()
	if err != nil {
		return err
	}

	text := msgtext.Titled(config.Title, message)

	// A text of only whitespace gives no part. Fluxer rejects such a message.
	parts := msgtext.Partition(text, partSize(text), maxSearchCharacters)
	if len(parts) == 0 {
		return ErrMessageMissing
	}

	// Plain HTTP applies to an injected client too, because the URL decides it.
	if config.DisableTLS {
		s.warnings.Plaintext(ctx, s)
	}

	client := s.sendClient(ctx, &config)
	payload := webhookPayload{Content: "", Username: config.Username, AvatarURL: config.Avatar}
	sent := 0

	// The parts are sent one after another. Each can then use the one payload.
	return httpclient.SendItems(ctx, parts, httpclient.SharedDeadline,
		func(ctx context.Context, part types.MessageItem) error {
			sent++
			payload.Content = part.Text

			err := s.post(ctx, client, &config, target, &payload)
			if err != nil && len(parts) > 1 {
				return fmt.Errorf("part %d of %d: %w", sent, len(parts), err)
			}

			return err
		})
}

// SetHTTPClient sets a custom HTTP client for the service. A nil client,
// including a nil *http.Client, selects the default client.
//
// Parameters:
//   - client: the HTTP client to use for requests, or nil for the default.
func (s *Service) SetHTTPClient(client types.HTTPClient) {
	s.client.Set(client)
}

// post sends one message to the webhook.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - client: the client to send through.
//   - config: the config of the send.
//   - target: the URL to post to.
//   - payload: the message.
//
// Returns:
//   - error: the request error, or an error wrapping [ErrUnexpectedStatus] for
//     a status other than success.
func (s *Service) post(ctx context.Context, client types.HTTPClient, config *Config, target string, payload *webhookPayload) error {
	req, err := jsonclient.NewEncodedRequest(ctx, http.MethodPost, target, payload.encode())
	if err != nil {
		return err
	}

	req.Header.Set("User-Agent", meta.UserAgent())

	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("sending message: %w", redact.URLError(err))
	}

	res.Body = httpbody.Limit(res.Body, res.ContentLength)

	defer func() { _ = res.Body.Close() }()

	// Fluxer answers a message it created with 204 and no body.
	if res.StatusCode >= http.StatusOK && res.StatusCode < http.StatusMultipleChoices {
		return nil
	}

	return statusError(req, res, config)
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

// partSize returns the most characters to put in one message when a text is
// split into parts.
//
// Fluxer counts content in UTF-16 code units. A character takes one unit, or
// two when it lies outside the Basic Multilingual Plane. A part therefore
// takes at most one unit for each of its characters, plus one for each
// character of two units in the whole text.
//
// Parameters:
//   - text: the whole text of the send.
//
// Returns:
//   - int: 4000 less the number of characters of two units in the text, and
//     never less than 2000. A part of 2000 characters always fits.
func partSize(text string) int {
	// A text is never more units long than it is bytes long.
	if len(text) <= maxContentUnits {
		return maxContentUnits
	}

	// Only a character written in four bytes takes two units. A byte that
	// starts no valid character is counted too, which only makes parts shorter.
	wide := 0
	for i := range len(wideLeadBytes) {
		wide += strings.Count(text, wideLeadBytes[i:i+1])
	}

	return max(maxContentUnits-wide, maxContentUnits/maxUnitsPerCharacter)
}

package slack

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/internal/httpclient"
	"github.com/nicholas-fedor/shoutrrr/internal/logging"
	"github.com/nicholas-fedor/shoutrrr/internal/redact"
	"github.com/nicholas-fedor/shoutrrr/internal/redact/configredact"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/standard"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	"github.com/nicholas-fedor/shoutrrr/pkg/util/jsonclient"
)

// Service sends notifications to a pre-configured Slack channel or user.
type Service struct {
	// Standard provides logging and the other shared service functionality.
	standard.Standard

	// client holds the injected HTTP client and the default client.
	client httpclient.Holder

	// Config holds the token, the channel, and the message options.
	Config *Config
	// pkr reads and writes the config props by their query keys.
	pkr format.PropKeyResolver
}

// Settings for requests to the Slack API and webhooks.
const (
	// apiPostMessage is the Slack API endpoint for sending messages.
	apiPostMessage = "https://slack.com/api/chat.postMessage"
	// webhookAccepted is the body of a webhook's reply to a posted message.
	webhookAccepted = "ok"
	// maxErrorCode is the most bytes of a webhook's reply that are taken for an
	// error code. The longest that Slack documents,
	// posting_to_general_channel_denied, has 33.
	maxErrorCode = 64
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
//   - error: the error from reading the URL, such as [ErrInvalidToken].
func (s *Service) Initialize(serviceURL *url.URL, logger types.StdLogger) error {
	s.SetLogger(logger)
	s.Config = &Config{}

	s.pkr = format.NewPropKeyResolver(s.Config)

	return s.Config.setURL(&s.pkr, serviceURL)
}

// Send delivers a notification message to Slack.
//
// It delegates to [Service.SendContext] with [context.Background].
//
// Parameters:
//   - message: the message to send.
//   - params: optional overrides for configuration fields.
//
// Returns:
//   - error: [types.ErrServiceNotInitialized] before Initialize, the params
//     error, [ErrMessageMissing], or the send error.
func (s *Service) Send(message string, params *types.Params) error {
	return s.SendContext(context.Background(), message, params)
}

// SendContext delivers a notification message to Slack through the API or a webhook.
// A context without a deadline is bounded by the budget that
// [Service.ServiceTimeout] reports.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - message: the message to send.
//   - params: optional overrides for configuration fields.
//
// Returns:
//   - error: [types.ErrServiceNotInitialized] before Initialize, the params
//     error, or [ErrMessageMissing] for a send with no title and no line of
//     text. Otherwise the send error, which matches the context's error when
//     the context ends the request.
func (s *Service) SendContext(ctx context.Context, message string, params *types.Params) error {
	if s.Config == nil {
		return types.ErrServiceNotInitialized
	}

	ctx, cancel := httpclient.BoundContext(ctx, s.ServiceTimeout(params))
	defer cancel()

	// Params apply to this send only, so they update a copy of the service config.
	config := *s.Config
	if err := format.ApplyParams(&s.pkr, &config, params); err != nil {
		return fmt.Errorf("updating config from params: %w", err)
	}

	if err := config.validate(); err != nil {
		return err
	}

	payload := CreateJSONPayload(&config, message)
	if payload.Text == "" && len(payload.Attachments) == 0 {
		return ErrMessageMissing
	}

	var err error
	if config.Token.IsAPIToken() {
		err = s.sendAPI(ctx, &config, &payload)
	} else {
		err = s.sendWebhook(ctx, &config, &payload)
	}

	if err != nil {
		return fmt.Errorf("failed to send slack notification: %w", err)
	}

	return nil
}

// SetHTTPClient sets a custom HTTP client for the service. A nil client,
// including a nil *http.Client, selects the default client.
//
// Parameters:
//   - client: the HTTP client to use for requests, or nil for the default.
func (s *Service) SetHTTPClient(client types.HTTPClient) {
	s.client.Set(client)
}

// sendAPI sends a notification using the Slack API. A reply that breaks
// off or is oversized counts as sent only once it has said that the request
// succeeded, because Slack also reports failures with a 200 status.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - config: the configuration for this send.
//   - payload: the message payload.
//
// Returns:
//   - error: the request error or the error the API reported.
func (s *Service) sendAPI(ctx context.Context, config *Config, payload *MessagePayload) error {
	req, err := jsonclient.NewRequest(ctx, http.MethodPost, apiPostMessage, payload)
	if err != nil {
		return fmt.Errorf("posting to Slack API: %w", err)
	}

	req.Header.Set("Authorization", config.Token.Authorization())

	response := APIResponse{}

	err = jsonclient.Do(s.client.Client(), req, &response)
	if err != nil && (!response.Ok || !errors.Is(err, httpbody.ErrReadFailed)) {
		return fmt.Errorf("posting to Slack API: %w", err)
	}

	if !response.Ok {
		if reason := redact.ServerText(response.Error, req, configredact.Secrets(config)...); reason != "" {
			return fmt.Errorf("%w: %s", ErrAPIResponseFailure, reason)
		}

		return ErrUnknownAPIError
	}

	// The reply to an accepted message can hold a warning. It is prepared only for
	// a logger that records it.
	if response.Warning != "" && s.Slog().Enabled(ctx, slog.LevelWarn) {
		s.LogAttrs(ctx, slog.LevelWarn, "API returned a warning",
			slog.String(logging.KeyWarning, redact.ServerText(response.Warning, req, configredact.Secrets(config)...)))
	}

	return nil
}

// sendWebhook sends a notification using a Slack webhook. A 200 reply
// that breaks off counts as sent, because Slack reports failures with an error
// status. It fails once it has started to say something other than "ok".
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - config: the configuration for this send.
//   - payload: the message payload.
//
// Returns:
//   - error: the request error, or [ErrWebhookResponseFailure] with the error
//     code that the webhook reported. A 200 reply that is neither "ok" nor an
//     error code gives [ErrWebhookResponseFailure] too, without its text. A
//     redirect gives [ErrWebhookStatusFailure]. So does any other status than
//     200 whose body holds no error code or breaks off. It also wraps the read
//     error of a body that breaks off.
func (s *Service) sendWebhook(ctx context.Context, config *Config, payload *MessagePayload) error {
	req, err := jsonclient.NewRequest(ctx, http.MethodPost, config.Token.WebhookURL(), payload)
	if err != nil {
		return fmt.Errorf("failed to create webhook request: %w", err)
	}

	res, err := s.client.Client().Do(req)
	if err != nil {
		return fmt.Errorf("failed to invoke webhook: %w", redact.URLError(err))
	}

	defer func() { _ = res.Body.Close() }()

	// An oversized body is never "ok". Its first bytes can still hold an error
	// code.
	resBytes, err := httpbody.Read(res.Body)
	if err != nil && !errors.Is(err, httpbody.ErrTooLarge) {
		if res.StatusCode != http.StatusOK {
			return fmt.Errorf("%w: %s: failed to read response body: %w", ErrWebhookStatusFailure, redact.Status(res.StatusCode), err)
		}

		if strings.HasPrefix(webhookAccepted, string(resBytes)) {
			return nil
		}

		return fmt.Errorf("failed to read response body: %w", err)
	}

	// A redirect the HTTP client did not follow never reached Slack, so its
	// body, such as a proxy's HTML page or "ok", is not Slack's reply.
	redirected := res.StatusCode >= http.StatusMultipleChoices && res.StatusCode < http.StatusBadRequest

	reply := bytes.TrimSpace(resBytes)
	accepted := len(resBytes) == 0 || string(resBytes) == webhookAccepted

	// Slack answers a posted message with 200 and "ok", and a failure with an
	// error code such as invalid_payload as the body. Any other text is not
	// Slack's, such as the page of a proxy, and can repeat the webhook's URL.
	switch {
	case !redirected && !accepted && isErrorCode(reply):
		return fmt.Errorf("%w: %s", ErrWebhookResponseFailure, reply)
	case res.StatusCode != http.StatusOK:
		return fmt.Errorf("%w: %s", ErrWebhookStatusFailure, redact.Status(res.StatusCode))
	case !accepted:
		return fmt.Errorf("%w: the reply is not an error code", ErrWebhookResponseFailure)
	default:
		return nil
	}
}

// isErrorCode reports whether the reply of a webhook is an error code, such as
// invalid_payload.
//
// Parameters:
//   - reply: the body of the reply, without the space around it.
//
// Returns:
//   - bool: whether it has 1 to 64 characters that are all lowercase letters or
//     underscores.
func isErrorCode(reply []byte) bool {
	foreign := func(r rune) bool { return r != '_' && (r < 'a' || r > 'z') }

	return len(reply) > 0 && len(reply) <= maxErrorCode && !bytes.ContainsFunc(reply, foreign)
}

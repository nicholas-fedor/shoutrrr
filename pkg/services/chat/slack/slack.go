package slack

import (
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
		if response.Error != "" {
			return fmt.Errorf("%w: %v", ErrAPIResponseFailure, response.Error)
		}

		return ErrUnknownAPIError
	}

	if response.Warning != "" {
		s.LogAttrs(ctx, slog.LevelWarn, "API returned a warning", slog.String(logging.KeyWarning, response.Warning))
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
//   - error: the request error, the error the webhook reported with up to
//     [httpbody.MaxSize] bytes of its response, or [ErrWebhookStatusFailure].
//     The last is for a redirect, and for any other status than 200 whose body
//     reports no error or breaks off. It also wraps the read error of a body
//     that breaks off.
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

	// An oversized body is never "ok", so its first bytes are reported as the
	// webhook's error.
	resBytes, err := httpbody.Read(res.Body, httpbody.MaxSize)
	if err != nil && !errors.Is(err, httpbody.ErrTooLarge) {
		if res.StatusCode != http.StatusOK {
			return fmt.Errorf("%w: %v: failed to read response body: %w", ErrWebhookStatusFailure, res.Status, err)
		}

		if strings.HasPrefix(webhookAccepted, string(resBytes)) {
			return nil
		}

		return fmt.Errorf("failed to read response body: %w", err)
	}

	// A redirect the HTTP client did not follow never reached Slack, so its
	// body, such as a proxy's HTML page or "ok", is not Slack's reply.
	redirected := res.StatusCode >= http.StatusMultipleChoices && res.StatusCode < http.StatusBadRequest

	// Slack answers a posted message with 200 and "ok", and a failure with an
	// error code such as invalid_payload as the body.
	if !redirected && len(resBytes) != 0 && string(resBytes) != webhookAccepted {
		return fmt.Errorf("%w: %s", ErrWebhookResponseFailure, resBytes)
	}

	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: %v", ErrWebhookStatusFailure, res.Status)
	}

	return nil
}

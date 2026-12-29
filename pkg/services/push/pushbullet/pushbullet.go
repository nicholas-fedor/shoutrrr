package pushbullet

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/internal/httpclient"
	"github.com/nicholas-fedor/shoutrrr/internal/redact"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/standard"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	"github.com/nicholas-fedor/shoutrrr/pkg/util/jsonclient"
)

// Service providing Pushbullet as a notification service.
type Service struct {
	// Standard provides logging and the other shared service functionality.
	standard.Standard

	// client holds the injected HTTP client and the default client.
	client httpclient.Holder
	// Config holds the access token, the title, and the targets.
	Config *Config
	// pkr reads and writes the config props by their query keys.
	pkr format.PropKeyResolver
}

// Settings for requests to the Pushbullet API.
const (
	// pushesEndpoint is the API endpoint for creating pushes.
	pushesEndpoint = "https://api.pushbullet.com/v2/pushes"
	// targetTimeout is the time each target of a send is budgeted.
	targetTimeout = 10 * time.Second
)

// targetBudget gives each target of a send its own 10 seconds.
var targetBudget = httpclient.PerItem(targetTimeout)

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

// Initialize loads ServiceConfig from serviceURL and sets logger for this Service.
//
// Parameters:
//   - serviceURL: the service URL.
//   - logger: the logger for service output.
//
// Returns:
//   - error: the error from reading the URL, such as [ErrTokenIncorrectSize].
func (s *Service) Initialize(serviceURL *url.URL, logger types.StdLogger) error {
	s.SetLogger(logger)

	s.Config = &Config{
		Title: "Shoutrrr notification", // Explicitly set default
	}
	s.pkr = format.NewPropKeyResolver(s.Config)

	return s.Config.setURL(&s.pkr, serviceURL)
}

// Send a push notification via Pushbullet.
//
// It delegates to [Service.SendContext] with [context.Background].
//
// Parameters:
//   - message: the message to send.
//   - params: optional overrides for configuration fields.
//
// Returns:
//   - error: [types.ErrServiceNotInitialized] before Initialize, the params
//     error, or the joined errors of the targets that failed.
func (s *Service) Send(message string, params *types.Params) error {
	return s.SendContext(context.Background(), message, params)
}

// SendContext sends a push notification to every configured Pushbullet target.
// A context without a deadline is bounded by the budget that
// [Service.ServiceTimeout] reports, which the requests share. A target that
// fails does not stop the targets after it, and once ctx ends, the remaining
// targets are skipped.
//
// Parameters:
//   - ctx: cancellation and deadline for the requests.
//   - message: the message to send.
//   - params: optional overrides for configuration fields.
//
// Returns:
//   - error: [types.ErrServiceNotInitialized] before Initialize, the params
//     error, or the joined errors of the targets that failed, each naming its
//     target, and ctx's error when it ended the send.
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

	ctx, cancel := httpclient.BoundContext(ctx, config.sendBudget())
	defer cancel()

	client := s.client.Client()
	// The targets go out one at a time, so they share one push and each sets
	// its own target on it.
	push := NewNotePush(message, config.Title)

	return httpclient.SendItems(
		ctx,
		config.sendTargets(),
		targetBudget,
		func(ctx context.Context, target string) error {
			push.SetTarget(target)

			if err := doSend(ctx, client, config.Token, push); err != nil {
				return fmt.Errorf("sending to target %q: %w", target, err)
			}

			return nil
		},
	)
}

// ServiceTimeout reports the send budget of Pushbullet. A send makes one request
// per target in turn, so the budget allows 10 seconds for each.
//
// Parameters:
//   - params: optional overrides for configuration fields. An invalid param fails
//     the send itself, so the stored targets set the budget.
//
// Returns:
//   - time.Duration: 10 seconds for each target, and at least 10 seconds.
func (s *Service) ServiceTimeout(params *types.Params) time.Duration {
	if s.Config == nil {
		return targetBudget.Total(1)
	}

	config := *s.Config
	_ = format.ApplyParams(&s.pkr, &config, params) //nolint:errcheck // An invalid param fails the send itself and leaves the stored config to set the budget.

	return config.sendBudget()
}

// SetHTTPClient sets a custom HTTP client for the service. A nil client restores
// the default client.
//
// Parameters:
//   - client: the HTTP client to use for requests, or nil for the default.
func (s *Service) SetHTTPClient(client types.HTTPClient) {
	s.client.Set(client)
}

// doSend sends a push to the target it names. The API answers every failure
// with an error status, so a push counts as sent once the API accepts it,
// whatever its copy of the push says and even when that copy breaks off or is
// oversized.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - client: the HTTP client of the send.
//   - token: the access token, which authenticates the request whichever HTTP
//     client sends it.
//   - push: the push, with its target set.
//
// Returns:
//   - error: the API error or the request error.
func doSend(ctx context.Context, client types.HTTPClient, token string, push *PushRequest) error {
	req, err := jsonclient.NewRequest(ctx, http.MethodPost, pushesEndpoint, push)
	if err != nil {
		return fmt.Errorf("failed to push: %w", err)
	}

	req.Header.Set("Access-Token", token)

	// The reply is the created push. It is decoded only to reject a reply that
	// is not JSON, such as a page from an intermediate server.
	err = jsonclient.Do(client, req, &struct{}{})
	if err != nil && !errors.Is(err, httpbody.ErrReadFailed) {
		// Every Pushbullet error has a message. A JSON body without one, such
		// as a proxy's, is not the API's error.
		errorResponse := &ResponseError{}
		if jsonclient.ErrorResponse(err, errorResponse) && errorResponse.ErrorData.Message != "" {
			errorResponse.ErrorData.Message = redact.ServerText(errorResponse.ErrorData.Message, req, token)

			return fmt.Errorf("API error: %w: %w", err, errorResponse)
		}

		return fmt.Errorf("failed to push: %w", err)
	}

	return nil
}

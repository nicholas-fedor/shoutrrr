package signal

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/nicholas-fedor/shoutrrr/internal/httpclient"
	"github.com/nicholas-fedor/shoutrrr/internal/logging"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/standard"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Service sends notifications to Signal recipients via signal-cli-rest-api.
type Service struct {
	// Standard provides logging and the other shared service functionality.
	standard.Standard

	// Config holds the server, the credentials, the source and recipients,
	// and the message options.
	Config *Config

	// client holds the injected HTTP client and the default clients. A send
	// that skips certificate verification uses the insecure default client.
	client httpclient.Holder
	// pkr reads and writes the config props by their query keys.
	pkr format.PropKeyResolver
	// warnings logs each warning about the service's settings once.
	warnings logging.Once
}

// batchBudget gives each recipient batch of a send its own 30 seconds.
var batchBudget = httpclient.PerItem(batchTimeout)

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
//   - string: the service identifier.
func (s *Service) GetID() string {
	return Scheme
}

// Initialize configures the service with a URL and logger. It performs no
// network I/O.
//
// Parameters:
//   - serviceURL: the configuration URL for the Signal service
//   - logger: the logger to use for logging
//
// Returns:
//   - error: if configuration fails, nil otherwise
func (s *Service) Initialize(serviceURL *url.URL, logger types.StdLogger) error {
	s.SetLogger(logger)
	s.Config = &Config{}
	s.pkr = format.NewPropKeyResolver(s.Config)
	s.warnings.Reset()

	if err := s.pkr.SetDefaultProps(s.Config); err != nil {
		return fmt.Errorf("setting default props: %w", err)
	}

	return s.Config.setURL(&s.pkr, serviceURL)
}

// Send delivers a notification message to Signal recipients.
//
// It delegates to [Service.SendContext] with [context.Background].
//
// Parameters:
//   - message: the text message to send.
//   - params: optional configuration overrides including title and attachments.
//
// Returns:
//   - error: [types.ErrServiceNotInitialized] before Initialize, a params
//     error, [ErrNoRecipients], or the joined errors of the failed requests.
func (s *Service) Send(message string, params *types.Params) error {
	return s.SendContext(context.Background(), message, params)
}

// SendContext delivers a notification message to Signal recipients.
//
// A context without a deadline is bounded by the budget that
// [Service.ServiceTimeout] reports.
//
// Parameters:
//   - ctx: cancellation and deadline for the requests.
//   - message: the text message to send.
//   - params: optional configuration overrides including title and attachments.
//
// Returns:
//   - error: [types.ErrServiceNotInitialized] before Initialize. A params
//     error or the error from the config's checks, such as [ErrNoRecipients],
//     fails the send before any request. Otherwise the joined errors of the
//     failed requests. A request error matches ctx's error when ctx ends the
//     request.
func (s *Service) SendContext(ctx context.Context, message string, params *types.Params) error {
	if s.Config == nil {
		return types.ErrServiceNotInitialized
	}

	config := *s.Config
	if err := format.ApplyParams(&s.pkr, &config, params); err != nil {
		return fmt.Errorf("updating config from params: %w", err)
	}

	batches, err := config.prepare()
	if err != nil {
		return err
	}

	ctx, cancel := httpclient.BoundContext(ctx, batchBudget.Total(len(batches)))
	defer cancel()

	// Plain HTTP applies to an injected client too, because the URL decides it.
	if config.DisableTLS {
		s.warnings.Plaintext(ctx, s)
	}

	// Each recipient batch is its own request, and every request goes to one
	// URL.
	apiURL := s.buildAPIURL(&config)

	return httpclient.SendItems(
		ctx,
		batches,
		batchBudget,
		func(ctx context.Context, batch []string) error {
			batchConfig := config
			batchConfig.Recipients = batch

			payload := createPayload(message, &batchConfig)

			req, err := s.createRequest(ctx, apiURL, &batchConfig, &payload)
			if err != nil {
				return err
			}

			return s.sendRequest(req, &batchConfig)
		},
	)
}

// ServiceTimeout reports Signal's send budget. A send makes one request per
// recipient batch in turn, and each batch adds 30 seconds.
//
// Parameters:
//   - params: optional overrides for configuration fields, which may set the
//     recipients. An invalid param fails the send itself, so the stored
//     recipients set the budget.
//
// Returns:
//   - time.Duration: 30 seconds for each recipient batch, and at least 30
//     seconds.
func (s *Service) ServiceTimeout(params *types.Params) time.Duration {
	if s.Config == nil {
		return batchBudget.Total(1)
	}

	config := *s.Config
	_ = format.ApplyParams(&s.pkr, &config, params) //nolint:errcheck // An invalid param fails the send itself and leaves the stored config to set the budget.

	// Empty and invalid recipients count toward no batch.
	return batchBudget.Total(countRecipients(config.Recipients).batches())
}

// SetHTTPClient sets a custom HTTP client for the service. A nil client,
// including a nil *http.Client, selects the default client.
//
// Parameters:
//   - client: the HTTP client to use for requests, or nil for the default.
func (s *Service) SetHTTPClient(client types.HTTPClient) {
	s.client.Set(client)
}

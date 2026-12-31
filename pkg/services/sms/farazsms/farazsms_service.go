package farazsms

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/nicholas-fedor/shoutrrr/internal/httpclient"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/standard"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Service provides the Faraz SMS notification service.
type Service struct {
	standard.Standard

	// HTTPClient sends the requests to the Faraz SMS API when set.
	//
	// Deprecated: Use [Service.SetHTTPClient].
	HTTPClient types.HTTPClient

	// Config holds the API key, the sender line, and the recipients.
	Config *Config
	client httpclient.Holder
	pkr    format.PropKeyResolver
}

const defaultHTTPTimeout = 10 * time.Second

var requestBudget = httpclient.PerItem(defaultHTTPTimeout)

var (
	_ types.Service          = (*Service)(nil)
	_ types.ContextSender    = (*Service)(nil)
	_ types.HTTPClientSetter = (*Service)(nil)
	_ types.ServiceTimeout   = (*Service)(nil)
)

// GetID returns the service identifier.
func (s *Service) GetID() string {
	return Scheme
}

// Initialize configures the service with a URL and logger.
func (s *Service) Initialize(serviceURL *url.URL, logger types.StdLogger) error {
	s.SetLogger(logger)
	s.Config = &Config{}
	s.pkr = format.NewPropKeyResolver(s.Config)

	return s.Config.setURL(&s.pkr, serviceURL)
}

// Send delivers an SMS message via Faraz SMS.
func (s *Service) Send(message string, params *types.Params) error {
	return s.SendContext(context.Background(), message, params)
}

// SendContext delivers an SMS message via Faraz SMS.
func (s *Service) SendContext(ctx context.Context, message string, params *types.Params) error {
	if s.Config == nil {
		return types.ErrServiceNotInitialized
	}

	config := *s.Config
	config.Recipients = append([]string(nil), s.Config.Recipients...)
	if err := format.ApplyParams(&s.pkr, &config, params); err != nil {
		return fmt.Errorf("updating config from params: %w", err)
	}

	if err := config.prepare(); err != nil {
		return err
	}

	body, err := config.messageBody(message)
	if err != nil {
		return err
	}

	ctx, cancel := httpclient.BoundContext(ctx, s.timeoutFor(&config))
	defer cancel()

	if config.usesPattern() {
		return httpclient.SendItems(
			ctx,
			config.Recipients,
			requestBudget,
			func(ctx context.Context, recipient string) error {
				payload := patternPayload{
					Code:         config.Pattern,
					Attributes:   map[string]string{config.Attribute: body},
					Recipient:    recipient,
					LineNumber:   config.LineNumber,
					NumberFormat: config.NumberFormat,
				}
				if err := s.postJSON(ctx, &config, patternPath, payload); err != nil {
					return fmt.Errorf("sending to %s: %w", recipient, err)
				}

				return nil
			},
		)
	}

	payload := simplePayload{
		LineNumber:   config.LineNumber,
		Text:         body,
		Recipients:   config.Recipients,
		NumberFormat: config.NumberFormat,
	}

	return s.postJSON(ctx, &config, simplePath, payload)
}

// ServiceTimeout reports the send budget of Faraz SMS.
func (s *Service) ServiceTimeout(_ *types.Params) time.Duration {
	if s.Config == nil {
		return requestBudget.Total(1)
	}

	return s.timeoutFor(s.Config)
}

func (s *Service) timeoutFor(config *Config) time.Duration {
	return requestBudget.Total(config.sendBudget())
}

// SetHTTPClient sets a custom HTTP client for the service.
func (s *Service) SetHTTPClient(client types.HTTPClient) {
	s.client.Set(client)
	s.HTTPClient = nil
}

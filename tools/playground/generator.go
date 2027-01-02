package main

import (
	"encoding/json/v2"
	"fmt"
	"net/url"
	"reflect"

	"github.com/nicholas-fedor/shoutrrr/internal/jsonopts"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/router"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// generateURLString builds a Shoutrrr URL from serviceName and configJSON.
//
// The config starts from its defaults, and the values set it by key or by field
// name. A "WebhookURL" value then sets the webhook of a config that is set up
// from one, such as Generic's, so the settings that the webhook URL names
// replace the other values. A config whose GetURL panics, as one missing a
// required field can, gives just the scheme.
//
// The URL holds its tokens and passwords in full, so it can be used to send.
//
// Parameters:
//   - serviceName: the service scheme.
//   - configJSON: a JSON object mapping keys or field names to string values.
//
// Returns:
//   - string: JSON with a "url" field on success or an "error" field on
//     failure.
func generateURLString(serviceName, configJSON string) string {
	r := router.ServiceRouter{}

	service, err := r.NewService(serviceName)
	if err != nil {
		return marshalError(err)
	}

	var values map[string]string
	if err := json.Unmarshal([]byte(configJSON), &values, jsonopts.Default); err != nil {
		return marshalError(err)
	}

	config := format.GetServiceConfig(service)
	pkr := format.NewPropKeyResolver(config)
	configValue := reflect.Indirect(reflect.ValueOf(config))

	if err := pkr.SetDefaultProps(config); err != nil {
		return marshalError(fmt.Errorf("invalid default: %w", err))
	}

	webhookSetter, hasWebhook := config.(types.WebhookConfig)

	var webhookURL string

	if hasWebhook {
		webhookURL = values[webhookURLName]
		delete(values, webhookURLName)
	}

	for key, value := range values {
		if value == "" {
			continue
		}

		if err := pkr.Set(key, value); err != nil {
			// A field without a query key, such as a URL part, is set by its
			// Go name.
			field := configField(config, key)
			if field == nil {
				return marshalError(fmt.Errorf("invalid config %q=%q: %w", key, value, err))
			}

			if valid, setErr := format.SetConfigField(configValue, field, value); !valid {
				if setErr == nil {
					setErr = format.ErrInvalidValueForType
				}

				return marshalError(fmt.Errorf("invalid config %q=%q: %w", key, value, setErr))
			}
		}
	}

	if webhookURL != "" {
		if err := webhookSetter.SetWebhookURL(webhookURL); err != nil {
			return marshalError(fmt.Errorf("setting webhook URL: %w", err))
		}
	}

	// Try to generate the URL. If GetURL() panics (e.g., missing required fields),
	// return just the scheme as a clean default instead of an error.
	var generatedURL *url.URL

	func() {
		defer func() {
			if rec := recover(); rec != nil {
				generatedURL = nil
			}
		}()

		generatedURL = config.GetURL()
	}()

	if generatedURL == nil {
		return fmt.Sprintf(`{"url":%q}`, serviceName+"://")
	}

	return fmt.Sprintf(`{"url":%q}`, generatedURL.String())
}

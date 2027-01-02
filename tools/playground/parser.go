package main

import (
	"encoding/json/v2"
	"fmt"
	"reflect"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/jsonopts"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/router"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// parseURLString reads a Shoutrrr URL into its service name and config values.
//
// The URL is read by [router.ServiceRouter.Locate], which initializes the
// service as the CLI's verify command does. For a config that is set up from a
// webhook URL, such as Generic's, the values also hold that URL without its
// scheme.
//
// Parameters:
//   - rawURL: the Shoutrrr URL.
//
// Returns:
//   - string: the parseResult as JSON, or an errorResult as JSON when the URL
//     is rejected.
func parseURLString(rawURL string) string {
	r := router.ServiceRouter{}

	service, err := r.Locate(rawURL)
	if err != nil {
		return marshalError(err)
	}

	scheme := extractScheme(rawURL)
	config := format.GetServiceConfig(service)
	configNode := format.GetConfigFormat(config)
	values := extractConfigValues(config, configNode)

	// The webhook URL has no scheme here, since DisableTLS holds whether it is
	// http or https.
	if _, ok := config.(types.WebhookConfig); ok {
		values[webhookURLName] = webhookDisplay(config)
	}

	data, err := json.Marshal(&parseResult{Service: scheme, Config: values}, jsonopts.Default)
	if err != nil {
		return marshalError(err)
	}

	return string(data)
}

// validateURLString checks that a Shoutrrr URL reads into a service.
//
// The service is located and initialized from the URL, which reads and checks
// its config.
//
// Parameters:
//   - rawURL: the Shoutrrr URL.
//
// Returns:
//   - string: {"valid":true}, or an errorResult as JSON when the URL is
//     rejected.
func validateURLString(rawURL string) string {
	r := router.ServiceRouter{}

	_, err := r.Locate(rawURL)
	if err != nil {
		return marshalError(err)
	}

	return `{"valid":true}`
}

// extractConfigValues reads the value of each config field as text.
//
// Each value is written by [format.GetConfigFieldString], as a URL would hold
// it. A value it cannot write is formatted with %v instead.
//
// Parameters:
//   - config: the config to read.
//   - configNode: the config's format, which lists its fields.
//
// Returns:
//   - map[string]string: the values by Go field name.
func extractConfigValues(
	config types.ServiceConfig,
	configNode *format.ContainerNode,
) map[string]string {
	values := make(map[string]string, len(configNode.Items))
	configValue := reflect.Indirect(reflect.ValueOf(config))

	for _, node := range configNode.Items {
		field := node.Field()
		fieldValue := configValue.FieldByName(field.Name)

		if !fieldValue.IsValid() {
			continue
		}

		strVal, err := format.GetConfigFieldString(configValue, field)
		if err != nil {
			if fieldValue.CanInterface() {
				strVal = fmt.Sprintf("%v", fieldValue.Interface())
			} else {
				strVal = ""
			}
		}

		values[field.Name] = strVal
	}

	return values
}

// extractScheme returns the service scheme of a Shoutrrr URL.
//
// For a custom URL such as "teams+https://...", it returns the service part,
// "teams".
//
// Parameters:
//   - rawURL: the Shoutrrr URL.
//
// Returns:
//   - string: the scheme, or empty when the URL has no "://".
func extractScheme(rawURL string) string {
	before, _, ok := strings.Cut(rawURL, "://")
	if !ok {
		return ""
	}

	scheme := before

	// Handle compound schemes (e.g., "teams+https://").
	if plusIdx := strings.IndexRune(scheme, '+'); plusIdx >= 0 {
		scheme = scheme[:plusIdx]
	}

	return scheme
}

// webhookDisplay returns the webhook URL of a config without its scheme.
//
// It is the config's service URL without the settings, which have values of
// their own. Custom headers, extra data, and escaped webhook query keys stay as
// the service URL writes them.
//
// Parameters:
//   - config: the config, which is set up from a webhook URL.
//
// Returns:
//   - string: the webhook URL without its scheme.
func webhookDisplay(config types.ServiceConfig) string {
	serviceURL := config.GetURL()
	query := serviceURL.Query()

	for _, key := range format.GetConfigQueryResolver(config).QueryFields() {
		query.Del(key)
	}

	serviceURL.RawQuery = query.Encode()
	_, display, _ := strings.Cut(serviceURL.String(), "://")

	return display
}

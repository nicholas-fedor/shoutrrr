package main

import (
	"encoding/json/v2"
	"fmt"
	"net/url"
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
	if webhook, ok := config.(types.WebhookConfig); ok {
		values[webhookURLName] = webhookDisplay(config, webhook.WebhookURL())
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

// webhookDisplay returns a config's webhook URL without its scheme, as its host,
// path, and query.
//
// A query key that shares its name with a setting is escaped as in a service
// URL, so generating a URL from the values does not read it as the setting.
//
// Parameters:
//   - config: the config, which holds the settings.
//   - webhookURL: the config's webhook URL.
//
// Returns:
//   - string: the webhook URL without its scheme.
func webhookDisplay(config types.ServiceConfig, webhookURL *url.URL) string {
	resolver := format.GetConfigQueryResolver(config)
	query := format.BuildQueryWithCustomFields(resolver, webhookURL.Query())

	// The settings have values of their own.
	for _, key := range resolver.QueryFields() {
		query.Del(key)
	}

	display := webhookURL.Host + webhookURL.Path
	if len(query) > 0 {
		display += "?" + query.Encode()
	}

	return display
}

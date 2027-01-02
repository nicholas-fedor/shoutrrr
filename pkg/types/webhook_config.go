package types

import "net/url"

// WebhookConfig is implemented by a service config that is set up from the URL
// of a webhook, which no config field holds.
//
// The URL generators ask for the webhook URL of such a config.
type WebhookConfig interface {
	// SetWebhookURL sets the webhook and the settings that its URL names. The
	// other settings keep their values.
	//
	// Parameters:
	//   - webhookURL: the webhook URL, with or without its scheme.
	//
	// Returns:
	//   - error: an error when the config cannot use the URL. The config is then
	//     unchanged.
	SetWebhookURL(webhookURL string) error
	// WebhookURL returns the URL that the webhook's requests go to.
	//
	// Returns:
	//   - *url.URL: a copy of the URL. A config without a webhook gives one
	//     without a host.
	WebhookURL() *url.URL
}

package types

// WebhookConfig is implemented by a service config that is set up from the URL
// of a webhook, which no config field holds.
//
// The URL generators ask for the webhook URL of such a config. The config's
// service URL is that URL with the service's scheme and with the settings in
// its query. In both URLs, a key that is meant for the webhook but shares its
// name with a setting starts with two underscores, such as __template.
type WebhookConfig interface {
	// SetWebhookURL sets the webhook and the settings that its URL names. The
	// other settings keep their values.
	//
	// Parameters:
	//   - webhookURL: the webhook URL, with or without its scheme, or the
	//     config's service URL without its scheme.
	//
	// Returns:
	//   - error: an error when the config cannot use the URL. The config is then
	//     unchanged.
	SetWebhookURL(webhookURL string) error
}

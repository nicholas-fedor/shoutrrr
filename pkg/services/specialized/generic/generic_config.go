package generic

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/standard"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Config holds settings for the generic notification service.
type Config struct {
	// EnumlessConfig provides the empty enum set, since the generic service
	// has no enum fields.
	standard.EnumlessConfig

	// webhookURL is the webhook URL to send notifications to.
	webhookURL *url.URL
	// headers holds the custom HTTP headers to include in requests.
	headers map[string]string
	// extraData holds the additional data to include in JSON payloads.
	extraData map[string]string
	// ContentType is the Content-Type header of the request. Empty means
	// text/plain without a template, since the payload is then the message as
	// it is. With a template, empty means application/json.
	ContentType string `default:"" desc:"The Content-Type header, by default text/plain without a template and application/json with one" key:"contenttype"`
	// Template names the payload template: empty to send the message as is,
	// JSON for a JSON object, or a template loaded into the service.
	Template string `desc:"The template used for creating the request payload" key:"template" optional:""`
	// Title is the notification title, sent under TitleKey.
	Title string `default:"" desc:"Notification title, optionally set by the sender" key:"title"`
	// TitleKey is the payload key of the title.
	TitleKey string `default:"title" desc:"The key that will be used for the title value" key:"titlekey"`
	// MessageKey is the payload key of the message.
	MessageKey string `default:"message" desc:"The key that will be used for the message value" key:"messagekey"`
	// RequestMethod is the HTTP method of the request.
	RequestMethod string `default:"POST" desc:"The HTTP method of the request" key:"method"`
	// DisableTLS sends the request over HTTP instead of HTTPS.
	DisableTLS bool `default:"No" desc:"Send over HTTP instead of HTTPS" key:"disabletls"`
	// SkipTLSVerify skips verification of the webhook server's TLS
	// certificate.
	SkipTLSVerify bool `default:"No" desc:"Skip TLS certificate verification" key:"skiptlsverify"`
}

// Service identity and webhook defaults.
const (
	// Scheme identifies this service in configuration URLs.
	Scheme = "generic"
	// DefaultWebhookScheme is the webhook scheme unless TLS is disabled.
	DefaultWebhookScheme = "https"
	// insecureWebhookScheme is the webhook scheme when TLS is disabled.
	insecureWebhookScheme = "http"
	// plainContentType is the default content type without a template.
	plainContentType = "text/plain"
	// templateContentType is the default content type with a template.
	templateContentType = "application/json"
)

// Compile-time check that a URL generator can ask for the webhook URL.
var _ types.WebhookConfig = (*Config)(nil)

// DefaultConfig creates a new Config with default values and its associated PropKeyResolver.
//
// It panics if a default prop cannot be applied, which only a broken struct
// tag can cause.
//
// Returns:
//   - *Config: the config with its defaults.
//   - format.PropKeyResolver: the resolver bound to the config.
func DefaultConfig() (*Config, format.PropKeyResolver) {
	// Initialize empty config
	config := &Config{}
	// Create property key resolver
	pkr := format.NewPropKeyResolver(config)
	// Set default properties from struct tags
	if err := pkr.SetDefaultProps(config); err != nil {
		panic(fmt.Sprintf("setting default properties: %v", err))
	}

	return config, pkr
}

// ConfigFromWebhookURL constructs a Config from a parsed webhook URL.
//
// The scheme decides whether TLS is used, whatever the disabletls key says.
//
// Parameters:
//   - webhookURL: the webhook URL.
//
// Returns:
//   - *Config: the config, or nil on error.
//   - format.PropKeyResolver: the resolver bound to the config.
//   - error: an error wrapping [serviceurl.ErrInvalidQuery] for a malformed
//     query, or a query prop error.
func ConfigFromWebhookURL(webhookURL *url.URL) (*Config, format.PropKeyResolver, error) {
	config, pkr := DefaultConfig()

	if err := config.readWebhook(&pkr, webhookURL); err != nil {
		return nil, pkr, err
	}

	config.DisableTLS = webhookURL.Scheme == insecureWebhookScheme

	return config, pkr, nil
}

// GetURL generates a URL from the current configuration values.
//
// Returns:
//   - *url.URL: the service URL.
func (c *Config) GetURL() *url.URL {
	// Create resolver for this config
	resolver := format.NewPropKeyResolver(c)

	// Generate URL using resolver
	return c.getURL(&resolver)
}

// MaskedURL returns the config URL with every part that can carry a secret
// replaced by [format.MaskedValue]. A webhook can carry credentials in any part
// of its URL, so the userinfo, a path other than the root, and the values of
// the webhook query, custom headers, and extra data are masked. The host and
// the config props stay.
//
// Returns:
//   - *url.URL: the masked config URL.
func (c *Config) MaskedURL() *url.URL {
	webhookURL := c.webhook()

	if webhookURL.User != nil {
		webhookURL.User = url.User(format.MaskedValue)
	}

	if webhookURL.Path != "" && webhookURL.Path != "/" {
		webhookURL.Path = "/" + format.MaskedValue
		webhookURL.RawPath = ""
	}

	query := webhookURL.Query()
	for key := range query {
		query.Set(key, format.MaskedValue)
	}

	webhookURL.RawQuery = query.Encode()

	masked := *c
	masked.webhookURL = &webhookURL
	masked.headers = maskedValues(c.headers)
	masked.extraData = maskedValues(c.extraData)

	return masked.GetURL()
}

// SetURL updates the configuration from a service URL.
//
// Parameters:
//   - serviceURL: the service URL.
//
// Returns:
//   - error: the error from reading the URL, such as [ErrHostMissing].
func (c *Config) SetURL(serviceURL *url.URL) error {
	// Create resolver for this config
	resolver := format.NewPropKeyResolver(c)

	// Parse and set URL
	return c.setURL(&resolver, serviceURL)
}

// SetWebhookURL sets the webhook from its URL, such as one that a person pastes.
//
// The query is read as in a service URL, so it can name settings, custom
// headers, and extra data. The settings that it leaves out keep their values.
// An http or https scheme decides whether TLS is used, whatever the disabletls
// key says. A URL without a scheme leaves that to the key and the config.
//
// Parameters:
//   - webhookURL: the webhook URL, with or without its scheme.
//
// Returns:
//   - error: [ErrInvalidWebhookURL] for a URL that does not parse or has
//     another scheme, [ErrHostMissing] for one without a host, or the error
//     from reading its query. The config is then unchanged.
func (c *Config) SetWebhookURL(webhookURL string) error {
	// A colon and two slashes after the host belong to the path or the query,
	// such as in example.com/hook?next=https://example.org.
	scheme, _, found := strings.Cut(webhookURL, "://")
	hasScheme := found && !strings.ContainsAny(scheme, "/?#")

	if !hasScheme {
		webhookURL = DefaultWebhookScheme + "://" + webhookURL
	}

	// The parse error quotes the URL, which can hold credentials.
	parsed, err := url.Parse(webhookURL)
	if err != nil || (parsed.Scheme != DefaultWebhookScheme && parsed.Scheme != insecureWebhookScheme) {
		return ErrInvalidWebhookURL
	}

	if err := validateWebhook(parsed); err != nil {
		return err
	}

	// The URL is read into a copy, so a rejected query leaves the config
	// unchanged.
	next := *c
	resolver := format.NewPropKeyResolver(&next)

	if err := next.readWebhook(&resolver, parsed); err != nil {
		return err
	}

	if hasScheme {
		next.DisableTLS = parsed.Scheme == insecureWebhookScheme
	}

	*c = next

	return nil
}

// WebhookURL returns the configured webhook URL, adjusted for TLS settings.
//
// Returns:
//   - *url.URL: a copy of the webhook URL with the http scheme when TLS is
//     disabled and https otherwise.
func (c *Config) WebhookURL() *url.URL {
	// Copy the URL to modify
	webhookURL := c.webhook()
	// Set default HTTPS scheme
	webhookURL.Scheme = DefaultWebhookScheme

	if c.DisableTLS {
		// Use HTTP if TLS is disabled
		webhookURL.Scheme = insecureWebhookScheme
	}

	return &webhookURL
}

// getURL generates a service URL from the configuration using the provided resolver.
//
// Parameters:
//   - resolver: the resolver that builds the config props into the query.
//
// Returns:
//   - *url.URL: the service URL, with the webhook query, the config props, and
//     the custom headers and extra data in its query.
func (c *Config) getURL(resolver types.ConfigQueryResolver) *url.URL {
	// Copy webhook URL
	serviceURL := c.webhook()
	// Get existing query params
	webhookQuery := serviceURL.Query()
	// Build query with config fields
	serviceQuery := format.BuildQueryWithCustomFields(resolver, webhookQuery)
	// Add custom headers and extra data
	appendCustomQueryValues(serviceQuery, c.headers, c.extraData)
	// Encode the query
	serviceURL.RawQuery = serviceQuery.Encode()
	// Set service scheme
	serviceURL.Scheme = Scheme

	return &serviceURL
}

// readWebhook sets the webhook from its URL, along with the settings, the custom
// headers, and the extra data that the query holds. The settings that the query
// leaves out keep their values.
//
// Parameters:
//   - resolver: the resolver bound to the config.
//   - webhookURL: the webhook URL.
//
// Returns:
//   - error: an error wrapping [serviceurl.ErrInvalidQuery] for a malformed
//     query, or a query prop error. The config is then left part-way changed.
func (c *Config) readWebhook(resolver *format.PropKeyResolver, webhookURL *url.URL) error {
	query, err := serviceurl.ParseQuery(webhookURL)
	if err != nil {
		return err
	}

	headers, extraData := stripCustomQueryValues(query)

	// What is left of the query belongs to the webhook.
	webhookQuery, err := format.SetConfigPropsFromQuery(resolver, query)
	if err != nil {
		return fmt.Errorf("setting config properties from query: %w", err)
	}

	webhook := *webhookURL
	webhook.RawQuery = webhookQuery.Encode()

	c.webhookURL = &webhook
	c.headers = headers
	c.extraData = extraData

	return nil
}

// requestContentType returns the Content-Type of a request, as
// [Config.ContentType] describes.
//
// Returns:
//   - string: the content type.
func (c *Config) requestContentType() string {
	switch {
	case c.ContentType != "":
		return c.ContentType
	case c.Template == "":
		return plainContentType
	default:
		return templateContentType
	}
}

// setURL updates the configuration from a service URL using the provided resolver.
//
// Parameters:
//   - resolver: the resolver that sets the config props from the query.
//   - serviceURL: the service URL.
//
// Returns:
//   - error: [ErrHostMissing] for a URL without a host, which a webhook needs,
//     an error wrapping [serviceurl.ErrInvalidQuery] for a malformed query, or
//     a query prop error.
func (c *Config) setURL(resolver *format.PropKeyResolver, serviceURL *url.URL) error {
	if err := validateWebhook(serviceURL); err != nil {
		return err
	}

	// The URL is read into a copy, so a rejected query leaves the config
	// unchanged.
	next := *c
	bound := resolver.Bind(&next)

	// A setting that the URL leaves out gets its default.
	if err := bound.SetDefaultProps(&next); err != nil {
		return fmt.Errorf("setting default props: %w", err)
	}

	if err := next.readWebhook(&bound, serviceURL); err != nil {
		return err
	}

	*c = next

	return nil
}

// webhook returns a copy of the webhook URL. A config built in code without
// one gives an empty URL.
//
// Returns:
//   - url.URL: the webhook URL.
func (c *Config) webhook() url.URL {
	if c.webhookURL == nil {
		return url.URL{}
	}

	return *c.webhookURL
}

// maskedValues returns a copy of values with each value replaced by
// [format.MaskedValue].
//
// Parameters:
//   - values: the values to mask, such as the custom headers.
//
// Returns:
//   - map[string]string: the same keys with masked values.
func maskedValues(values map[string]string) map[string]string {
	masked := make(map[string]string, len(values))
	for key := range values {
		masked[key] = format.MaskedValue
	}

	return masked
}

// validateWebhook checks that a webhook URL has a host to send to.
//
// Reading a service URL or a webhook URL checks it first, so a rejected URL
// leaves the config unchanged. Each send checks the config's webhook URL, so a config
// built in code fails before a request.
//
// Parameters:
//   - webhookURL: the webhook URL, or nil for a config built in code.
//
// Returns:
//   - error: [ErrHostMissing] for a webhook URL without a host. An error
//     wrapping [serviceurl.ErrInvalidHost] or [serviceurl.ErrInvalidPort] for a
//     host that a URL cannot hold. Otherwise nil.
func validateWebhook(webhookURL *url.URL) error {
	if webhookURL == nil {
		return ErrHostMissing
	}

	host, _, err := serviceurl.SplitHost(webhookURL)
	if err != nil {
		return fmt.Errorf("host: %w", err)
	}

	if host == "" {
		return ErrHostMissing
	}

	return nil
}

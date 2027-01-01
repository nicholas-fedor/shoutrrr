package homeassistant

import (
	"fmt"
	"net/url"
	"path"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/lists"
	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Config holds settings for the Home Assistant notification service.
type Config struct {
	// Token is the long-lived access token sent as a Bearer credential.
	Token string `desc:"Long-lived access token" sensitive:"true" url:"user"`
	// Host is the Home Assistant hostname.
	Host string `desc:"Home Assistant hostname" url:"host"`
	// Path is an optional reverse-proxy URL prefix.
	Path string `desc:"Reverse-proxy path prefix" optional:"" url:"path"`
	// Title is an optional notification title. It is omitted from the API request when empty.
	Title string `desc:"Notification title" key:"title" optional:""`
	// Service is the Home Assistant action to call. Empty defaults to persistent_notification.create.
	Service string `desc:"Home Assistant action (domain.action or notify target)" key:"service" optional:""`
	// Nid is the persistent notification ID. It is omitted when empty.
	Nid string `desc:"Persistent notification ID" key:"nid" optional:""`
	// Targets are notify-platform destination names. They are omitted for persistent notifications.
	Targets []string `desc:"Notify targets" key:"targets" optional:""`
	// Port is the Home Assistant port. When omitted, HTTPS uses 443 and HTTP uses 8123.
	Port int `desc:"Home Assistant port" optional:"" url:"port"`
	// DisableTLS sends the request over HTTP instead of HTTPS.
	DisableTLS bool `default:"No" desc:"Disable TLS (use HTTP)" key:"disabletls"`
	// SkipTLSVerify skips TLS certificate verification.
	SkipTLSVerify bool `default:"No" desc:"Skip TLS certificate verification" key:"skiptlsverify"`
}

// Service identity and URL defaults.
const (
	// Scheme identifies this service in configuration URLs.
	Scheme = "homeassistant"

	// defaultTLSPort is used when the port is omitted and TLS is enabled.
	defaultTLSPort = 443

	// defaultHTTPPort is used when the port is omitted and TLS is disabled.
	defaultHTTPPort = 8123

	// persistentDomain is the Home Assistant domain for persistent notifications.
	persistentDomain = "persistent_notification"

	// persistentService is the Home Assistant action that creates a persistent notification.
	persistentService = "create"

	// notifyDomain is the default Home Assistant domain when service has no dot.
	notifyDomain = "notify"
)

// Enums returns the fields that use an EnumFormatter for their values.
//
// Returns:
//   - An empty map because this service has no enum fields.
func (*Config) Enums() map[string]types.EnumFormatter {
	return map[string]types.EnumFormatter{}
}

// GetURL returns a URL representation of the current configuration.
//
// Returns:
//   - The service URL encoding the current field values.
func (c *Config) GetURL() *url.URL {
	resolver := format.NewPropKeyResolver(c)

	return c.getURL(&resolver)
}

// SetURL updates the configuration from a URL representation.
//
// Parameters:
//   - serviceURL: The service URL to parse.
//
// Returns:
//   - An error if the URL is invalid or required fields are missing.
func (c *Config) SetURL(serviceURL *url.URL) error {
	resolver := format.NewPropKeyResolver(c)

	return c.setURL(&resolver, serviceURL)
}

// apiURL returns the absolute REST URL for a Home Assistant service call.
//
// Parameters:
//   - domain: The Home Assistant domain.
//   - service: The Home Assistant action.
//
// Returns:
//   - The absolute POST URL.
func (c *Config) apiURL(domain, service string) string {
	scheme := "https"
	if c.DisableTLS {
		scheme = "http"
	}

	apiPath := path.Join(c.Path, "api", "services", domain, service)
	if apiPath == "" || apiPath[0] != '/' {
		apiPath = "/" + apiPath
	}

	return (&url.URL{
		Scheme: scheme,
		Host:   serviceurl.JoinHostPortNumber(c.Host, c.requestPort()),
		Path:   apiPath,
	}).String()
}

// domainService resolves the Home Assistant domain and action from Service.
//
// Returns:
//   - domain: The Home Assistant domain.
//   - service: The Home Assistant action.
//   - err: An error if Service is set but not a valid domain.action pair.
func (c *Config) domainService() (string, string, error) {
	if c.Service == "" {
		return persistentDomain, persistentService, nil
	}

	if !strings.Contains(c.Service, ".") {
		if !validHASlug(c.Service) {
			return "", "", fmt.Errorf("%w: %q", ErrInvalidService, c.Service)
		}

		return notifyDomain, c.Service, nil
	}

	domain, service, _ := strings.Cut(c.Service, ".")
	if !validHASlug(domain) || !validHASlug(service) {
		return "", "", fmt.Errorf("%w: %q", ErrInvalidService, c.Service)
	}

	return domain, service, nil
}

// getURL constructs a service URL from the current configuration.
//
// Parameters:
//   - resolver: Resolver used to encode query parameters from config fields.
//
// Returns:
//   - The service URL with the token as userinfo and the host as hostname.
func (c *Config) getURL(resolver types.ConfigQueryResolver) *url.URL {
	// The port the scheme implies is left out, as a URL without a port reads
	// back with it.
	port := c.Port
	if port == c.impliedPort() {
		port = 0
	}

	host := serviceurl.JoinHostPortNumber(c.Host, port)

	// In a URL without a host, a path prefix without a leading slash would
	// read back as the host.
	return &url.URL{
		Scheme:   Scheme,
		User:     url.User(c.Token),
		Host:     host,
		Path:     normalizePath(c.Path),
		RawQuery: format.BuildQuery(resolver),
	}
}

// impliedPort returns the port used when the URL omits one.
//
// Returns:
//   - 8123 when TLS is disabled, otherwise 443.
func (c *Config) impliedPort() int {
	if c.DisableTLS {
		return defaultHTTPPort
	}

	return defaultTLSPort
}

// prepare drops the empty targets, as reading a list setting does, then checks
// that the config has a token, a host, a port in range, and a valid notify
// service.
//
// A zero port selects the default port. Reading a service URL and each send run
// it, so a config built in code notifies the targets its URL would, and fails
// before a request as its URL would.
//
// Returns:
//   - error: [ErrTokenMissing] or [ErrHostMissing] for a missing field. An
//     error wrapping [serviceurl.ErrInvalidHost] for a host that holds a port
//     or brackets. An error wrapping [ErrInvalidPort] for a port outside 0 to
//     65535. An error wrapping [serviceurl.ErrInvalidPathSegment] for a path
//     prefix with a "." or ".." segment. [ErrInvalidService] for an invalid
//     notify service. Otherwise nil.
func (c *Config) prepare() error {
	c.Targets = lists.NonEmpty(c.Targets)

	if c.Token == "" {
		return ErrTokenMissing
	}

	if c.Host == "" {
		return ErrHostMissing
	}

	if err := serviceurl.ValidateHostName(c.Host); err != nil {
		return fmt.Errorf("host: %w", err)
	}

	if c.Port != 0 {
		if err := serviceurl.ValidatePort(c.Port); err != nil {
			return err
		}
	}

	if err := serviceurl.ValidatePathSegments(c.Path); err != nil {
		return fmt.Errorf("path prefix: %w", err)
	}

	_, _, err := c.domainService()

	return err
}

// requestPort returns the TCP port used for the API request.
//
// Returns:
//   - The configured port, or the implied default when the port was omitted.
func (c *Config) requestPort() int {
	if c.Port != 0 {
		return c.Port
	}

	return c.impliedPort()
}

// setURL updates the configuration from a service URL.
//
// Parameters:
//   - resolver: Resolver used to apply query parameters to config fields.
//   - serviceURL: The service URL to parse.
//
// Returns:
//   - An error if the host is not a hostname or a bracketed IPv6 address
//     ([serviceurl.ErrInvalidHost]), the port is not a number from 1 to 65535
//     ([ErrInvalidPort]), the query is malformed
//     ([serviceurl.ErrInvalidQuery]), a query parameter is invalid, or required
//     fields are missing.
func (c *Config) setURL(resolver *format.PropKeyResolver, serviceURL *url.URL) error {
	// A setting that the URL leaves out gets its default.
	if err := resolver.SetDefaultProps(c); err != nil {
		return fmt.Errorf("setting default props: %w", err)
	}

	if serviceURL.User != nil {
		c.Token = serviceURL.User.Username()
	} else {
		c.Token = ""
	}

	// A zero port in the config selects the default port, so a URL that
	// writes port 0 is rejected rather than read as the default.
	host, port, err := serviceurl.SplitHostPortNumber(serviceURL)
	if err != nil {
		return fmt.Errorf("parsing host: %w", err)
	}

	c.Host = host
	c.Port = int(port)

	c.Path = normalizePath(serviceURL.Path)

	query, err := serviceurl.ParseQuery(serviceURL)
	if err != nil {
		return err
	}

	if err := format.ApplyQuery(resolver, query); err != nil {
		return err
	}

	return c.prepare()
}

// normalizePath returns a leading-slash path without a trailing slash.
//
// Parameters:
//   - raw: The path prefix, from a service URL or the config.
//
// Returns:
//   - The normalized path, or empty when the path is missing or only slashes.
func normalizePath(raw string) string {
	trimmed := strings.Trim(raw, "/")
	if trimmed == "" {
		return ""
	}

	return "/" + trimmed
}

// validHASlug reports whether s is a Home Assistant domain or action name.
//
// Parameters:
//   - s: The candidate domain or action.
//
// Returns:
//   - true when s is non-empty and contains only ASCII letters, digits, and underscores.
func validHASlug(s string) bool {
	if s == "" {
		return false
	}

	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_':
			continue
		default:
			return false
		}
	}

	return true
}

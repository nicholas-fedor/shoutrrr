package healthchecks

import (
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/nicholas-fedor/shoutrrr/internal/hcping"
	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/standard"
)

// Config holds the ping URL of a check and what the ping says.
type Config struct {
	// EnumlessConfig provides the empty enum set. No field is an enum.
	standard.EnumlessConfig

	// urlKeys records the keys that the URL set.
	urlKeys

	// Host is the host of the ping endpoint, with an optional port. It is
	// hc-ping.com for Healthchecks.io.
	Host string `desc:"Host of the check's ping URL, such as hc-ping.com, with an optional port" url:"host,port"`
	// Path is the path of the check's ping URL. It ends with the check's UUID,
	// or with the project's ping key and the check's slug. The base path of a
	// self-hosted server's ping endpoint, such as /ping, comes before them.
	Path string `desc:"Path of the check's ping URL, which ends with the check UUID or with the ping key and the check slug" sensitive:"true" url:"path"`
	// State is the signal a ping sends. It is success, start, fail, or log, in
	// any case, or an exit status from 0 to 255. An empty state is success.
	State string `desc:"Ping state: success (the default), start, fail, log, or an exit status from 0 to 255" key:"state" levelmapped:"true" optional:""`
	// RunID is a UUID that pairs a start ping with the ping that ends the run,
	// so Healthchecks measures run times when runs overlap.
	RunID string `desc:"Run ID, a UUID that pairs a start ping with the ping that ends the run" key:"rid" optional:""`
	// Title is sent as the first line of the ping's log.
	Title string `desc:"Title, sent as the first line of the ping's log" key:"title" optional:""`
	// Create makes Healthchecks create the check on its first ping. Only a
	// check named by ping key and slug can be created.
	Create bool `default:"No" desc:"Create the check on its first ping (ping key URLs only)" key:"create"`
	// DisableTLS sends the ping over HTTP instead of HTTPS.
	DisableTLS bool `default:"No" desc:"Send over HTTP instead of HTTPS" key:"disabletls"`
	// SkipTLSVerify skips verification of the server's TLS certificate.
	SkipTLSVerify bool `default:"No" desc:"Skip TLS certificate verification" key:"skiptlsverify"`
}

// urlKeys records the keys that a config's URL set. It is an alias, which
// keeps the field that embeds it unexported.
type urlKeys = format.URLKeys

// Service identity.
const (
	// Scheme identifies this service in configuration URLs.
	Scheme = "healthchecks"
)

// Schemes of a ping URL, with the text each one starts the URL with.
const (
	// schemeHTTPS is the scheme of a ping sent with TLS.
	schemeHTTPS = "https"
	// schemeHTTP is the scheme of a ping sent without TLS.
	schemeHTTP = "http"
	// originHTTPS starts the URL of a ping sent with TLS.
	originHTTPS = schemeHTTPS + "://"
	// originHTTP starts the URL of a ping sent without TLS.
	originHTTP = schemeHTTP + "://"
)

// GetURL returns a URL representation of the current configuration.
//
// Returns:
//   - *url.URL: the service URL, which is the check's ping URL with the
//     service's scheme.
func (c *Config) GetURL() *url.URL {
	resolver := format.NewPropKeyResolver(c)

	// In a URL without a host, a path without a leading slash would read back
	// as the host.
	path := c.Path
	if path != "" && !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	return &url.URL{
		Scheme:   Scheme,
		Host:     c.Host,
		Path:     path,
		RawQuery: format.BuildQuery(&resolver),
	}
}

// SetURL replaces the configuration with the one a service URL holds. An option
// the URL leaves out takes its default.
//
// Parameters:
//   - serviceURL: the service URL to read.
//
// Returns:
//   - error: an error wrapping [serviceurl.ErrInvalidQuery] for a malformed
//     query, a query parameter error, or the error from the config's checks,
//     such as [ErrHostMissing].
func (c *Config) SetURL(serviceURL *url.URL) error {
	resolver := format.NewPropKeyResolver(c)

	return c.setURL(&resolver, serviceURL)
}

// pingURL checks the configuration and returns the URL its ping is sent to.
//
// Reading a service URL and each send both run it. A config built in code
// then fails before a request, as its URL would when read.
//
// Returns:
//   - string: the ping URL.
//   - error: [ErrHostMissing] for a host without a hostname, such as an empty
//     host or a port alone. An error wrapping [serviceurl.ErrInvalidHost] or
//     [serviceurl.ErrInvalidPort] for a host that a URL cannot hold. An error
//     wrapping [serviceurl.ErrInvalidPathSegment] for a base path with a "."
//     or ".." segment. Otherwise the error [hcping.Ping.URL] returns for the
//     check, such as [ErrKeyMissing].
func (c *Config) pingURL() (string, error) {
	// The config has no default host. Healthchecks.io and a self-hosted server
	// have different ones.
	hostname, _, err := serviceurl.SplitHost(&url.URL{Host: c.Host})
	if err != nil {
		return "", fmt.Errorf("host: %w", err)
	}

	if hostname == "" {
		return "", ErrHostMissing
	}

	scheme, origin := schemeHTTPS, originHTTPS
	if c.DisableTLS {
		scheme, origin = schemeHTTP, originHTTP
	}

	// A host that needs an escape is written by a URL, with its scheme.
	host := c.Host
	if hostNeedsEscape(host) {
		origin, host = (&url.URL{Scheme: scheme, Host: host}).String(), ""
	}

	base, key, slug := hcping.SplitPath(c.Path)
	ping := hcping.Ping{Key: key, Slug: slug, State: c.State, RunID: c.RunID, Create: c.Create}

	// An endpoint at the root of its host has no base path to check or write.
	if base == "" {
		return ping.URL(origin, host, "/")
	}

	if err := serviceurl.ValidatePathSegments(base); err != nil {
		return "", fmt.Errorf("base path: %w", err)
	}

	// A base path that needs no escape is written as it is. A URL leaves a
	// path of one asterisk unescaped, where it escapes every other asterisk.
	// That base path is escaped here, as it is inside a longer path.
	escapedBase := "%2A"
	if base != "*" {
		escapedBase = (&url.URL{Path: base}).EscapedPath()
	}

	return ping.URL(origin, host, "/", escapedBase, "/")
}

// setURL replaces the configuration with the one a service URL holds.
//
// Parameters:
//   - resolver: the resolver that sets the config's fields from the query.
//   - serviceURL: the service URL to read.
//
// Returns:
//   - error: the error [Config.SetURL] documents.
func (c *Config) setURL(resolver *format.PropKeyResolver, serviceURL *url.URL) error {
	c.Host = serviceURL.Host
	c.Path = serviceURL.Path

	query, err := serviceurl.ParseQuery(serviceURL)
	if err != nil {
		return err
	}

	// The options start from their defaults. An option the URL leaves out
	// then keeps no value an earlier URL set.
	if err := resolver.SetDefaultProps(c); err != nil {
		return fmt.Errorf("setting default props: %w", err)
	}

	if err := format.ApplyQuery(resolver, query); err != nil {
		return err
	}

	_, err = c.pingURL()

	return err
}

// hostNeedsEscape reports whether a URL writes a host with an escape. A host
// that passed the config's checks needs one only for a percent sign, as an
// IPv6 zone has, or for a character outside ASCII.
//
// Parameters:
//   - host: the host, with its optional port.
//
// Returns:
//   - bool: whether the host holds such a character.
func hostNeedsEscape(host string) bool {
	for i := range len(host) {
		if char := host[i]; char == '%' || char >= utf8.RuneSelf {
			return true
		}
	}

	return false
}

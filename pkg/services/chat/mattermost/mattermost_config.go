package mattermost

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/standard"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Config holds all configuration information for the Mattermost service.
type Config struct {
	// EnumlessConfig provides the empty enum set, since Mattermost has no enum
	// fields.
	standard.EnumlessConfig

	// UserName overrides the webhook's user name. It is written as the
	// userinfo of the service URL.
	UserName string `desc:"Override webhook user" optional:"" url:"user"`
	// Icon overrides the webhook's icon, as a URL when it starts with http://
	// or https:// and as an emoji name otherwise.
	Icon string `default:"" desc:"Use emoji or URL as icon (based on presence of http(s):// prefix)" key:"icon,icon_emoji,icon_url" optional:""`
	// Title is prepended to the message on its own line.
	Title string `default:"" desc:"Notification title, optionally set by the sender" key:"title"`
	// Channel overrides the webhook's channel. It is the second path segment.
	Channel string `desc:"Override webhook channel" optional:"" url:"path2"`
	// Host is the Mattermost server host, with an optional port.
	Host string `desc:"Mattermost server host" url:"host,port"`
	// Token is the incoming webhook token. It is the first path segment.
	Token string `desc:"Webhook token" sensitive:"true" url:"path1"`
	// DisableTLS sends the webhook request over HTTP instead of HTTPS.
	DisableTLS bool `default:"No" desc:"Send over HTTP instead of HTTPS" key:"disabletls"`
	// SkipTLSVerify skips verification of the server's TLS certificate.
	SkipTLSVerify bool `default:"No" desc:"Skip TLS certificate verification" key:"skiptlsverify"`
}

// Scheme is the identifying part of this service's configuration URL.
const Scheme = "mattermost"

// CreateConfigFromURL creates a new Config instance from a URL representation.
//
// Parameters:
//   - serviceURL: the service URL.
//
// Returns:
//   - *Config: the configuration.
//   - error: the error from reading the URL, such as [ErrHostMissing].
func CreateConfigFromURL(serviceURL *url.URL) (*Config, error) {
	// Config has embedded EnumlessConfig and URL-tagged fields are set via SetURL
	config := &Config{}
	if err := config.SetURL(serviceURL); err != nil {
		return nil, err
	}

	return config, nil
}

// GetURL returns a URL representation of the Config's current field values.
//
// Returns:
//   - *url.URL: the service URL.
func (c *Config) GetURL() *url.URL {
	resolver := format.NewPropKeyResolver(c)

	return c.getURL(&resolver) // Pass pointer to resolver
}

// SetURL updates the Config from a URL representation of its field values.
//
// Parameters:
//   - serviceURL: the service URL.
//
// Returns:
//   - error: the error from reading the URL, such as [ErrHostMissing].
func (c *Config) SetURL(serviceURL *url.URL) error {
	resolver := format.NewPropKeyResolver(c)

	return c.setURL(&resolver, serviceURL) // Pass pointer to resolver
}

// getURL constructs a URL from the Config's fields using the provided resolver.
//
// Parameters:
//   - resolver: the resolver that builds the query from the config props.
//
// Returns:
//   - *url.URL: the service URL, with the token and the channel, when set, as
//     its path.
func (c *Config) getURL(resolver types.ConfigQueryResolver) *url.URL {
	values := []string{c.Token, c.Channel}
	if c.Channel == "" {
		values = values[:1]
	}

	// Each value is one escaped segment, as the path is read.
	path, rawPath := serviceurl.JoinEscapedPath(values)

	// URL is constructed with only the fields needed for service URL representation
	return &url.URL{
		User:       serviceurl.Userinfo(c.UserName, ""),
		Host:       c.Host,
		Path:       path,
		RawPath:    rawPath,
		Scheme:     Scheme,
		ForceQuery: false,
		RawQuery:   format.BuildQuery(resolver),
	}
}

// setURL updates the Config from a URL using the provided resolver.
//
// Parameters:
//   - resolver: the resolver that sets the query parameters.
//   - serviceURL: the service URL.
//
// Returns:
//   - error: an error wrapping [serviceurl.ErrInvalidQuery] for a malformed
//     query or a query parameter error. Otherwise the error from the config's
//     checks, such as [ErrHostMissing] for a URL without a host.
func (c *Config) setURL(resolver *format.PropKeyResolver, serviceURL *url.URL) error {
	// The path holds the token and an optional channel. An escaped slash stays
	// in its segment, so a token holding one is rejected.
	path := serviceurl.SplitEscapedPath(strings.Trim(serviceURL.EscapedPath(), "/"))

	// The host and token are checked on a copy first, so a URL without them
	// leaves the config unchanged.
	next := *c
	next.Host = serviceURL.Host
	next.Token = path[0]

	if err := next.validate(); err != nil {
		return err
	}

	// A setting that the URL leaves out gets its default.
	if err := resolver.SetDefaultProps(c); err != nil {
		return fmt.Errorf("setting default props: %w", err)
	}

	c.Host = next.Host
	c.UserName = serviceURL.User.Username()
	c.Token = next.Token
	// A URL without a channel clears one an earlier URL set.
	c.Channel = ""

	if len(path) > 1 {
		c.Channel = path[1]
	}

	query, err := serviceurl.ParseQuery(serviceURL)
	if err != nil {
		return err
	}

	return format.ApplyQuery(resolver, query)
}

// validate checks that the config names a webhook, which needs a server host
// and a token.
//
// Reading a service URL and each send run it, so a config built in code fails
// before a request.
//
// Returns:
//   - error: [ErrHostMissing] for a host without a hostname, such as an empty
//     host or a port alone. An error wrapping [serviceurl.ErrInvalidHost] or
//     [serviceurl.ErrInvalidPort] for a host that a URL cannot hold.
//     [ErrNotEnoughArguments] for a config without a token. An error wrapping
//     [serviceurl.ErrInvalidPathSegment] for a token that is not one segment of
//     the webhook path. Otherwise nil.
func (c *Config) validate() error {
	// A Mattermost server has no default host.
	// The host may carry a port, so a port alone names no host.
	host, _, err := serviceurl.SplitHost(&url.URL{Host: c.Host})
	if err != nil {
		return fmt.Errorf("host: %w", err)
	}

	if host == "" {
		return ErrHostMissing
	}

	if c.Token == "" {
		return ErrNotEnoughArguments
	}

	if err := serviceurl.ValidatePathSegment(c.Token); err != nil {
		return fmt.Errorf("token: %w", err)
	}

	return nil
}

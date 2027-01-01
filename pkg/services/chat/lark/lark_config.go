package lark

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Config represents the configuration for the Lark service.
type Config struct {
	// Host is the webhook host, open.larksuite.com for Lark or open.feishu.cn
	// for Feishu.
	Host string `default:"open.larksuite.com" desc:"Custom bot URL Host" url:"Host"`
	// Secret is the custom bot's signing secret. When set, each request is
	// signed.
	Secret string `default:"" desc:"Custom bot secret" key:"secret" sensitive:"true"`
	// Path is the custom bot's webhook token, written as the path of the
	// service URL.
	Path string `desc:"Custom bot token" sensitive:"true" url:"Path"`
	// Title makes the message a post with this title. Without one, the
	// message is sent as text.
	Title string `default:"" desc:"Message Title" key:"title"`
	// Link is a URL added to a post as a "More Info" link.
	Link string `default:"" desc:"Optional link URL" key:"link"`
}

// Scheme is the identifier for the Lark service protocol.
const Scheme = "lark"

// Enums returns a map of enum formatters (none for this service).
//
// Returns:
//   - map[string]types.EnumFormatter: an empty map.
func (c *Config) Enums() map[string]types.EnumFormatter {
	return map[string]types.EnumFormatter{}
}

// GetURL constructs a URL from the Config fields.
//
// Returns:
//   - *url.URL: the service URL.
func (c *Config) GetURL() *url.URL {
	resolver := format.NewPropKeyResolver(c)

	return c.getURL(&resolver)
}

// SetURL updates the Config from a URL.
//
// Parameters:
//   - serviceURL: the service URL.
//
// Returns:
//   - error: the error from reading the URL, such as [ErrInvalidHost] or
//     [ErrNoPath].
func (c *Config) SetURL(serviceURL *url.URL) error {
	resolver := format.NewPropKeyResolver(c)

	return c.setURL(&resolver, serviceURL)
}

// getURL constructs a URL using the provided resolver.
//
// Parameters:
//   - resolver: the resolver that builds the query from the config props.
//
// Returns:
//   - *url.URL: the service URL, with the bot token as its path.
func (c *Config) getURL(resolver types.ConfigQueryResolver) *url.URL {
	return &url.URL{
		Host:       c.Host,
		Path:       "/" + c.Path,
		Scheme:     Scheme,
		ForceQuery: true,
		RawQuery:   format.BuildQuery(resolver),
	}
}

// prepare sets Lark's host for a config without one, writes the host in lower
// case and drops the slashes around the bot token, then runs the config's checks. Reading a service URL
// and each send run it, so a config built in code reaches the webhook its URL
// would and fails as its URL would.
//
// Returns:
//   - error: the error from the config's checks, such as [ErrInvalidHost].
func (c *Config) prepare() error {
	c.Host = serviceurl.FixedHost(c.Host, larkHost, feishuHost)
	c.Path = strings.Trim(c.Path, "/")

	return c.validate()
}

// setURL updates the Config from a URL using the provided resolver.
// It sets the host, path, and query parameters, validating host and path, and
// returns an error if parsing or validation fails.
//
// Parameters:
//   - resolver: the resolver that sets the config props from the query.
//   - serviceURL: the service URL.
//
// Returns:
//   - error: an error wrapping [serviceurl.ErrInvalidQuery] for a malformed
//     query or a query prop error. Otherwise the error from the config's
//     checks, such as [ErrInvalidHost].
func (c *Config) setURL(resolver *format.PropKeyResolver, serviceURL *url.URL) error {
	// A setting that the URL leaves out gets its default.
	if err := resolver.SetDefaultProps(c); err != nil {
		return fmt.Errorf("setting default props: %w", err)
	}

	c.Host = serviceURL.Host
	c.Path = serviceURL.Path

	query, err := serviceurl.ParseQuery(serviceURL)
	if err != nil {
		return err
	}

	if err := format.ApplyQuery(resolver, query); err != nil {
		return err
	}

	return c.prepare()
}

// validate checks the host and the bot token that every request needs.
//
// Reading a service URL and each send run it, so a config built in code or
// changed by a param fails before a request.
//
// Returns:
//   - error: [ErrInvalidHost] for a host other than Lark or Feishu, and
//     [ErrNoPath] for a missing bot token. A bot token that is not one path
//     segment gives an error wrapping [serviceurl.ErrInvalidPathSegment]. It is
//     nil for a valid config.
func (c *Config) validate() error {
	if c.Host != larkHost && c.Host != feishuHost {
		return ErrInvalidHost
	}

	if c.Path == "" {
		return ErrNoPath
	}

	// The token is the last segment of the webhook URL.
	if err := serviceurl.ValidatePathSegment(c.Path); err != nil {
		return fmt.Errorf("bot token: %w", err)
	}

	return nil
}

package rocketchat

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/standard"
)

// Config holds the configuration for the Rocket.Chat service.
type Config struct {
	// EnumlessConfig provides the empty enum set, since Rocket.Chat has no
	// enum fields.
	standard.EnumlessConfig

	// UserName is the username to display for the message (optional).
	UserName string `desc:"Override webhook user" optional:"" url:"user"`
	// Host is the Rocket.Chat server hostname (required).
	Host string `desc:"Rocket.Chat server host" url:"host"`
	// Port is the Rocket.Chat server port (optional).
	Port string `desc:"Rocket.Chat server port" optional:"" url:"port"`
	// TokenA is the first part of the webhook token (required).
	TokenA string `desc:"Webhook integration ID" sensitive:"true" url:"path1"`
	// Channel is the target channel or user (optional, can include # for channels or @ for users).
	Channel string `desc:"Override webhook channel, or @user for a direct message" optional:"" url:"path3"`
	// TokenB is the second part of the webhook token (required).
	TokenB string `desc:"Webhook token" sensitive:"true" url:"path2"`
	// DisableTLS sends the webhook request over HTTP instead of HTTPS.
	DisableTLS bool `default:"no" desc:"Send over HTTP instead of HTTPS" key:"disabletls"`
	// SkipTLSVerify skips verification of the server's TLS certificate.
	SkipTLSVerify bool `default:"no" desc:"Skip TLS certificate verification" key:"skiptlsverify"`
}

// Scheme is the identifying part of this service's configuration URL.
const Scheme = "rocketchat"

// Constants for URL path parsing.
const (
	// TokenBIndex is the index for TokenB in the URL path.
	TokenBIndex = 2
	// ChannelIndex is the index for Channel in the URL path.
	ChannelIndex = 3
)

// GetURL returns a URL representation of the Config's current field values.
//
// The username is the userinfo, and the channel follows the tokens as a path
// segment: a channel without its # prefix, which [Config.SetURL] restores, or
// a user recipient with its @ prefix. A channel whose name starts with @ goes
// in the URL fragment after a trailing slash instead, so it does not read back
// as a user recipient. The query holds the config keys whose values differ
// from their defaults.
//
// Returns:
//   - A pointer to a url.URL struct representing the current configuration
func (c *Config) GetURL() *url.URL {
	resolver := format.NewPropKeyResolver(c)

	path := fmt.Sprintf("/%s/%s", c.TokenA, c.TokenB)

	var fragment string

	switch channel := strings.TrimPrefix(c.Channel, "#"); {
	case channel == "":
		// No channel, so the path ends after the tokens.
	case strings.HasPrefix(c.Channel, "#@"):
		path += "/"
		fragment = channel
	default:
		path += "/" + channel
	}

	serviceURL := &url.URL{
		User:       serviceurl.Userinfo(c.UserName, ""),
		Host:       serviceurl.JoinHost(c.Host, c.Port),
		Path:       path,
		Fragment:   fragment,
		Scheme:     Scheme,
		ForceQuery: false,
		RawQuery:   format.BuildQuery(&resolver),
	}

	return serviceURL
}

// SetURL updates the Config from a URL representation of its field values.
//
// Parameters:
//   - serviceURL: The URL to parse and extract configuration from
//
// Returns:
//   - error: An error if the URL is invalid or missing required components,
//     such as [ErrHostMissing] for a URL without a host,
//     [ErrNotEnoughArguments] for a missing or empty integration ID or token,
//     [ErrInvalidChannel] for a channel with a slash or path segments after the
//     channel, [serviceurl.ErrInvalidHost] for a host that is not a hostname or
//     a bracketed IPv6 address, an error wrapping [serviceurl.ErrInvalidQuery]
//     for a malformed query, or [format.ErrInvalidConfigKey] for an unknown
//     query key. A rejected URL leaves the config unchanged.
func (c *Config) SetURL(serviceURL *url.URL) error {
	resolver := format.NewPropKeyResolver(c)

	return c.setURL(&resolver, serviceURL)
}

// setURL reads a service URL into the config through resolver, as
// [Config.SetURL] describes.
//
// Parameters:
//   - resolver: the config's resolver. A copy of it bound to the config's
//     copy applies the query keys.
//   - serviceURL: the service URL.
//
// Returns:
//   - error: the errors [Config.SetURL] lists.
func (c *Config) setURL(resolver *format.PropKeyResolver, serviceURL *url.URL) error {
	userName := serviceURL.User.Username()

	host, port, err := serviceurl.SplitHost(serviceURL)
	if err != nil {
		return fmt.Errorf("parsing host: %w", err)
	}

	// An escaped slash stays in its segment, so a token or channel holding one
	// is rejected.
	path := serviceurl.SplitEscapedPath(serviceURL.EscapedPath())

	// A URL without a channel segment, or with an empty one, names no channel.
	var channel string

	if len(path) > ChannelIndex {
		switch {
		case serviceURL.Fragment != "":
			channel = "#" + serviceURL.Fragment
		case path[ChannelIndex] == "":
			// A trailing slash after the tokens names no channel.
		case !strings.HasPrefix(path[ChannelIndex], "@"):
			channel = "#" + path[ChannelIndex]
		default:
			channel = path[ChannelIndex]
		}
	}

	// The channel path segment GetURL writes holds no further segments, though
	// a trailing slash is fine.
	if len(path) > ChannelIndex+1 && strings.Join(path[ChannelIndex+1:], "") != "" {
		return ErrInvalidChannel
	}

	next := *c
	next.Port = port
	next.UserName = userName
	next.Host = host
	next.Channel = channel
	// A token the path leaves out is empty, not the one an earlier URL set.
	next.TokenA = ""
	next.TokenB = ""

	if len(path) > 1 {
		next.TokenA = path[1]
	}

	if len(path) > TokenBIndex {
		next.TokenB = path[TokenBIndex]
	}

	// The URL is read into a copy, so a rejected URL leaves the config
	// unchanged.
	if err := next.validate(); err != nil {
		return err
	}

	// The query keys start from their defaults, so a key the URL leaves out
	// does not keep the value an earlier URL set.
	bound := resolver.Bind(&next)
	if err := bound.SetDefaultProps(&next); err != nil {
		return fmt.Errorf("setting default props: %w", err)
	}

	query, err := serviceurl.ParseQuery(serviceURL)
	if err != nil {
		return err
	}

	if err := format.ApplyQuery(&bound, query); err != nil {
		return err
	}

	*c = next

	return nil
}

// validate checks that the config names a webhook and a channel it can post to.
//
// Reading a service URL and each send run it, so a config built in code fails
// before a request.
//
// Returns:
//   - error: [ErrHostMissing] for a config without a host. An error wrapping
//     [serviceurl.ErrInvalidHost] for a host that holds a port or brackets. An
//     error wrapping [serviceurl.ErrInvalidPort] for a port that is not a
//     number from 1 to 65535. [ErrNotEnoughArguments] without the integration
//     ID or the token. An error wrapping [serviceurl.ErrInvalidPathSegment] for
//     an integration ID or token that is not one segment of the webhook path.
//     [ErrInvalidChannel] for a channel with a slash. Otherwise nil.
func (c *Config) validate() error {
	// A Rocket.Chat server has no default host.
	if c.Host == "" {
		return ErrHostMissing
	}

	if err := serviceurl.ValidateHostName(c.Host); err != nil {
		return fmt.Errorf("host: %w", err)
	}

	if _, err := serviceurl.ParsePort(c.Port); err != nil {
		return fmt.Errorf("port: %w", err)
	}

	// The webhook URL needs both the integration ID and the token.
	if c.TokenA == "" || c.TokenB == "" {
		return ErrNotEnoughArguments
	}

	if err := serviceurl.ValidatePathSegment(c.TokenA); err != nil {
		return fmt.Errorf("integration ID: %w", err)
	}

	if err := serviceurl.ValidatePathSegment(c.TokenB); err != nil {
		return fmt.Errorf("token: %w", err)
	}

	// A channel name cannot hold a slash, which only a URL fragment can carry.
	if strings.Contains(c.Channel, "/") {
		return ErrInvalidChannel
	}

	return nil
}

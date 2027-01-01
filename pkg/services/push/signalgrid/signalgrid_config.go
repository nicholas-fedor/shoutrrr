package signalgrid

import (
	"fmt"
	"net/url"

	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Config holds settings for the Signalgrid notification service.
type Config struct {
	// urlKeys records the keys that the URL set, so the URL the config writes
	// keeps the type key at its default and the level param leaves it alone.
	urlKeys

	// ClientKey is the Signalgrid client key used to authenticate Push API requests.
	ClientKey string `desc:"Signalgrid client key" sensitive:"true" url:"user"`
	// Channel is the destination channel token.
	Channel string `desc:"Signalgrid channel token" sensitive:"true" url:"host"`
	// Title is an optional notification title. It is omitted from the API request when empty.
	Title string `desc:"Notification title" key:"title" optional:""`
	// Type is the visual severity of the notification. Default: INFO.
	Type notificationType `default:"INFO" desc:"Notification severity (CRIT, WARN, INFO, SUCCESS)" key:"type" levelmapped:"true"`
	// Critical delivers the notification as a critical alert when true.
	Critical bool `default:"No" desc:"Deliver as a critical alert" key:"critical"`
}

// urlKeys records the keys that a config's URL set. It is an alias, so the
// field that embeds it stays unexported.
type urlKeys = format.URLKeys

// Service identity.
const (
	// Scheme identifies this service in configuration URLs.
	Scheme = "signalgrid"
)

// Enums returns the fields that use an EnumFormatter for their values.
//
// Returns:
//   - A map of config field names to their enum formatters.
func (*Config) Enums() map[string]types.EnumFormatter {
	return map[string]types.EnumFormatter{
		"Type": NotificationType.Enum,
	}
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

// getURL constructs a service URL from the current configuration.
//
// Parameters:
//   - resolver: Resolver used to encode query parameters from config fields.
//
// Returns:
//   - The service URL with the client key as userinfo and the channel as host.
func (c *Config) getURL(resolver types.ConfigQueryResolver) *url.URL {
	return &url.URL{
		Scheme:   Scheme,
		User:     url.User(c.ClientKey),
		Host:     c.Channel,
		RawQuery: format.BuildQuery(resolver),
	}
}

// setURL updates the configuration from a service URL.
//
// Parameters:
//   - resolver: Resolver used to apply query parameters to config fields.
//   - serviceURL: The service URL to parse.
//
// Returns:
//   - error: an error wrapping [serviceurl.ErrInvalidQuery] for a malformed
//     query, or a query parameter error. Otherwise the error from the config's
//     checks, such as one wrapping [serviceurl.ErrInvalidHost] for a channel
//     token that a URL host cannot hold.
func (c *Config) setURL(resolver *format.PropKeyResolver, serviceURL *url.URL) error {
	// A setting that the URL leaves out gets its default.
	if err := resolver.SetDefaultProps(c); err != nil {
		return fmt.Errorf("setting default props: %w", err)
	}

	if serviceURL.User != nil {
		c.ClientKey = serviceURL.User.Username()
	} else {
		c.ClientKey = ""
	}

	c.Channel = serviceURL.Host

	query, err := serviceurl.ParseQuery(serviceURL)
	if err != nil {
		return err
	}

	if err := format.ApplyQuery(resolver, query); err != nil {
		return err
	}

	return c.validate()
}

// validate checks that the config has a client key, a channel token, and a
// defined type.
//
// Reading a service URL and each send run it, so a config built in code fails
// before a request.
//
// Returns:
//   - error: [ErrClientKeyMissing] or [ErrChannelMissing] for a missing field.
//     A channel token that a URL host cannot hold gives an error wrapping
//     [serviceurl.ErrInvalidHost]. A type that is not one of its values gives
//     an error wrapping [format.ErrInvalidEnumValue]. Otherwise nil.
func (c *Config) validate() error {
	if c.ClientKey == "" {
		return ErrClientKeyMissing
	}

	if c.Channel == "" {
		return ErrChannelMissing
	}

	if err := serviceurl.ValidateHostToken(c.Channel); err != nil {
		return fmt.Errorf("channel token: %w", err)
	}

	if err := format.CheckEnumValue(NotificationType.Enum, int(c.Type)); err != nil {
		return fmt.Errorf("type: %w", err)
	}

	return nil
}

package matrix

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/nicholas-fedor/shoutrrr/internal/lists"
	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Config is the configuration for the matrix service.
type Config struct {
	// User is the user name for a password login, or empty to use Password
	// as an access token.
	User string `desc:"Username or empty when using access token" optional:"" url:"user"`

	// Password is the user's password, or the access token when User is
	// empty.
	Password string `desc:"Password or access token" sensitive:"true" url:"password"`
	// Host is the homeserver host, with an optional port.
	Host string `url:"host"`
	// Title goes before the message, as a heading in an HTML message.
	Title string `default:"" desc:"Notification title, optionally set by the sender" key:"title"`
	// Rooms lists the room aliases, or room IDs starting with !, to send to.
	// Without rooms the message goes to every joined room.
	Rooms []string `desc:"Room aliases, or with ! prefix, room IDs" key:"rooms,room" optional:""`
	// Format is the format the message is written in.
	Format messageFormat `default:"Text" desc:"Format the message is written in" key:"format"`
	// DisableTLS connects to the homeserver over HTTP instead of HTTPS.
	DisableTLS bool `default:"No" desc:"Connect over HTTP instead of HTTPS" key:"disabletls"`
	// SkipTLSVerify skips verification of the homeserver's TLS certificate.
	SkipTLSVerify bool `default:"No" desc:"Skip TLS certificate verification" key:"skiptlsverify"`
}

// loginKey identifies the account a password login is made for. Two configs
// with the same key log in to the same account, so they can share its access
// token.
type loginKey struct {
	// host is the homeserver.
	host string
	// user is the user that logs in.
	user string
	// password is the password the login uses.
	password string
}

// Enums returns the fields that use an EnumFormatter for their values.
//
// Returns:
//   - map[string]types.EnumFormatter: the format formatter by field name.
func (*Config) Enums() map[string]types.EnumFormatter {
	return map[string]types.EnumFormatter{
		"Format": formats,
	}
}

// GetURL returns a URL representation of it's current field values.
//
// Returns:
//   - *url.URL: the service URL.
func (c *Config) GetURL() *url.URL {
	resolver := format.NewPropKeyResolver(c)

	return c.getURL(&resolver)
}

// SetURL updates a ServiceConfig from a URL representation of it's field values.
//
// The URL replaces the whole config, so an option it leaves out takes its
// default. A URL without rooms sends to every joined room, whatever rooms the
// config held before.
//
// Parameters:
//   - serviceURL: the service URL.
//
// Returns:
//   - error: the error from reading the URL, such as [ErrMissingCredentials]
//     or [ErrMissingHost].
func (c *Config) SetURL(serviceURL *url.URL) error {
	resolver := format.NewPropKeyResolver(c)

	return c.setURL(&resolver, serviceURL)
}

// apiScheme returns the URL scheme of the homeserver API.
//
// Returns:
//   - string: http when TLS is disabled, and https otherwise.
func (c *Config) apiScheme() string {
	if c.DisableTLS {
		return schemeHTTP
	}

	return schemeHTTPS
}

// getURL constructs a URL from the Config's fields using the provided resolver.
//
// Parameters:
//   - resolver: the resolver that builds the query from the config props.
//
// Returns:
//   - *url.URL: the service URL, with the user and password as its userinfo.
func (c *Config) getURL(resolver types.ConfigQueryResolver) *url.URL {
	return &url.URL{
		User:       url.UserPassword(c.User, c.Password),
		Host:       c.Host,
		Scheme:     Scheme,
		ForceQuery: true,
		RawQuery:   format.BuildQuery(resolver),
	}
}

// loginKey returns the account a password login with this config is made for.
//
// Returns:
//   - loginKey: the homeserver, user, and password.
func (c *Config) loginKey() loginKey {
	return loginKey{host: c.Host, user: c.User, password: c.Password}
}

// prepare normalizes the rooms and checks the config.
//
// It drops the empty rooms, as reading a list setting does. It trims each other
// room and starts a room without a # or ! sigil with #, so it names an alias.
// Reading a service URL and each send run it, so a send reaches the rooms that
// its URL names. A config built in code also fails its checks before the login
// or any request. A changed room goes into a new slice, so a send never writes
// to the rooms of the config it was copied from.
//
// Returns:
//   - error: the error from the config's checks, such as
//     [ErrMissingCredentials].
func (c *Config) prepare() error {
	c.Rooms = lists.NonEmpty(c.Rooms)

	var rooms []string

	for index, room := range c.Rooms {
		trimmed := strings.TrimSpace(room)
		if trimmed != "" && !strings.HasPrefix(trimmed, aliasSigil) && !strings.HasPrefix(trimmed, roomIDSigil) {
			trimmed = aliasSigil + trimmed
		}

		if trimmed == room {
			continue
		}

		if rooms == nil {
			rooms = slices.Clone(c.Rooms)
			c.Rooms = rooms
		}

		rooms[index] = trimmed
	}

	return c.validate()
}

// sendBudget returns the send budget that [Service.ServiceTimeout] describes,
// for a config with the send's params applied.
//
// Returns:
//   - time.Duration: the budget for the send.
func (c *Config) sendBudget() time.Duration {
	budget := defaultHTTPTimeout * minRequestsPerSend
	if rooms := len(lists.NonEmpty(c.Rooms)); rooms > 0 {
		budget = roomBudget.Total(rooms)
	}

	if c.User != "" {
		budget += defaultHTTPTimeout * loginRequests
	}

	return budget
}

// setURL updates the Config from a URL using the provided resolver.
//
// Parameters:
//   - resolver: the resolver that sets the config props from the query.
//   - serviceURL: the service URL.
//
// Returns:
//   - error: an error wrapping [serviceurl.ErrInvalidQuery] for a malformed
//     query, a query prop error, or the error from the config's checks, such as
//     [ErrMissingCredentials].
func (c *Config) setURL(resolver *format.PropKeyResolver, serviceURL *url.URL) error {
	c.User = serviceURL.User.Username()
	c.Password, _ = serviceURL.User.Password()
	c.Host = serviceURL.Host

	// The options start from their defaults, so an option the URL leaves out
	// does not keep the value an earlier URL set.
	if err := resolver.SetDefaultProps(c); err != nil {
		return fmt.Errorf("setting default props: %w", err)
	}

	query, err := serviceurl.ParseQuery(serviceURL)
	if err != nil {
		return err
	}

	if err := format.ApplyQuery(resolver, query); err != nil {
		return err
	}

	return c.prepare()
}

// validate checks the config's credentials, host, and format.
//
// An empty password or access token cannot authenticate.
//
// Returns:
//   - error: [ErrMissingCredentials] for a config without a password or access
//     token, or [ErrMissingHost] for a config without a host. An error wrapping
//     [serviceurl.ErrInvalidHost] or [serviceurl.ErrInvalidPort] for a host
//     that a URL cannot hold. An error wrapping [format.ErrInvalidEnumValue]
//     for a format outside the enum. Otherwise nil.
func (c *Config) validate() error {
	if c.Password == "" {
		return ErrMissingCredentials
	}

	// The host may carry a port, so a port alone names no host.
	host, _, err := serviceurl.SplitHost(&url.URL{Host: c.Host})
	if err != nil {
		return fmt.Errorf("host: %w", err)
	}

	if host == "" {
		return ErrMissingHost
	}

	if err := format.CheckEnumValue(formats, int(c.Format)); err != nil {
		return fmt.Errorf("format: %w", err)
	}

	return nil
}

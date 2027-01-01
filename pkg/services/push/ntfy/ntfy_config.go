package ntfy

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/lists"
	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Config holds the configuration for the Ntfy service.
type Config struct {
	// urlKeys records the keys that the URL set, so the URL the config writes
	// keeps the priority key at its default and the level param leaves it alone.
	urlKeys

	// Title is the message title.
	Title string `default:"" desc:"Message title" key:"title"`
	// Host is the ntfy server host, with an optional port.
	Host string `default:"ntfy.sh" desc:"Server hostname and port" url:"host"`
	// Topic is the topic to publish to, written as the path of the service
	// URL. Segments before the last one are the server's base path, such as
	// for a server behind a reverse proxy.
	Topic string `desc:"Target topic name" required:"" url:"path"`
	// Password is the password for HTTP Basic authentication.
	Password string `desc:"Auth password" optional:"" sensitive:"true" url:"password"`
	// Username is the username for HTTP Basic authentication.
	Username string `desc:"Auth username" optional:"" url:"user"`
	// Token is the access token for Bearer authentication. It takes
	// precedence over Username and Password.
	Token string `desc:"Access token for Bearer auth, takes precedence over username and password" key:"token" optional:"" sensitive:"true"`
	// Scheme is the server's protocol, http or https. The scheme key sets
	// DisableTLS instead, with http turning TLS off. A Scheme of http set in
	// code turns TLS off while DisableTLS is false, and GetURL writes it as
	// disabletls. Reading the scheme or disabletls key resets it to https.
	//
	// Deprecated: Use [Config.DisableTLS], which the disabletls key sets.
	Scheme string `default:"https" desc:"Deprecated: use disabletls. Server protocol, http or https" key:"scheme" replacedby:"disabletls" replacedvalues:"http=yes,https=no"`
	// Click is the URL opened when the notification is tapped.
	Click string `desc:"Website opened when notification is clicked" key:"click" optional:""`
	// Attach is the URL of a file to attach.
	Attach string `desc:"URL of an attachment, see attach via URL" key:"attach" optional:""`
	// Filename is the attachment's file name.
	Filename string `desc:"File name of the attachment" key:"filename" optional:""`
	// Delay schedules delivery for a timestamp or after a duration.
	Delay string `desc:"Timestamp or duration for delayed delivery, see https://docs.ntfy.sh/publish/#scheduled-delivery" key:"delay,at,in" optional:""`
	// Email forwards the notification to this e-mail address.
	Email string `desc:"E-mail address for e-mail notifications" key:"email" optional:""`
	// Icon is the URL of the notification icon.
	Icon string `desc:"URL to use as notification icon" key:"icon" optional:""`
	// Tags lists the message tags. Tags that match an emoji short code show
	// as that emoji.
	Tags []string `desc:"List of tags that may or not map to emojis" key:"tags" optional:""`
	// Actions lists the action buttons, separated by semicolons.
	Actions []string `desc:"Custom user action buttons for notifications, see https://docs.ntfy.sh/publish/#action-buttons" key:"actions" optional:"" sep:";"`
	// Priority is the message priority, from Min to Max. When neither the URL
	// nor the send sets it, the level param chooses it.
	Priority priority `default:"default" desc:"Message priority with 1=min, 3=default and 5=max" key:"priority" levelmapped:"true"`
	// Markdown renders the message as Markdown.
	Markdown bool `default:"no" desc:"Enable Markdown formatting, see https://docs.ntfy.sh/publish/#markdown-formatting" key:"markdown"`
	// Cache keeps the message on the server for clients that connect later.
	Cache bool `default:"yes" desc:"Cache messages" key:"cache"`
	// Firebase forwards the message to Firebase Cloud Messaging for Android
	// clients.
	Firebase bool `default:"yes" desc:"Send to firebase" key:"firebase"`
	// SkipTLSVerify skips verification of the server's TLS certificate.
	SkipTLSVerify bool `default:"no" deprecatedkeys:"disabletlsverification" desc:"Skip TLS certificate verification" key:"skiptlsverify"`
	// DisableTLSVerification is the old name of SkipTLSVerify. When
	// SkipTLSVerify is off, setting it skips verification too.
	//
	// Deprecated: Use [Config.SkipTLSVerify], which the skiptlsverify key sets.
	DisableTLSVerification bool `deprecated:"SkipTLSVerify"`
	// DisableTLS publishes over HTTP whatever Scheme says.
	DisableTLS bool `default:"no" desc:"Send over HTTP instead of HTTPS" key:"disabletls"`
}

// urlKeys records the keys that a config's URL set. It is an alias, so the
// field that embeds it stays unexported.
type urlKeys = format.URLKeys

// Identifiers and defaults for this service's configuration URL.
const (
	// Scheme is the identifying part of this service's configuration URL.
	Scheme = "ntfy"
	// DefaultHost is the public ntfy server a URL without a host uses.
	DefaultHost = "ntfy.sh"
)

// Schemes of the API URL.
const (
	// schemeHTTP publishes over plain HTTP.
	schemeHTTP = "http"
	// schemeHTTPS publishes over HTTPS, the default.
	schemeHTTPS = "https"
)

// maxTopicNameLength is the longest topic name ntfy accepts, in bytes.
const maxTopicNameLength = 64

// Errors for an invalid topic in the config URL.
var (
	// ErrTopicRequired indicates that the topic is missing from the config URL.
	ErrTopicRequired = errors.New("topic is required")
	// ErrInvalidTopic indicates a topic name that ntfy does not accept, or a
	// path with an empty segment.
	ErrInvalidTopic = errors.New("invalid topic: use up to 64 letters, digits, underscores, and dashes")
)

// topicNameBytes marks the bytes a topic name may hold, which are ASCII
// letters, digits, dashes, and underscores.
var topicNameBytes = func() [256]bool {
	var table [256]bool

	for c := range table {
		table[c] = 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '-' || c == '_'
	}

	return table
}()

// Enums returns the fields that use an EnumFormatter for their values.
//
// Returns:
//   - map[string]types.EnumFormatter: the priority formatter by field name.
func (*Config) Enums() map[string]types.EnumFormatter {
	return map[string]types.EnumFormatter{
		"Priority": Priority.Enum,
	}
}

// GetAPIURL constructs the API URL for the Ntfy service based on the configuration.
// It uses HTTP when TLS is disabled or the deprecated Scheme is http, and HTTPS
// otherwise.
//
// Returns:
//   - string: the URL of the topic, after its base path when the config has one.
func (c *Config) GetAPIURL() string {
	// A config built in code may not have its default host or its synced
	// deprecated fields yet, so the URL is built from a copy that has them.
	config := *c
	_, _ = format.SyncDeprecatedFields(&config) //nolint:errcheck // An invalid scheme leaves TLS as DisableTLS says.
	_ = config.applyDefaultHost()               //nolint:errcheck // An invalid host is used as written, and a request to it fails.

	return config.apiURL(config.Topic)
}

// GetURL returns a URL representation of the Config's current field values.
// A value set through a deprecated field is written under its replacement's
// key, so a Scheme of http set in code is written as disabletls. The
// deprecated scheme key is never written.
//
// Returns:
//   - *url.URL: the service URL.
func (c *Config) GetURL() *url.URL {
	resolver := format.NewPropKeyResolver(c)

	return c.getURL(&resolver)
}

// QueryFields returns the list of query parameter names for the Config struct.
//
// Returns:
//   - []string: the query keys.
func (c *Config) QueryFields() []string {
	return format.GetConfigQueryResolver(c).QueryFields()
}

// SetURL updates the Config from a URL representation of its field values.
//
// Parameters:
//   - serviceURL: the service URL.
//
// Returns:
//   - error: the error from reading the URL, such as [ErrTopicRequired] or
//     [ErrInvalidTopic].
func (c *Config) SetURL(serviceURL *url.URL) error {
	resolver := format.NewPropKeyResolver(c)

	return c.setURL(&resolver, serviceURL)
}

// apiURL returns the server URL with a path, using HTTP when TLS is disabled
// and HTTPS otherwise.
//
// Parameters:
//   - urlPath: the URL path, with or without its first slash.
//
// Returns:
//   - string: the URL.
func (c *Config) apiURL(urlPath string) string {
	scheme := schemeHTTPS
	if c.DisableTLS {
		scheme = schemeHTTP
	}

	apiURL := url.URL{
		Scheme: scheme,
		Host:   c.Host,
		Path:   urlPath, // String adds the slash after the host when urlPath has none.
	}

	return apiURL.String()
}

// applyDefaultHost sets a host without a hostname to [DefaultHost] and keeps
// its port. An empty host and a port alone have no hostname. A URL without a
// host gets the same server.
//
// Returns:
//   - error: an error wrapping a host error such as [serviceurl.ErrInvalidHost]
//     for a host that is not a hostname or a bracketed IPv6 address, or nil.
func (c *Config) applyDefaultHost() error {
	host, port, err := serviceurl.SplitHost(&url.URL{Host: c.Host})
	if err != nil {
		return fmt.Errorf("parsing host: %w", err)
	}

	if host == "" {
		c.Host = serviceurl.JoinHost(DefaultHost, port)
	}

	return nil
}

// getURL constructs a URL from the Config's fields using the provided resolver.
//
// Parameters:
//   - resolver: the resolver that builds the query from the config props.
//
// Returns:
//   - *url.URL: the service URL, with the topic as its path.
func (c *Config) getURL(resolver types.ConfigQueryResolver) *url.URL {
	topicPath := c.Topic
	if !strings.HasPrefix(c.Topic, "/") {
		topicPath = "/" + topicPath
	}

	return &url.URL{
		Host:       c.Host,
		Scheme:     Scheme,
		ForceQuery: true,
		Path:       topicPath,
		RawQuery:   format.BuildQuery(resolver),
		User:       serviceurl.Userinfo(c.Username, c.Password),
	}
}

// prepare drops the empty tags and actions, as reading a list setting does.
// It gives a host without a hostname the default server. Then it checks the
// topic and the priority.
//
// Reading a service URL and each send run it, so a config built in code sends
// the tags and actions its URL would, and fails before a request as its URL
// would.
//
// Returns:
//   - error: a host error such as [serviceurl.ErrInvalidHost] for a host that
//     is not a hostname or a bracketed IPv6 address. [ErrTopicRequired] for a
//     missing topic. [ErrInvalidTopic] for an invalid topic name or an empty
//     path segment. An error wrapping [serviceurl.ErrInvalidPathSegment] for a
//     base path with a "." or ".." segment. An error wrapping
//     [format.ErrInvalidEnumValue] for a priority that is not one of its
//     values. Otherwise nil.
func (c *Config) prepare() error {
	c.Tags = lists.NonEmpty(c.Tags)
	c.Actions = lists.NonEmpty(c.Actions)

	if err := c.applyDefaultHost(); err != nil {
		return err
	}

	if c.Topic == "" {
		return ErrTopicRequired
	}

	if err := format.CheckEnumValue(Priority.Enum, int(c.Priority)); err != nil {
		return fmt.Errorf("priority: %w", err)
	}

	return validateTopicPath(c.Topic)
}

// setURL updates the Config from a URL using the provided resolver.
//
// A URL without a host uses [DefaultHost], keeping any port. The topic is the
// URL path without its first slash. Its last segment is the
// topic name, which must follow ntfy's rule, and any segments before it form a
// base path, such as for a server behind a reverse proxy.
//
// Parameters:
//   - resolver: the resolver that sets the query parameters.
//   - serviceURL: the service URL.
//
// Returns:
//   - error: a host error such as [serviceurl.ErrInvalidHost]. An error
//     wrapping [serviceurl.ErrInvalidQuery] for a malformed query, or a query
//     parameter error, such as a scheme other than http or https. Otherwise the
//     error from the config's checks, such as [ErrInvalidTopic] for an invalid
//     topic name.
func (c *Config) setURL(resolver *format.PropKeyResolver, serviceURL *url.URL) error {
	// A setting that the URL leaves out gets its default.
	if err := resolver.SetDefaultProps(c); err != nil {
		return fmt.Errorf("setting default props: %w", err)
	}

	if serviceURL.User != nil {
		password, _ := serviceURL.User.Password()
		c.Password = password
		c.Username = serviceURL.User.Username()
	} else {
		c.Password = ""
		c.Username = ""
	}

	host, port, err := serviceurl.SplitHost(serviceURL)
	if err != nil {
		return fmt.Errorf("parsing host: %w", err)
	}

	c.Host = serviceurl.JoinHost(host, port)
	c.Topic = strings.TrimPrefix(serviceURL.Path, "/")

	// A literal semicolon in the query is a value, such as between actions.
	// The query is read from a copy, so the caller's URL is not changed.
	queryURL := *serviceURL
	queryURL.RawQuery = strings.ReplaceAll(queryURL.RawQuery, ";", "%3b")

	query, err := serviceurl.ParseQuery(&queryURL)
	if err != nil {
		return err
	}

	if err := format.ApplyQuery(resolver, query); err != nil {
		return err
	}

	return c.prepare()
}

// isTopicName reports whether name is a topic name ntfy accepts.
//
// ntfy's server takes 1 to 64 ASCII letters, digits, dashes, and
// underscores.
//
// Parameters:
//   - name: the topic name, without a base path.
//
// Returns:
//   - bool: true for a topic name ntfy accepts.
func isTopicName(name string) bool {
	if name == "" || len(name) > maxTopicNameLength {
		return false
	}

	for i := range len(name) {
		if !topicNameBytes[name[i]] {
			return false
		}
	}

	return true
}

// validateTopicPath checks a topic name, optionally after a server's base path.
// The topic name follows ntfy's rule of up to 64 letters, digits, underscores,
// and dashes. The base path has no empty segment, and no "." or ".." segment.
//
// Parameters:
//   - topicPath: the URL path without its first slash.
//
// Returns:
//   - error: [ErrInvalidTopic] for an invalid topic name or an empty segment.
//     An error wrapping [serviceurl.ErrInvalidPathSegment] for a base path with
//     a "." or ".." segment. Otherwise nil.
func validateTopicPath(topicPath string) error {
	dir, name := path.Split(topicPath)
	if !isTopicName(name) {
		return ErrInvalidTopic
	}

	if dir == "" {
		return nil
	}

	base := dir[:len(dir)-1]

	// A leading, trailing, or doubled slash leaves an empty segment.
	if base == "" || base[0] == '/' || base[len(base)-1] == '/' || strings.Contains(base, "//") {
		return ErrInvalidTopic
	}

	if err := serviceurl.ValidatePathSegments(base); err != nil {
		return fmt.Errorf("topic base path: %w", err)
	}

	return nil
}

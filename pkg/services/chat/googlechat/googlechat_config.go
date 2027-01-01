package googlechat

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Config holds the configuration for the Google Chat service.
type Config struct {
	// Host is the webhook host. Only [DefaultHost] is valid, and an empty host
	// selects it.
	Host string `default:"chat.googleapis.com" desc:"Webhook host" url:"Host"`
	// Path is the webhook path, such as /v1/spaces/SPACE/messages.
	Path string `desc:"Webhook path, such as /v1/spaces/SPACE_ID/messages" url:"Path"`
	// Token is the webhook's token query parameter.
	Token string `desc:"Webhook token" key:"token" sensitive:"true"`
	// Key is the webhook's key query parameter.
	Key string `desc:"Webhook key" key:"key" sensitive:"true"`
	// ThreadKey names the thread that the message goes to. Without one, each
	// message starts a new thread.
	ThreadKey string `default:"" desc:"Name of the thread to post to, any text" key:"threadkey"`
	// MessageReplyOption decides what happens when the message cannot join the
	// thread. It has no effect without a thread key.
	MessageReplyOption replyOption `default:"REPLY_MESSAGE_FALLBACK_TO_NEW_THREAD" desc:"What to do when the message cannot join the thread" key:"messagereplyoption"`
}

// Service identity and URL defaults.
const (
	// Scheme identifies this service in configuration URLs.
	Scheme = "googlechat"
	// DefaultHost is the Google Chat API host, the only host of a webhook.
	DefaultHost = "chat.googleapis.com"
)

// Static error definitions.
var (
	// ErrInvalidHost indicates a host other than [DefaultHost], which would
	// receive the webhook's key and token.
	ErrInvalidHost = errors.New("invalid host, use '" + DefaultHost + "'")
	// ErrMissingKey indicates a service URL without the webhook key.
	ErrMissingKey = errors.New("missing field 'key'")
	// ErrMissingToken indicates a service URL without the webhook token.
	ErrMissingToken = errors.New("missing field 'token'")
	// ErrMissingPath indicates a service URL without the webhook path, such as
	// /v1/spaces/SPACE_ID/messages.
	ErrMissingPath = errors.New("missing webhook path")
)

// Enums returns the formatters for the config's enum fields.
//
// Returns:
//   - map[string]types.EnumFormatter: the formatter of each enum field, by
//     field name.
func (c *Config) Enums() map[string]types.EnumFormatter {
	return map[string]types.EnumFormatter{
		"MessageReplyOption": replyOptions,
	}
}

// GetURL returns the URL representation of the configuration.
//
// Returns:
//   - *url.URL: the service URL.
func (c *Config) GetURL() *url.URL {
	resolver := format.NewPropKeyResolver(c)

	return c.getURL(&resolver)
}

// SetURL updates the configuration from a URL.
//
// Parameters:
//   - serviceURL: the service URL.
//
// Returns:
//   - error: the error from reading the URL, such as [ErrMissingKey],
//     [ErrMissingToken], or [ErrMissingPath].
func (c *Config) SetURL(serviceURL *url.URL) error {
	resolver := format.NewPropKeyResolver(c)

	return c.setURL(&resolver, serviceURL)
}

// getURL constructs the URL from the configuration using the provided resolver.
//
// Parameters:
//   - resolver: the resolver that builds the query from the config props.
//
// Returns:
//   - *url.URL: the service URL, with the key and token in its query.
func (c *Config) getURL(resolver types.ConfigQueryResolver) *url.URL {
	// In a URL without a host, a path without a leading slash would read back
	// as the host.
	path := c.Path
	if path != "" && !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	return &url.URL{
		Host:     c.Host,
		Path:     path,
		RawQuery: format.BuildQuery(resolver),
		Scheme:   Scheme,
	}
}

// prepare sets the host of a config without one, or with another letter case,
// to [DefaultHost], then runs the config's checks. Reading a service URL and
// each send run it, so a config built in code sends as its URL would.
//
// Returns:
//   - error: the error from the config's checks, such as [ErrMissingKey].
func (c *Config) prepare() error {
	c.Host = serviceurl.FixedHost(c.Host, DefaultHost)

	return c.validate()
}

// setURL updates the configuration from a URL using the provided resolver.
//
// Parameters:
//   - resolver: the resolver that sets the config props from the query.
//   - serviceURL: the service URL.
//
// Returns:
//   - error: an error wrapping [serviceurl.ErrInvalidQuery] for a malformed
//     query or [format.ErrInvalidConfigKey] for an unknown key. Otherwise the
//     error from the config's checks, such as [ErrMissingKey].
func (c *Config) setURL(resolver *format.PropKeyResolver, serviceURL *url.URL) error {
	// The settings start from their defaults, so one that the URL leaves out
	// does not keep the value an earlier URL set.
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

// validate checks that the config names a webhook of Google Chat, whose URL
// always carries a space path, a key and a token.
//
// Returns:
//   - error: [ErrMissingKey] or [ErrMissingToken] for an empty key or token,
//     [ErrInvalidHost] for a host other than [DefaultHost], and
//     [ErrMissingPath] for a path without a segment. A path with a "." or ".."
//     segment gives an error wrapping [serviceurl.ErrInvalidPathSegment]. A
//     reply option outside its enum gives the enum's error.
func (c *Config) validate() error {
	if c.Key == "" {
		return ErrMissingKey
	}

	if c.Token == "" {
		return ErrMissingToken
	}

	if c.Host != DefaultHost {
		return ErrInvalidHost
	}

	if strings.Trim(c.Path, "/") == "" {
		return ErrMissingPath
	}

	if err := serviceurl.ValidatePathSegments(c.Path); err != nil {
		return fmt.Errorf("space path: %w", err)
	}

	if err := format.CheckEnumValue(replyOptions, int(c.MessageReplyOption)); err != nil {
		return fmt.Errorf("message reply option: %w", err)
	}

	return nil
}

package googlechat

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/standard"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Config holds the configuration for the Google Chat service.
type Config struct {
	// EnumlessConfig provides the empty enum set, since Google Chat has no
	// enum fields.
	standard.EnumlessConfig

	// Host is the webhook host. An empty host uses [DefaultHost].
	Host string `default:"chat.googleapis.com"`
	// Path is the webhook path, such as /v1/spaces/SPACE/messages.
	Path string
	// Token is the webhook's token query parameter.
	Token string `sensitive:"true"`
	// Key is the webhook's key query parameter.
	Key string `sensitive:"true"`
}

// Service identity and URL defaults.
const (
	// Scheme identifies this service in configuration URLs.
	Scheme = "googlechat"
	// DefaultHost is the Google Chat API host a URL without a host uses.
	DefaultHost = "chat.googleapis.com"
)

// Static error definitions.
var (
	// ErrMissingKey indicates a service URL without the webhook key.
	ErrMissingKey = errors.New("missing field 'key'")
	// ErrMissingToken indicates a service URL without the webhook token.
	ErrMissingToken = errors.New("missing field 'token'")
	// ErrMissingPath indicates a service URL without the webhook path, such as
	// /v1/spaces/SPACE_ID/messages.
	ErrMissingPath = errors.New("missing webhook path")
)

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
//   - types.ConfigQueryResolver: unused.
//
// Returns:
//   - *url.URL: the service URL, with the key and token in its query.
func (c *Config) getURL(_ types.ConfigQueryResolver) *url.URL {
	query := url.Values{}
	query.Set("key", c.Key)
	query.Set("token", c.Token)

	// In a URL without a host, a path without a leading slash would read back
	// as the host.
	path := c.Path
	if path != "" && !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	return &url.URL{
		Host:     c.Host,
		Path:     path,
		RawQuery: query.Encode(),
		Scheme:   Scheme,
	}
}

// setURL updates the configuration from a URL using the provided resolver.
// A URL without a host uses [DefaultHost].
//
// Parameters:
//   - types.ConfigQueryResolver: unused.
//   - serviceURL: the service URL.
//
// Returns:
//   - error: an error wrapping [serviceurl.ErrInvalidQuery] for a malformed
//     query, or the error from the config's checks, such as [ErrMissingKey].
func (c *Config) setURL(_ types.ConfigQueryResolver, serviceURL *url.URL) error {
	c.Host = serviceURL.Host
	c.Host = c.webhookHost()
	c.Path = serviceURL.Path

	query, err := serviceurl.ParseQuery(serviceURL)
	if err != nil {
		return err
	}

	c.Key = query.Get("key")
	c.Token = query.Get("token")

	return c.validate()
}

// validate checks that the config names a webhook.
//
// A Google Chat webhook URL always carries a space path, a key, and a token.
// Reading a service URL and each send run this check, so a config built in code
// fails before a request.
//
// Returns:
//   - error: [ErrMissingKey] or [ErrMissingToken] for an empty key or token. An
//     error wrapping [serviceurl.ErrInvalidHost] or [serviceurl.ErrInvalidPort]
//     for a host that a URL cannot hold, such as a port alone. [ErrMissingPath]
//     for a path without a segment. An error wrapping
//     [serviceurl.ErrInvalidPathSegment] for a path with a "." or ".." segment.
//     Otherwise nil.
func (c *Config) validate() error {
	if c.Key == "" {
		return ErrMissingKey
	}

	if c.Token == "" {
		return ErrMissingToken
	}

	// A config without a host uses the default host, but a port alone names
	// no host.
	host, _, err := serviceurl.SplitHost(&url.URL{Host: c.Host})
	if err != nil {
		return fmt.Errorf("host: %w", err)
	}

	if host == "" && c.Host != "" {
		return fmt.Errorf("host: %w", serviceurl.ErrInvalidHost)
	}

	if strings.Trim(c.Path, "/") == "" {
		return ErrMissingPath
	}

	if err := serviceurl.ValidatePathSegments(c.Path); err != nil {
		return fmt.Errorf("space path: %w", err)
	}

	return nil
}

// webhookHost returns the host a webhook request goes to. A config without a
// host uses [DefaultHost], as a URL without one does.
//
// Returns:
//   - string: the config's host, or [DefaultHost] when it is empty.
func (c *Config) webhookHost() string {
	if c.Host == "" {
		return DefaultHost
	}

	return c.Host
}

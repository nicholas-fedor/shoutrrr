package watchgoose

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/hcping"
	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/standard"
)

// Config holds the check a ping goes to and what the ping says.
type Config struct {
	// EnumlessConfig provides the empty enum set. No field is an enum.
	standard.EnumlessConfig

	// urlKeys records the keys that the URL set.
	urlKeys

	// Key is the check's UUID, or the project's ping key when Slug names the
	// check.
	Key string `desc:"Check UUID, or the project's ping key before a check slug" sensitive:"true" url:"host"`
	// Slug is the check's slug in the project of the ping key. It is empty for
	// a check named by its UUID.
	Slug string `desc:"Check slug, after a ping key" optional:"" url:"path"`
	// State is the signal a ping sends. It is success, start, fail, or log, in
	// any case, or an exit status from 0 to 255. An empty state is success.
	State string `desc:"Ping state: success (the default), start, fail, log, or an exit status from 0 to 255" key:"state" levelmapped:"true" optional:""`
	// RunID is a UUID that pairs a start ping with the ping that ends the run,
	// so Watchgoose measures run times when runs overlap.
	RunID string `desc:"Run ID, a UUID that pairs a start ping with the ping that ends the run" key:"rid" optional:""`
	// Title is sent as the first line of the ping's log.
	Title string `desc:"Title, sent as the first line of the ping's log" key:"title" optional:""`
	// Create makes Watchgoose create the check on its first ping. Only a check
	// named by ping key and slug can be created.
	Create bool `default:"No" desc:"Create the check on its first ping (ping key URLs only)" key:"create"`
}

// urlKeys records the keys that a config's URL set. It is an alias, which
// keeps the field that embeds it unexported.
type urlKeys = format.URLKeys

// Service identity.
const (
	// Scheme identifies this service in configuration URLs.
	Scheme = "watchgoose"
)

// Parts of a ping URL.
const (
	// pingBase is the address every ping URL starts with.
	pingBase = "https://watchgoose.com/ping/"
)

// GetURL returns a URL representation of the current configuration.
//
// Returns:
//   - *url.URL: the service URL, with the key as its host and the slug as its
//     path.
func (c *Config) GetURL() *url.URL {
	resolver := format.NewPropKeyResolver(c)

	path := ""
	if c.Slug != "" {
		path = "/" + c.Slug
	}

	return &url.URL{
		Scheme:   Scheme,
		Host:     c.Key,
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
//     such as [ErrKeyMissing].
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
//   - error: the error [hcping.Ping.URL] returns for the check, such as
//     [ErrKeyMissing].
func (c *Config) pingURL() (string, error) {
	ping := hcping.Ping{Key: c.Key, Slug: c.Slug, State: c.State, RunID: c.RunID, Create: c.Create}

	return ping.URL(pingBase)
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
	c.Key = serviceURL.Host
	c.Slug = strings.Trim(serviceURL.Path, "/")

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

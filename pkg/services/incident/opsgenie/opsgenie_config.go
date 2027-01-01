package opsgenie

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/lists"
	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Config holds the configuration for the OpsGenie service.
type Config struct {
	// urlKeys records the keys that the URL set, so the URL the config writes
	// keeps the priority key at its default and the level param leaves it alone.
	urlKeys

	// Details holds custom properties of the alert, set as key:value pairs.
	Details map[string]string `desc:"Map of key-value pairs to use as custom properties of the alert" key:"details" optional:"true"`
	// APIKey is the Opsgenie API key, written as the path of the service URL.
	APIKey string `desc:"The OpsGenie API key" sensitive:"true" url:"path"`
	// Host is the API host, api.eu.opsgenie.com for Opsgenie's EU instance or
	// api.atlassian.com for Jira Service Management's alert API. Any valid
	// hostname is accepted, because other servers offer the same API.
	Host string `default:"api.opsgenie.com" desc:"The OpsGenie API host. Use 'api.eu.opsgenie.com' for EU instances, or 'api.atlassian.com' for Jira Service Management" url:"host"`
	// Alias is the client-defined identifier of the alert, which Opsgenie uses
	// to deduplicate alerts.
	Alias string `desc:"Client-defined identifier of the alert" key:"alias" optional:"true"`
	// Description is added to the alert's description, after the message when
	// the message goes there.
	Description string `desc:"Description field of the alert" key:"description" optional:"true"`
	// Entity names the domain of the alert's source, such as a server or an
	// application.
	Entity string `desc:"Entity field of the alert that is generally used to specify which domain the Source field of the alert" key:"entity" optional:"true"`
	// Source is the source of the alert.
	Source string `desc:"Source field of the alert" key:"source" optional:"true"`
	// Priority is the alert priority, P1 to P5 in any case.
	//
	// It is sent in upper case. Empty leaves the API's default of P3. When
	// neither the URL nor the send sets it, the level param chooses it.
	Priority string `desc:"Priority level of the alert. Possible values are P1, P2, P3, P4 and P5" key:"priority" levelmapped:"true" optional:"true"`
	// Note is added to the alert when it is created.
	Note string `desc:"Additional note that will be added while creating the alert" key:"note" optional:"true"`
	// User is the display name of the request owner.
	User string `desc:"Display name of the request owner" key:"user" optional:"true"`
	// Title becomes the alert message, and the notification message then goes
	// to the description.
	Title string `default:"" desc:"notification title, optionally set by the sender" key:"title"`
	// Responders lists the teams, users, escalations, and schedules the alert
	// is routed to, as type:identifier entries.
	Responders []Entity `desc:"Teams, users, escalations and schedules that the alert will be routed to send notifications" key:"responders" optional:"true"`
	// VisibleTo lists the teams and users that can see the alert without being
	// notified, as type:identifier entries.
	VisibleTo []Entity `desc:"Teams and users that the alert will become visible to without sending any notification" key:"visibleTo" optional:"true"`
	// Actions lists the custom actions available on the alert.
	Actions []string `desc:"Custom actions that will be available for the alert" key:"actions" optional:"true"`
	// Tags lists the alert's tags.
	Tags []string `desc:"Tags of the alert" key:"tags" optional:"true"`
	// Port is the Opsgenie API port.
	Port uint16 `default:"443" desc:"The OpsGenie API port." url:"port"`
}

// urlKeys records the keys that a config's URL set. It is an alias, so the
// field that embeds it stays unexported.
type urlKeys = format.URLKeys

// Service identity and URL defaults.
const (
	// defaultPort is the default port for OpsGenie API connections.
	defaultPort = 443
	// Scheme is the identifying part of this service's configuration URL.
	Scheme = "opsgenie"
	// DefaultHost is the OpsGenie API host a URL without a host uses.
	DefaultHost = "api.opsgenie.com"
	// jsmHost is the Atlassian API host that serves Jira Service Management's
	// alert API.
	jsmHost = "api.atlassian.com"
	// jsmAlertPath is the path of Jira Service Management's Create alert
	// endpoint.
	jsmAlertPath = "/jsm/ops/integration/v2/alerts"
	// opsgenieAlertPath is the path of Opsgenie's Create alert endpoint.
	opsgenieAlertPath = "/v2/alerts"
)

// Errors for an invalid config.
var (
	// ErrAPIKeyMissing indicates a config without an API key.
	ErrAPIKeyMissing = errors.New("API key missing from config")
	// ErrInvalidPort indicates a port that is not a number from 1 to 65535.
	//
	// It is [serviceurl.ErrInvalidPort], so the port rule of every service
	// applies.
	ErrInvalidPort = serviceurl.ErrInvalidPort
	// ErrInvalidPriority indicates a priority other than P1 to P5, which the
	// Alert API rejects.
	ErrInvalidPriority = errors.New("priority must be P1, P2, P3, P4, or P5")
)

// Enums returns an empty map because the OpsGenie service doesn't use Enums.
//
// Returns:
//   - map[string]types.EnumFormatter: an empty map.
func (c *Config) Enums() map[string]types.EnumFormatter {
	return map[string]types.EnumFormatter{}
}

// GetURL returns a URL representation of the Config's current field values.
//
// Returns:
//   - *url.URL: the service URL.
func (c *Config) GetURL() *url.URL {
	resolver := format.NewPropKeyResolver(c)

	return c.getURL(&resolver)
}

// SetURL updates the Config from a URL representation of its field values.
//
// Parameters:
//   - serviceURL: the service URL.
//
// Returns:
//   - error: the error from reading the URL, such as [ErrAPIKeyMissing] or
//     [ErrInvalidPort].
func (c *Config) SetURL(serviceURL *url.URL) error {
	resolver := format.NewPropKeyResolver(c)

	return c.setURL(&resolver, serviceURL)
}

// alertURL returns the URL of the Create alert endpoint for the config's host
// and port.
//
// Host api.atlassian.com gets Jira Service Management's alert API at
// /jsm/ops/integration/v2/alerts. The match ignores letter case and a trailing
// dot. Every other host gets Opsgenie's /v2/alerts, which api.opsgenie.com and
// api.eu.opsgenie.com serve. The two APIs take the same request.
//
// Returns:
//   - string: the HTTPS URL of the endpoint.
func (c *Config) alertURL() string {
	path := opsgenieAlertPath
	if strings.EqualFold(strings.TrimSuffix(c.Host, "."), jsmHost) {
		path = jsmAlertPath
	}

	return (&url.URL{
		Scheme: "https",
		Host:   serviceurl.JoinHostPortNumber(c.Host, int(c.Port)),
		Path:   path,
	}).String()
}

// getURL constructs a URL from the Config's fields using the provided resolver.
//
// Parameters:
//   - resolver: the resolver that builds the query from the config props.
//
// Returns:
//   - *url.URL: the service URL, with the API key as its path.
func (c *Config) getURL(resolver types.ConfigQueryResolver) *url.URL {
	result := &url.URL{
		Host:     serviceurl.JoinHostPortNumber(c.Host, int(c.Port)),
		Path:     "/" + c.APIKey,
		Scheme:   Scheme,
		RawQuery: format.BuildQuery(resolver),
	}

	return result
}

// prepare normalizes the config and checks it.
//
// It drops the empty actions and tags as reading a list setting does. It
// writes the priority in upper case. It sets [DefaultHost] and port 443 for a
// config without a host or port. Reading a service URL and each send run it,
// so a config built in code reaches the API and sends the actions, tags, and
// priority its URL would. It also fails before a request as its URL would.
//
// Returns:
//   - error: the error from the config's checks, such as [ErrAPIKeyMissing].
func (c *Config) prepare() error {
	c.Actions = lists.NonEmpty(c.Actions)
	c.Tags = lists.NonEmpty(c.Tags)
	c.Priority = strings.ToUpper(c.Priority)

	if c.Host == "" {
		c.Host = DefaultHost
	}

	if c.Port == 0 {
		c.Port = defaultPort
	}

	return c.validate()
}

// setURL updates the Config from a URL using the provided resolver.
//
// A URL without a host uses [DefaultHost], and one without a port uses 443.
//
// Parameters:
//   - resolver: the resolver that sets the alert props from the query.
//   - serviceURL: the service URL.
//
// Returns:
//   - error: [serviceurl.ErrInvalidHost] for a host that is not a hostname or a
//     bracketed IPv6 address. An error wrapping [ErrInvalidPort] for a port
//     that is not a number from 1 to 65535. An error wrapping
//     [serviceurl.ErrInvalidQuery] for a malformed query, a query prop error,
//     or [ErrAPIKeyMissing] for a missing or empty API key. The error from the
//     config's checks, such as [ErrInvalidPriority].
func (c *Config) setURL(resolver *format.PropKeyResolver, serviceURL *url.URL) error {
	// A setting that the URL leaves out gets its default.
	if err := resolver.SetDefaultProps(c); err != nil {
		return fmt.Errorf("setting default props: %w", err)
	}

	host, port, err := serviceurl.SplitHostPortNumber(serviceURL)
	if err != nil {
		return fmt.Errorf("parsing host: %w", err)
	}

	c.Host = host
	c.APIKey = strings.TrimPrefix(serviceURL.Path, "/")
	c.Port = port

	query, err := serviceurl.ParseQuery(serviceURL)
	if err != nil {
		return err
	}

	if err := format.ApplyQuery(resolver, query); err != nil {
		return err
	}

	return c.prepare()
}

// validate checks that the config has the API key every alert request needs,
// a host without a port, and the values the Alert API accepts.
//
// Returns:
//   - error: [ErrAPIKeyMissing] for a config without an API key. An error
//     wrapping [serviceurl.ErrInvalidHost] for a host that holds a port or
//     brackets. An error wrapping [ErrInvalidPriority] for a priority other
//     than P1 to P5, or [ErrUnexpectedEntityType] for a visibleTo entry that is
//     not a team or a user. Otherwise nil.
func (c *Config) validate() error {
	if c.APIKey == "" {
		return ErrAPIKeyMissing
	}

	if err := serviceurl.ValidateHostName(c.Host); err != nil {
		return fmt.Errorf("host: %w", err)
	}

	switch c.Priority {
	case "", "P1", "P2", "P3", "P4", "P5":
	default:
		return fmt.Errorf("%w: %q", ErrInvalidPriority, c.Priority)
	}

	// The Alert API accepts only teams and users in visibleTo, while responders
	// may also be escalations and schedules.
	for _, entity := range c.VisibleTo {
		if entity.Type != "team" && entity.Type != "user" {
			return fmt.Errorf("%w: visibleTo cannot include %q", ErrUnexpectedEntityType, entity.Type)
		}
	}

	return nil
}

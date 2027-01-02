package pagerduty

import (
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Config holds the configuration for the PagerDuty service.
type Config struct {
	// urlKeys records the keys that the URL set, so the URL the config writes
	// keeps the severity key at its default and the level param leaves it alone.
	urlKeys

	// IntegrationKey is the integration's routing key, written as the path of
	// the service URL.
	IntegrationKey string `desc:"The PagerDuty API integration key" sensitive:"true" url:"path"`
	// Host is the Events API host, events.eu.pagerduty.com for PagerDuty's EU
	// service region. Any valid hostname is accepted, because other servers
	// offer the same API.
	Host string `default:"events.pagerduty.com" desc:"The PagerDuty API host. Use 'events.eu.pagerduty.com' for the EU service region" url:"host"`
	// Severity is the event severity: critical, error, warning, or info.
	// When neither the URL nor the send sets it, the level param chooses it.
	Severity string `default:"error" desc:"The perceived severity of the status the event (critical, error, warning, or info); required" key:"severity" levelmapped:"true"`
	// Source is the location of the affected system, preferably a hostname or
	// FQDN.
	Source string `default:"default" desc:"The unique location of the affected system, preferably a hostname or FQDN; required" key:"source"`
	// Action is the event type: trigger, acknowledge, or resolve.
	Action string `default:"trigger" desc:"The type of event (trigger, acknowledge, or resolve)" key:"action"`
	// DedupKey identifies the alert, so later events with the same key update,
	// acknowledge, or resolve it. Acknowledge and resolve events need it, and
	// it holds at most 255 characters.
	DedupKey string `desc:"Identifies the alert, at most 255 characters. Acknowledge and resolve events need it" key:"dedup_key" optional:""`
	// Title becomes the summary of a trigger event, and the message then goes
	// to the custom details.
	Title string `default:"" desc:"Notification title, sent as the event summary" key:"title"`
	// Details is a JSON object of custom details about the event.
	Details string `desc:"Additional details about the incident (JSON string that will be parsed into an object)" key:"details" optional:""`
	// Contexts lists links and images for the event, as a JSON array or as
	// comma-separated type:value entries.
	Contexts string `desc:"Additional context links or images" key:"contexts" optional:""`
	// Client is the name of the monitoring client that triggers the event.
	Client string `desc:"The name of the monitoring client that is triggering this event" key:"client" optional:""`
	// ClientURL is the URL of the monitoring client that triggers the event.
	ClientURL string `desc:"The URL of the monitoring client that is triggering this event" key:"client_url" optional:""`
	// Port is the Events API port.
	Port uint16 `default:"443" desc:"The PagerDuty API port." url:"port"`
}

// urlKeys records the keys that a config's URL set. It is an alias, so the
// field that embeds it stays unexported.
type urlKeys = format.URLKeys

// Service identity and URL defaults.
const (
	// Scheme is the identifying part of this service's configuration URL.
	Scheme = "pagerduty"
	// defaultHost is the Events API v2 host used when the URL has no host.
	defaultHost = "events.pagerduty.com"
	// defaultPort is the HTTPS port used when the URL has no port.
	defaultPort = 443
	// integrationKeyLength is the length of an integration key, in hexadecimal
	// characters.
	integrationKeyLength = 32
)

// Enums returns an empty map because the PagerDuty service doesn't use Enums.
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
//   - error: the error from reading the URL, such as a missing or invalid
//     integration key.
func (c *Config) SetURL(serviceURL *url.URL) error {
	resolver := format.NewPropKeyResolver(c)

	return c.setURL(&resolver, serviceURL)
}

// getURL constructs a URL from the Config's fields using the provided resolver.
//
// The port is left out when it is unset or the default, so a config read from
// a URL without a port writes that URL back.
//
// Parameters:
//   - resolver: Resolver used to encode the query props.
//
// Returns:
//   - *url.URL: The service URL.
func (c *Config) getURL(resolver types.ConfigQueryResolver) *url.URL {
	// The default port is left out, as a URL without a port reads back with it.
	port := int(c.Port)
	if port == defaultPort {
		port = 0
	}

	return &url.URL{
		Host:     serviceurl.JoinHostPortNumber(c.Host, port),
		Path:     "/" + c.IntegrationKey,
		Scheme:   Scheme,
		RawQuery: format.BuildQuery(resolver),
	}
}

// prepare sets the PagerDuty events host for a config without a host, and
// port 443 for one without a port, then runs the config's checks. Reading a
// service URL and each send run it, so a config built in code reaches the
// endpoint its URL would and fails as its URL would.
//
// Returns:
//   - error: the error from the config's checks, such as an invalid severity.
func (c *Config) prepare() error {
	if c.Host == "" {
		c.Host = defaultHost
	}

	if c.Port == 0 {
		c.Port = defaultPort
	}

	return c.validate()
}

// setURL updates the Config from a URL using the provided resolver.
//
// A URL without a host uses the PagerDuty events host, and a URL without a
// port uses port 443. The query props start from their defaults, so a prop the
// URL leaves out does not keep the value an earlier URL set.
//
// Parameters:
//   - resolver: Resolver used to apply the query props.
//   - serviceURL: The service URL to parse.
//
// Returns:
//   - error: a host that is not a hostname or a bracketed IPv6 address
//     ([serviceurl.ErrInvalidHost]), a port that is not a number from 1 to
//     65535 ([serviceurl.ErrInvalidPort]), a malformed query
//     ([serviceurl.ErrInvalidQuery]), or a query prop error. Otherwise the
//     error from the config's checks, such as a missing integration key.
func (c *Config) setURL(resolver *format.PropKeyResolver, serviceURL *url.URL) error {
	// A setting that the URL leaves out gets its default.
	if err := resolver.SetDefaultProps(c); err != nil {
		return fmt.Errorf("setting default props: %w", err)
	}

	c.IntegrationKey = strings.TrimPrefix(serviceURL.Path, "/")

	host, port, err := serviceurl.SplitHostPortNumber(serviceURL)
	if err != nil {
		return fmt.Errorf("parsing host: %w", err)
	}

	c.Host = host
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

// validate checks the host, the integration key, the severity, the event
// action, the dedup key, the details, and the contexts of every event.
//
// Reading a service URL and each send run it, so a config built in code or
// changed by a param fails before a request.
//
// Returns:
//   - error: an error wrapping [serviceurl.ErrInvalidHost] for a host that
//     holds a port or brackets. An error for a missing integration key or one
//     that is not 32 hexadecimal characters. An error for a severity or event
//     action that PagerDuty does not accept. An error for an acknowledge or
//     resolve event without a dedup key, or a dedup key over 255 characters. An
//     error for details that are not a JSON object or contexts that do not
//     parse. Otherwise nil.
func (c *Config) validate() error {
	if err := serviceurl.ValidateHostName(c.Host); err != nil {
		return fmt.Errorf("host: %w", err)
	}

	if c.IntegrationKey == "" {
		return errMissingIntegrationKey
	}

	if len(c.IntegrationKey) != integrationKeyLength {
		return errInvalidIntegrationKey
	}

	// Decoding checks each digit.
	var decoded [integrationKeyLength / 2]byte

	if _, err := hex.Decode(decoded[:], []byte(c.IntegrationKey)); err != nil {
		return errInvalidIntegrationKey
	}

	if err := validateSeverity(c.Severity); err != nil {
		return err
	}

	if err := validateEventAction(c.Action); err != nil {
		return err
	}

	if c.Action != actionTrigger && c.DedupKey == "" {
		return errMissingDedupKey
	}

	// A key of at most 255 bytes holds at most 255 characters.
	if len(c.DedupKey) > maxDedupKeyLength && utf8.RuneCountInString(c.DedupKey) > maxDedupKeyLength {
		return errDedupKeyTooLong
	}

	if _, err := parseDetails(c.Details); err != nil {
		return err
	}

	if _, err := parseContexts(c.Contexts); err != nil {
		return fmt.Errorf("parsing contexts: %w", err)
	}

	return nil
}

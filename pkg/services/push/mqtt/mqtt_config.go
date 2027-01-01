package mqtt

import (
	"cmp"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Config holds all configuration settings for the MQTT service.
// Each field can be set via URL parameters or struct tags, with defaults
// applied when values are not explicitly provided.
type Config struct {
	// Host is the MQTT broker hostname or IP address.
	// Default: "localhost"
	Host string `default:"localhost" desc:"MQTT broker hostname" url:"host"`

	// Topic is the MQTT topic path to publish messages to.
	// This is a required field and must be provided in the URL path.
	// Example: "notifications/alerts" for topic notifications/alerts
	Topic string `desc:"Target topic name" required:"" url:"path"`

	// Username for MQTT broker authentication. It is optional, and empty for
	// anonymous connections or password-only authentication, which needs a
	// broker with MQTT 5.
	Username string `desc:"Auth username" optional:"" url:"user"`

	// Password for MQTT broker authentication. It is optional, and empty for
	// anonymous connections or username-only authentication.
	Password string `desc:"Auth password" optional:"" sensitive:"true" url:"password"`

	// ClientID identifies the client to the broker, which keeps one session
	// per client ID. A broker disconnects a client when another one connects
	// with the same ID.
	//
	// When it is empty, each service uses its own ID. That ID is shoutrrr
	// followed by 12 random letters and digits. The service keeps it for every
	// connection it opens, and [Service.Initialize] chooses a new one. Set it
	// when the broker accepts only known client IDs, or to resume a session
	// with CleanSession off.
	ClientID string `desc:"MQTT client identifier (default: shoutrrr and 12 random characters, chosen per service)" key:"clientid" optional:""`

	// WebSocketPath connects over WebSocket and is the path of the broker's
	// WebSocket listener, which starts with a slash. Brokers commonly use
	// /mqtt. When it is empty, the connection uses plain TCP or TLS.
	WebSocketPath string `desc:"Connect over WebSocket at this path, such as /mqtt" key:"websocketpath" optional:""`

	// Port is the MQTT broker port number.
	//
	// Zero selects the default port for the connection, 8883 with TLS and
	// 1883 without it. Over WebSocket it is 443 with TLS and 80 without it.
	// A URL without a port reads as zero.
	Port int `desc:"MQTT broker port (default 8883 with TLS and 1883 without, 443 and 80 over WebSocket)" optional:"" url:"port"`

	// QoS (Quality of Service) determines the message delivery guarantee level.
	// See QoS constants for available levels and their semantics.
	// Default: 0 (QoSAtMostOnce)
	QoS QoS `default:"0" desc:"Quality of Service level (0, 1, or 2)" key:"qos"`

	// Retained controls whether the broker stores the last message on this topic.
	// When true, new subscribers immediately receive the last retained message.
	// Useful for status updates or configuration data that should be available
	// immediately when clients subscribe.
	// Default: false
	Retained bool `default:"no" desc:"Retain message on broker" key:"retained"`

	// CleanSession discards the broker's session for the client ID when the
	// service connects and again when it disconnects. A session holds
	// subscriptions and queued messages.
	//
	// When it is false and ClientID is set, the service goes on with the session
	// and leaves it behind. The service asks an MQTT 5 broker to keep it for
	// 60 seconds after a disconnect. The broker may choose another interval. An
	// MQTT 3.1.1 broker keeps it until a client with the same ID discards it.
	//
	// A connection for a send at QoS 2 still begins with a new session. The
	// broker could otherwise drop a message as a repeat of an earlier one.
	// Default: true
	CleanSession bool `default:"yes" desc:"Start with a clean session" key:"cleansession"`

	// DisableTLS turns off TLS encryption, so the connection uses plain TCP.
	//
	// It alone decides whether the connection uses TLS. Reading an mqtt:// URL
	// sets it and reading an mqtts:// URL clears it, unless the URL's
	// disabletls key says otherwise. GetURL writes the scheme that matches it.
	// Default: false (TLS enabled)
	DisableTLS bool `default:"no" desc:"Disable TLS encryption" key:"disabletls"`

	// SkipTLSVerify skips TLS certificate validation.
	// When true, the client accepts any certificate from the broker.
	// WARNING: This makes the connection vulnerable to man-in-the-middle attacks.
	// Only use for testing or with self-signed certificates in trusted environments.
	// Default: false (verification enabled)
	SkipTLSVerify bool `default:"no" deprecatedkeys:"disabletlsverification" desc:"Skip TLS certificate verification" key:"skiptlsverify"`

	// DisableTLSVerification is the old name of SkipTLSVerify. When
	// SkipTLSVerify is off, setting it skips verification too.
	//
	// Deprecated: Use [Config.SkipTLSVerify], which the skiptlsverify key sets.
	DisableTLSVerification bool `deprecated:"SkipTLSVerify"`
}

// QoS represents the Quality of Service (QoS) level for MQTT message delivery.
// Higher QoS levels provide stronger delivery guarantees but with increased overhead.
type QoS int

// qosVals holds the QoS enum value constants and formatter.
// This struct enables type-safe QoS value handling with flexible parsing.
type qosVals struct {
	// Enum provides parsing and formatting for QoS values.
	Enum types.EnumFormatter
	// AtMostOnce is the fire-and-forget QoS level (0).
	AtMostOnce QoS
	// AtLeastOnce is the acknowledged delivery QoS level (1).
	AtLeastOnce QoS
	// ExactlyOnce is the guaranteed delivery QoS level (2).
	ExactlyOnce QoS
}

// Scheme identifies the URL scheme for MQTT service URLs.
const Scheme = "mqtt"

// SchemeTLS identifies the URL scheme for MQTT over TLS service URLs.
const SchemeTLS = "mqtts"

// DefaultHost is the broker host a URL without a host uses.
const DefaultHost = "localhost"

// maxStringLength is the longest topic name or client ID in bytes. MQTT
// encodes both as UTF-8 strings with a two-byte length prefix.
const maxStringLength = 65535

// DefaultPort is the standard MQTT port (1883).
const DefaultPort = 1883

// DefaultTLSPort is the standard MQTT over TLS port (8883).
const DefaultTLSPort = 8883

// Default ports of a WebSocket connection, which are those of HTTP (RFC 6455, section 3).
const (
	// webSocketPort is the port without TLS.
	webSocketPort = 80
	// webSocketTLSPort is the port with TLS.
	webSocketTLSPort = 443
)

// QoS constants define the three MQTT Quality of Service levels.
const (
	// QoSAtMostOnce (fire-and-forget): The broker delivers the message at most once.
	// No acknowledgment is required. Messages may be lost if the client disconnects
	// or the broker fails. Best for high-throughput, non-critical data.
	QoSAtMostOnce QoS = 0

	// QoSAtLeastOnce: The broker delivers the message at least once.
	// Requires acknowledgment from the subscriber. Duplicates may occur if
	// acknowledgments are lost. Suitable for important data where occasional
	// duplicates are acceptable.
	QoSAtLeastOnce QoS = 1

	// QoSExactlyOnce: The broker delivers the message exactly once.
	// Uses a two-phase commit handshake to guarantee exactly-once delivery.
	// Highest overhead but strongest guarantee. Best for critical data where
	// duplicates must be avoided.
	QoSExactlyOnce QoS = 2
)

// QoSValues holds the QoS enum values and their associated formatter.
// This provides both the concrete enum values and the machinery for
// parsing and formatting QoS values from strings.
var QoSValues = &qosVals{
	AtMostOnce:  QoSAtMostOnce,
	AtLeastOnce: QoSAtLeastOnce,
	ExactlyOnce: QoSExactlyOnce,
	// Create an enum formatter that accepts multiple string representations:
	// - Standard names: "AtMostOnce", "AtLeastOnce", "ExactlyOnce"
	// - Numeric strings: "0", "1", "2"
	// - Snake case: "at_most_once", "at_least_once", "exactly_once"
	Enum: format.CreateEnumFormatter(
		[]string{
			"AtMostOnce",
			"AtLeastOnce",
			"ExactlyOnce",
		}, map[string]int{
			"0":             int(QoSAtMostOnce),
			"1":             int(QoSAtLeastOnce),
			"2":             int(QoSExactlyOnce),
			"at_most_once":  int(QoSAtMostOnce),
			"at_least_once": int(QoSAtLeastOnce),
			"exactly_once":  int(QoSExactlyOnce),
		},
	),
}

// Enums returns a map of enum type names to their formatters.
// This enables proper parsing and formatting of enum values like QoS.
//
// Returns:
//   - map[string]types.EnumFormatter: the QoS formatter by field name, which
//     converts between string representations and enum values.
func (c *Config) Enums() map[string]types.EnumFormatter {
	return map[string]types.EnumFormatter{
		"QoS": QoSValues.Enum,
	}
}

// GetURL constructs a configuration URL from the current config settings.
// The URL contains all configuration values and can be used to recreate
// an identical service configuration. A value set through a deprecated field
// is written under its replacement's key.
//
// Returns:
//   - *url.URL: the URL in the format mqtt://[user][:pass]@host[:port]/topic?options.
//     It has no port when [Config.Port] is 0.
func (c *Config) GetURL() *url.URL {
	// The scheme carries DisableTLS, so the query leaves the key out.
	query := *c
	query.DisableTLS = false
	resolver := format.NewPropKeyResolver(&query)

	return c.getURL(&resolver)
}

// QueryFields returns a list of all configurable query parameter names.
// This is used for documentation generation and validation of URL parameters.
//
// Returns:
//   - []string: the query parameter field names.
func (c *Config) QueryFields() []string {
	return format.GetConfigQueryResolver(c).QueryFields()
}

// SetURL parses a configuration URL and populates the config fields.
// This is the public entry point for URL-based configuration.
//
// Parameters:
//   - serviceURL: The configuration URL to parse
//
// Returns:
//   - error: a host error such as [serviceurl.ErrInvalidHost], a port error, a
//     malformed query ([serviceurl.ErrInvalidQuery]) or query parameter error,
//     [ErrTopicRequired], [ErrInvalidTopic], [ErrInvalidWebSocketPath], or
//     [ErrInvalidQoS].
func (c *Config) SetURL(serviceURL *url.URL) error {
	// Create a new property key resolver for parsing query parameters
	resolver := format.NewPropKeyResolver(c)

	return c.setURL(&resolver, serviceURL)
}

// ValidateCredentials reports whether the configuration has a password without
// a username. It is kept for compatibility, and the service never calls it.
//
// Deprecated: MQTT 5 allows a password without a username, which the service
// sends and [Config.GetURL] keeps. The connection fails when the broker speaks
// only MQTT 3.1.1, which has no such login.
//
// Returns:
//   - error: [ErrPasswordWithoutUsername] for a password without a username,
//     kept for compatibility even though the service accepts one, otherwise nil.
func (c *Config) ValidateCredentials() error {
	if c.Password != "" && c.Username == "" {
		return ErrPasswordWithoutUsername
	}

	return nil
}

// adoptsSession reports whether a connection for the config goes on with a session that
// the broker still has from an earlier client.
//
// A new client numbers its messages from 1 again. At QoS 2, the broker would take one for
// an unfinished message with the same number. It would then drop the new message and
// confirm it all the same.
//
// Returns:
//   - bool: true below QoS 2 when the config keeps the session.
func (c *Config) adoptsSession() bool {
	return !c.CleanSession && c.QoS != QoSExactlyOnce
}

// brokerPort returns the port to connect to.
//
// Returns:
//   - int: the config's own port, or the default port for its connection when it names
//     none.
func (c *Config) brokerPort() int {
	return cmp.Or(c.Port, c.defaultPort())
}

// brokerScheme returns the scheme of the broker URL, which says whether the
// connection uses TLS.
//
// Returns:
//   - string: [Scheme] when [Config.DisableTLS] is set, otherwise [SchemeTLS].
func (c *Config) brokerScheme() string {
	if c.DisableTLS {
		return Scheme
	}

	return SchemeTLS
}

// credential returns what the login keeps secret.
//
// Returns:
//   - string: the password. Without one it is the username, which some brokers take an
//     access token in. It is empty when the config has no login.
func (c *Config) credential() string {
	return cmp.Or(c.Password, c.Username)
}

// defaultPort returns the port of a config that names none.
//
// Returns:
//   - int: [DefaultTLSPort], or [DefaultPort] when [Config.DisableTLS] is set. With a
//     [Config.WebSocketPath] it is 443, or 80 when [Config.DisableTLS] is set.
func (c *Config) defaultPort() int {
	switch {
	case c.WebSocketPath != "" && c.DisableTLS:
		return webSocketPort
	case c.WebSocketPath != "":
		return webSocketTLSPort
	case c.DisableTLS:
		return DefaultPort
	default:
		return DefaultTLSPort
	}
}

// getURL is the internal implementation of GetURL that accepts a resolver interface.
// This allows for easier testing and decoupling from the concrete resolver type.
//
// Parameters:
//   - resolver: The query resolver to use for building the URL query string
//
// Returns:
//   - *url.URL: the URL representing the current configuration.
func (c *Config) getURL(resolver types.ConfigQueryResolver) *url.URL {
	// A zero port selects the default port for the scheme. The URL leaves it
	// out, and a URL without a port reads back as port 0.
	result := &url.URL{
		Scheme:     c.brokerScheme(),
		Host:       serviceurl.JoinHostPortNumber(c.Host, c.Port),
		ForceQuery: true, // Always include the query string separator (?)
		// SetURL strips the path's first slash, so a topic's own leading slash,
		// which makes it a distinct MQTT topic, follows the path's slash.
		Path:     "/" + c.Topic,
		RawQuery: format.BuildQuery(resolver),
	}

	// Add user credentials if authentication is configured. A password may
	// stand alone, since MQTT 5 allows a password without a username.
	result.User = serviceurl.Userinfo(c.Username, c.Password)

	return result
}

// needsSession reports whether a connection for the config needs a session, which lets the
// client finish a message at QoS 1 or 2 after it has lost the connection.
//
// A session has no use at QoS 0. A 3.1.1 broker would keep it for good after a crash of
// the program.
//
// Returns:
//   - bool: true at QoS 1 or 2, and when the config keeps the session.
func (c *Config) needsSession() bool {
	return !c.CleanSession || c.QoS != QoSAtMostOnce
}

// prepare applies the default host and checks the config.
//
// A config without a host gets [DefaultHost], as a URL without one does. The
// checks then cover the host, the topic, the client ID, the WebSocket path,
// the QoS, and the port. A port of 0 stays, because the params of a send can
// still change which default port it stands for.
//
// Reading a service URL and each send run it, so a config built in code
// reaches the broker its URL would, and fails before the connection is opened
// or a message is published.
//
// Returns:
//   - error: an error wrapping [serviceurl.ErrInvalidHost] for a host that
//     holds a port or brackets. [ErrTopicRequired] for an empty topic, and
//     [ErrInvalidTopic] for a topic an MQTT topic name cannot be.
//     [ErrInvalidClientID] for a client ID an MQTT string cannot hold.
//     [ErrInvalidWebSocketPath] for a WebSocket path without a leading slash,
//     or with a query or a fragment.
//     [ErrInvalidQoS], also wrapping [format.ErrInvalidEnumValue], for a QoS
//     that is not one of its values. An error wrapping
//     [serviceurl.ErrInvalidPort] for a port outside 0 to 65535. Otherwise nil.
func (c *Config) prepare() error {
	if c.Host == "" {
		c.Host = DefaultHost
	}

	if err := serviceurl.ValidateHostName(c.Host); err != nil {
		return fmt.Errorf("host: %w", err)
	}

	if c.Topic == "" {
		return ErrTopicRequired
	}

	// MQTT forbids wildcards in the topic name of a PUBLISH packet, so a
	// broker would reject every message to such a topic.
	if strings.ContainsAny(c.Topic, "+#") {
		return fmt.Errorf("%w: %q must not contain + or #", ErrInvalidTopic, c.Topic)
	}

	if err := checkString(c.Topic, ErrInvalidTopic); err != nil {
		return err
	}

	// A broker closes the connection of a CONNECT whose client ID breaks the
	// string rules, so every attempt to connect would fail.
	if err := checkString(c.ClientID, ErrInvalidClientID); err != nil {
		return err
	}

	if c.WebSocketPath != "" && (c.WebSocketPath[0] != '/' || strings.ContainsAny(c.WebSocketPath, "?#")) {
		return fmt.Errorf("%w: %q", ErrInvalidWebSocketPath, c.WebSocketPath)
	}

	if err := format.CheckEnumValue(QoSValues.Enum, int(c.QoS)); err != nil {
		return fmt.Errorf("QoS: %w: %w", ErrInvalidQoS, err)
	}

	if c.Port != 0 {
		return serviceurl.ValidatePort(c.Port)
	}

	return nil
}

// setURL is the internal implementation of SetURL that accepts a resolver interface.
// It extracts all configuration values from the URL including:
//   - User credentials from the URL user info (username:password@host)
//   - Host and port from the URL host component, with an IPv6 host in brackets
//     and [DefaultHost] when the URL has no host
//   - Topic from the URL path (with leading slash removed)
//   - Additional options from URL query parameters
//
// Parameters:
//   - resolver: The query resolver to use for parsing query parameters
//   - serviceURL: The configuration URL to parse
//
// Returns:
//   - error: an error wrapping a host error such as [serviceurl.ErrInvalidHost]
//     for a host the URL cannot hold. A port that is not 1 to 65535 returns an
//     error wrapping [serviceurl.ErrInvalidPort]. A URL with a fragment returns
//     [ErrInvalidTopic]. A malformed query returns
//     [serviceurl.ErrInvalidQuery], and an invalid query parameter returns its
//     error. A config that fails its checks returns their error, such as
//     [ErrTopicRequired].
func (c *Config) setURL(resolver *format.PropKeyResolver, serviceURL *url.URL) error {
	// A setting that the URL leaves out gets its default.
	if err := resolver.SetDefaultProps(c); err != nil {
		return fmt.Errorf("setting default props: %w", err)
	}

	// The scheme selects TLS, and a disabletls key in the query, applied below,
	// overrides it.
	c.DisableTLS = !strings.EqualFold(serviceURL.Scheme, SchemeTLS)

	// Extract authentication credentials from URL user info if present
	if serviceURL.User != nil {
		// Get the password (may be empty if only username is provided)
		password, _ := serviceURL.User.Password()
		c.Password = password
		c.Username = serviceURL.User.Username()
	} else {
		// Clear credentials if not present in URL
		c.Password = ""
		c.Username = ""
	}

	// Extract the hostname and port from the URL. An IPv6 host must be in brackets.
	// A URL without a port reads as port 0, which selects the default port.
	host, parsedPort, err := serviceurl.SplitHostPortNumber(serviceURL)
	if err != nil {
		return fmt.Errorf("parsing host: %w", err)
	}

	c.Host = host

	c.Port = int(parsedPort)

	// Extract topic from URL path, removing the leading slash
	// Example: "/notifications/alerts" becomes "notifications/alerts"
	c.Topic = strings.TrimPrefix(serviceURL.Path, "/")

	// An unescaped # starts the URL fragment, which would cut the intended topic
	// short. A # in a topic is a wildcard, which a topic name must not contain.
	if serviceURL.Fragment != "" {
		return fmt.Errorf("%w: %q must not contain #", ErrInvalidTopic, c.Topic+"#"+serviceURL.Fragment)
	}

	// Process all query parameters through the resolver
	// This handles optional parameters like qos, retained, clientid, etc.
	query, err := serviceurl.ParseQuery(serviceURL)
	if err != nil {
		return err
	}

	if err := format.ApplyQuery(resolver, query); err != nil {
		return err
	}

	return c.prepare()
}

// IsValid reports whether the QoS value is one of the MQTT QoS levels.
//
// MQTT supports QoS levels 0 (at most once), 1 (at least once), and 2 (exactly
// once), the values [QoSValues] names. Any other value is invalid, and reading
// a service URL rejects it.
//
// Returns:
//   - bool: true if q is between QoSAtMostOnce (0) and QoSExactlyOnce (2)
//     inclusive.
func (q QoS) IsValid() bool {
	return format.CheckEnumValue(QoSValues.Enum, int(q)) == nil
}

// String returns the human-readable name of the QoS level.
// This implements the fmt.Stringer interface for pretty printing.
//
// Returns:
//   - string: one of "AtMostOnce", "AtLeastOnce", or "ExactlyOnce", or
//     "Invalid" for any other value.
func (q QoS) String() string {
	return QoSValues.Enum.Print(int(q))
}

// checkString checks that value fits an MQTT UTF-8 string. Such a string
// holds valid UTF-8 without a null character ([MQTT-1.5.4-1], [MQTT-1.5.4-2]).
// Its two-byte length prefix limits it to 65535 bytes.
//
// Parameters:
//   - value: the topic name or client ID.
//   - invalid: the error the returned error wraps.
//
// Returns:
//   - error: an error wrapping invalid for a value that breaks one of these
//     rules. Otherwise nil.
func checkString(value string, invalid error) error {
	if strings.IndexByte(value, 0) >= 0 {
		return fmt.Errorf("%w: %q must not contain a null character", invalid, value)
	}

	if !utf8.ValidString(value) {
		return fmt.Errorf("%w: %q is not valid UTF-8", invalid, value)
	}

	if len(value) > maxStringLength {
		return fmt.Errorf("%w: %d bytes is longer than %d", invalid, len(value), maxStringLength)
	}

	return nil
}

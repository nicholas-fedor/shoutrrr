package mqtt

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/url"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	mqttclient "github.com/nicholas-fedor/mqtt-client"

	"github.com/nicholas-fedor/shoutrrr/internal/httpclient"
	"github.com/nicholas-fedor/shoutrrr/internal/logging"
	"github.com/nicholas-fedor/shoutrrr/internal/transport"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/standard"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Service implements the notification service interface for MQTT brokers.
// It manages the connection lifecycle and message publishing to MQTT topics.
//
// A connection lives until [Service.Close], or until no send has used it for 60
// seconds. The next send reconnects.
type Service struct {
	// Standard provides base service functionality including logging.
	standard.Standard

	// Config holds the MQTT connection and publishing settings.
	Config *Config
	// dialContext opens the TCP connections. Nil uses the default dialer.
	dialContext types.DialContextFunc
	// connection carries the sends. It is nil before the first one and after a close.
	connection *connection
	// closing is closed when the last connection that a close has taken is closed. It is
	// nil when there is no close to wait for.
	closing <-chan struct{}
	// pkr resolves property keys for configuration updates from URL parameters.
	pkr format.PropKeyResolver
	// clientID is the client ID of the connections whose config names none.
	// It is chosen when the first such connection opens, and Initialize
	// clears it.
	clientID string
	// warnings logs each warning about the service's settings once.
	warnings logging.Once
	// clientMutex guards connection, closing and clientID.
	clientMutex sync.Mutex
}

// keepAliveInterval is the longest time the client is silent, after which the broker
// takes it for dead.
const keepAliveInterval = 20 * time.Second

// sessionExpiry is how long the broker is asked to keep a session without a connection.
const sessionExpiry = 60 * time.Second

// maxPacketSize is the largest packet the client accepts, in bytes. A service that only
// publishes gets answers of a few bytes, or of a few texts of up to 64 KiB on MQTT 5. The
// protocol allows 256 MiB.
const maxPacketSize = 1 << 20

// disconnectTimeout is the longest wait for a graceful disconnection.
const disconnectTimeout = 5 * time.Second

// clientIDPrefix starts every client ID the service chooses.
const clientIDPrefix = "shoutrrr"

// clientIDRandomLength is how many random base32 characters follow the
// shoutrrr prefix in a client ID the service chooses. The 20 characters stay
// within the 23 letters and digits every broker must accept ([MQTT-3.1.3-5]).
const clientIDRandomLength = 12

// idleTimeout is how long a connection stays open without sends. Closing it bounds the
// goroutines and sockets left behind by one-shot senders that never call Close.
const idleTimeout = 60 * time.Second

// Compile-time checks that Service implements the interfaces the router relies on.
var (
	_ types.Service           = (*Service)(nil)
	_ types.ContextSender     = (*Service)(nil)
	_ types.DialContextSetter = (*Service)(nil)
	_ types.ServiceTimeout    = (*Service)(nil)
	_ io.Closer               = (*Service)(nil)
)

// Close disconnects from the broker. It first waits for sends already using the
// connection to finish, then waits at most 5 seconds for the disconnect. Sends that
// start meanwhile wait for that and open a new connection. Calling it again is safe.
//
// Returns:
//   - error: the disconnect failure, or nil when there was no connection.
func (s *Service) Close() error {
	conn := s.takeConnection()
	if conn == nil {
		return nil
	}

	if err := conn.close(); err != nil {
		return fmt.Errorf("disconnecting from MQTT broker: %w", err)
	}

	return nil
}

// GetID returns the service identifier used for registration and URL scheme matching.
// This identifier is used to route URLs to the correct service implementation.
//
// Returns:
//   - string: the MQTT scheme constant [Scheme], "mqtt".
func (s *Service) GetID() string {
	return Scheme
}

// Initialize configures the MQTT service with settings from a URL and sets up logging.
// The URL format is: mqtt://[username:password@]host[:port]/topic[?options]
//
// It opens no connection. The first send does that with the settings of that send.
//
// It warns once about each deprecated key the URL uses.
//
// Parameters:
//   - serviceURL: The configuration URL containing broker address, credentials, and topic
//   - logger: The logger instance for recording service events and errors
//
// Returns:
//   - error: the error from applying the default props or reading the URL,
//     such as [ErrTopicRequired], [ErrInvalidTopic], or [ErrInvalidQoS].
func (s *Service) Initialize(serviceURL *url.URL, logger types.StdLogger) error {
	// Set up logging for the service
	s.SetLogger(logger)
	s.warnings.Reset()

	// An open connection and its client ID belong to the previous configuration.
	if conn := s.takeConnection(); conn != nil {
		conn.closeAndLog("disconnecting the connection failed")
	}

	s.clientMutex.Lock()
	s.clientID = ""
	s.clientMutex.Unlock()

	// Initialize the configuration struct with default values
	s.Config = &Config{}

	// Create a property key resolver for mapping URL parameters to config fields
	s.pkr = format.NewPropKeyResolver(s.Config)

	// Apply default values from struct tags to the configuration
	if err := s.pkr.SetDefaultProps(s.Config); err != nil {
		return fmt.Errorf("setting default config properties: %w", err)
	}

	// Parse the configuration URL and populate the config struct
	if err := s.Config.setURL(&s.pkr, serviceURL); err != nil {
		return fmt.Errorf("parsing configuration URL: %w", err)
	}

	s.warnings.DeprecatedKeys(context.Background(), s, s.pkr.DeprecatedKeys())

	return nil
}

// Send delivers a message to the configured MQTT topic.
//
// It delegates to [Service.SendContext] with [context.Background].
//
// Parameters:
//   - message: The notification message to publish to the topic
//   - params: Optional runtime parameters to override config settings
//
// Returns:
//   - error: [types.ErrServiceNotInitialized] before Initialize, or the
//     params, connection, or publish error.
func (s *Service) Send(message string, params *types.Params) error {
	return s.SendContext(context.Background(), message, params)
}

// SendContext delivers a message to the configured MQTT topic.
// It handles connection establishment if needed and publishes the message
// with the configured QoS level and retention settings.
//
// Params apply to this send only. A send that opens the connection uses its own client
// ID, session and TLS settings for it. A send that reuses the connection applies only
// its QoS and retain flag. A send at QoS 1 or 2 replaces a connection that a send at QoS 0
// has opened with a clean session. A send at QoS 2 replaces one that goes on with
// the session of an earlier client. When the broker cannot be reached or refuses the
// login, the next send opens the connection instead.
//
// ctx bounds the wait for the connection and the publish. A context without a
// deadline is bounded by the budget that [Service.ServiceTimeout] reports. The
// connection itself outlives the send, so it is not bound by ctx.
//
// Parameters:
//   - ctx: cancellation and deadline for the send.
//   - message: The notification message to publish to the topic
//   - params: Optional runtime parameters to override config settings
//
// Returns:
//   - error: [types.ErrServiceNotInitialized] before Initialize. A param that
//     does not apply returns its error. A config that fails its checks
//     returns their error, such as [ErrTopicRequired]. A message larger than
//     the broker accepts returns an error wrapping [ErrMessageTooLarge], and
//     one that the broker refuses returns a [PublishError]. A failed
//     connection returns its error, which has the reason the broker gives. An
//     error after the end of ctx matches the cause of that end.
func (s *Service) SendContext(ctx context.Context, message string, params *types.Params) error {
	if s.Config == nil {
		return types.ErrServiceNotInitialized
	}

	ctx, cancel := httpclient.BoundContext(ctx, s.ServiceTimeout(params))
	defer cancel()

	config := *s.Config

	if err := logging.ApplyDeprecatedFields(ctx, &s.warnings, s, &config); err != nil {
		return err
	}

	s.warnings.DeprecatedKeys(ctx, s, s.pkr.DeprecatedParams(s.Config, params))

	// Apply any runtime parameter overrides to this send's configuration
	if err := format.ApplyParams(&s.pkr, &config, params); err != nil {
		return fmt.Errorf("updating config from params: %w", err)
	}

	// The checks run before the connection is opened or reused, so an invalid
	// config neither dials nor publishes.
	if err := config.prepare(); err != nil {
		return err
	}

	conn, err := s.acquireConnection(ctx, &config)
	if err != nil {
		return fmt.Errorf("initializing MQTT client: %w", err)
	}
	defer s.releaseConnection(conn) //nolint:contextcheck // An idle connection closes after the send, with its own timeout.

	code, err := conn.publish(ctx, &config, message)
	if err != nil {
		return err
	}

	// The broker has the message and adds a remark, such as that nobody subscribes to
	// the topic.
	if code != 0 {
		s.LogAttrs(ctx, slog.LevelWarn, "publish completed with a reason code",
			slog.Uint64(logging.KeyCode, uint64(code)))
	}

	s.LogAttrs(ctx, slog.LevelDebug, "message published", slog.String(logging.KeyTopic, config.Topic))

	return nil
}

// SetDialContext sets a custom dial function for MQTT TCP connections, including those
// that carry WebSocket.
//
// TLS wrapping for mqtts still happens after the TCP dial.
// A nil dial restores the default dialer, including its use of the proxy variables.
// This method should only be called before any Send operations to avoid
// race conditions with lazy initialization.
//
// Parameters:
//   - dial: The dial function. Must be safe for concurrent use when non-nil.
func (s *Service) SetDialContext(dial types.DialContextFunc) {
	s.dialContext = dial
}

// acquireConnection returns the connection for a send. It makes one with config when
// there is none that the send can use. The connection does not count as idle until
// [Service.releaseConnection] is called.
//
// A new connection waits until a close is done with the previous one. The broker would
// otherwise end one of them, because both use the same client ID.
//
// Parameters:
//   - ctx: the context of the send, which bounds the wait. It is also passed to the
//     warnings of a connection that the send makes. The connection outlives it.
//   - config: the send's configuration, used when a connection is made.
//
// Returns:
//   - *connection: the connection to publish through.
//   - error: the cause of the context's end when it has ended and there is no
//     connection, or an error for a configuration that the client refuses.
func (s *Service) acquireConnection(ctx context.Context, config *Config) (*connection, error) {
	s.clientMutex.Lock()
	defer s.clientMutex.Unlock()

	for {
		if conn := s.connection; conn != nil && !conn.serves(config) {
			s.takeConnectionLocked()

			// The send stops waiting for the close when its own time runs out.
			// #nosec G118 -- The close outlives the send.
			go conn.closeAndLog("disconnecting the replaced connection failed") //nolint:contextcheck // The disconnect has its own 5 second timeout.
		}

		// Another send can open a connection during the wait, and another close can take it.
		if s.connection != nil || s.closing == nil {
			break
		}

		if err := s.awaitCloseLocked(ctx); err != nil {
			return nil, err
		}
	}

	if s.connection == nil {
		// A send whose context has ended opens nothing. A caller that closes
		// the service once it stops waiting would otherwise miss the
		// connection, which would stay open until the idle timeout.
		if ctx.Err() != nil {
			return nil, fmt.Errorf("opening a connection: %w", context.Cause(ctx))
		}

		conn, err := s.newConnectionLocked(ctx, config)
		if err != nil {
			return nil, err
		}

		s.connection = conn
	}

	conn := s.connection
	conn.activeSends++
	conn.sends.Add(1)

	return conn, nil
}

// awaitCloseLocked waits until the close in progress is done. The caller holds clientMutex,
// which is free during the wait, and has checked that there is a close.
//
// Parameters:
//   - ctx: bounds the wait.
//
// Returns:
//   - error: the cause of the context's end when it ends first.
func (s *Service) awaitCloseLocked(ctx context.Context) error {
	var err error

	closing := s.closing

	s.clientMutex.Unlock()

	select {
	case <-closing:
	case <-ctx.Done():
		err = fmt.Errorf("waiting for the previous connection to close: %w", context.Cause(ctx))
	}

	s.clientMutex.Lock()

	// Another close can have begun during the wait.
	if err == nil && s.closing == closing {
		s.closing = nil
	}

	return err
}

// clientConfigLocked returns the settings of the client for a connection. The caller
// holds clientMutex.
//
// Parameters:
//   - ctx: the context of the send that opens the connection, passed to the warning
//     about skipped certificate verification.
//   - config: the configuration of that send, with its defaults applied and its checks
//     passed.
//
// Returns:
//   - mqttclient.Config: the settings.
//
//nolint:contextcheck // The hooks outlive the send and start from the background context.
func (s *Service) clientConfigLocked(ctx context.Context, config *Config) mqttclient.Config {
	server := net.JoinHostPort(config.Host, strconv.Itoa(config.brokerPort()))
	credential := config.credential()

	// The hooks run on goroutines of the client for as long as the connection lives.
	// SetLogger can replace the service's logger meanwhile.
	background, logger := context.Background(), s.Slog()

	//nolint:exhaustruct_v5 // The library's defaults suit the other fields.
	settings := mqttclient.Config{
		Address:           server,
		ClientID:          s.connectionClientIDLocked(config),
		Username:          config.Username,
		KeepAlive:         keepAliveInterval,
		AdoptSession:      config.adoptsSession(),
		MaximumPacketSize: maxPacketSize,
		Retry:             retryDelay,
		OnConnect: func(connected mqttclient.Connection) {
			logger.LogAttrs(background, slog.LevelDebug, "connected", slog.String(logging.KeyServer, server),
				slog.String(logging.KeyClientID, connected.ClientID),
				slog.String(logging.KeyVersion, connected.Version.String()))
		},
		OnDisconnect: func(reason error) {
			// The reason is nil when the service has closed the connection.
			if reason != nil {
				logger.LogAttrs(background, slog.LevelWarn, "connection ended",
					slog.Any(logging.KeyError, brokerError(reason, credential)))
			}
		},
		// It gets what no send returns, such as each failed attempt to connect that
		// another one follows.
		OnError: func(err error) {
			logger.LogAttrs(background, slog.LevelWarn, "MQTT client error",
				slog.Any(logging.KeyError, brokerError(err, credential)))
		},
	}

	// A broker can refuse an empty password where it accepts a login without one.
	if config.Password != "" {
		settings.Password = mqttclient.Secret(config.Password)
	}

	var tlsConfig *tls.Config
	if !config.DisableTLS {
		tlsConfig = s.createTLSConfig(ctx, config)
	}

	switch {
	case config.WebSocketPath != "":
		// The WebSocket connection has TLS below it, so the client must not add its own.
		settings.Dial = webSocketDial(config, tlsConfig, s.dialContext)
	case s.dialContext != nil:
		settings.Dial, settings.TLS = s.dialContext, tlsConfig
	default:
		settings.Dial, settings.TLS = defaultDial(), tlsConfig
	}

	if config.needsSession() {
		settings.SessionExpiry = sessionExpiry
	}

	return settings
}

// closeIdleConnection closes conn unless a send has used it in the last 60 seconds.
//
// Parameters:
//   - conn: the connection whose idle timer has fired.
func (s *Service) closeIdleConnection(conn *connection) {
	s.clientMutex.Lock()

	// The timer runs on while a send uses the connection. A send can also start or end
	// right after it has fired.
	idle := s.connection == conn && conn.activeSends == 0 && time.Since(conn.lastUsed) >= idleTimeout
	if idle {
		s.takeConnectionLocked()
	}

	s.clientMutex.Unlock()

	if idle {
		conn.closeAndLog("disconnecting the idle connection failed")
	}
}

// connectionClientIDLocked returns the client ID a new connection sends.
//
// It is the config's own when it names one. Otherwise it is the service's ID,
// shoutrrr followed by 12 random base32 characters, chosen on first use and
// kept for later connections. The caller holds clientMutex.
//
// Parameters:
//   - config: the configuration of the send that opens the connection.
//
// Returns:
//   - string: the client ID.
func (s *Service) connectionClientIDLocked(config *Config) string {
	if config.ClientID != "" {
		return config.ClientID
	}

	if s.clientID == "" {
		s.clientID = clientIDPrefix + rand.Text()[:clientIDRandomLength]
	}

	return s.clientID
}

// createTLSConfig builds the TLS settings of a connection from the shared
// helpers, which require TLS 1.2 or later. It skips certificate verification
// when SkipTLSVerify is set, such as for a self-signed certificate, and warns
// about it once. The client fills in the server name from the broker's address.
//
// Parameters:
//   - ctx: the context of the send that opens the connection, passed to the
//     warning.
//   - config: the configuration of the connection being opened.
//
// Returns:
//   - *tls.Config: new settings for the connection.
func (s *Service) createTLSConfig(ctx context.Context, config *Config) *tls.Config {
	if config.SkipTLSVerify {
		s.warnings.Insecure(ctx, s)

		return transport.InsecureTLSConfig("")
	}

	return transport.TLSConfig("")
}

// detachConnectionLocked lets go of the connection and stops its idle timer. The caller
// holds clientMutex and has checked that there is a connection.
func (s *Service) detachConnectionLocked() {
	if s.connection.idleTimer != nil {
		s.connection.idleTimer.Stop()
	}

	s.connection = nil
}

// newConnectionLocked makes a connection for config, which its first send opens. The
// caller holds clientMutex.
//
// It warns once about a connection without TLS, and once about a port that belongs to
// the other kind of connection.
//
// Parameters:
//   - ctx: the context of the send, passed to the warnings.
//   - config: the configuration of the send, with its defaults applied and its checks
//     passed.
//
// Returns:
//   - *connection: the connection.
//   - error: an error for a configuration that the client refuses.
func (s *Service) newConnectionLocked(ctx context.Context, config *Config) (*connection, error) {
	other := *config
	other.DisableTLS = !config.DisableTLS

	// The port is kept. The warning is logged once, since a connection that is made after
	// an idle one has closed has the same settings.
	port := config.brokerPort()
	if port == other.defaultPort() {
		warning := "TLS on the port for connections without TLS"
		if config.DisableTLS {
			warning = "no TLS on the port for TLS"
		}

		s.warnings.Do("port", func() {
			s.LogAttrs(ctx, slog.LevelWarn, warning, slog.Int(logging.KeyPort, port))
		})
	}

	if config.DisableTLS {
		s.warnings.Plaintext(ctx, s)
	}

	client, err := mqttclient.New(s.clientConfigLocked(ctx, config))
	if err != nil {
		return nil, fmt.Errorf("creating the MQTT client: %w", err)
	}

	conn := &connection{
		client:      client,
		idleTimer:   nil,
		logger:      s.Slog(),
		lastUsed:    time.Time{},
		credential:  config.credential(),
		opened:      atomic.Bool{},
		adopted:     atomic.Bool{},
		sends:       sync.WaitGroup{},
		activeSends: 0,
		hasSession:  config.needsSession(),
		// Nobody can go on with a session whose client ID was random. A 3.1.1 broker
		// would keep it for good.
		keepSession: !config.CleanSession && config.ClientID != "",
	}
	conn.adopted.Store(config.adoptsSession())

	return conn, nil
}

// releaseConnection ends a send started with [Service.acquireConnection]. The last send
// in progress starts the idle time of the connection. It gives up a connection that could
// not be opened. The next send then opens one with its own settings.
//
// Parameters:
//   - conn: the connection of the send.
func (s *Service) releaseConnection(conn *connection) {
	conn.sends.Done()

	s.clientMutex.Lock()
	defer s.clientMutex.Unlock()

	conn.activeSends--
	if conn.activeSends > 0 || s.connection != conn {
		return
	}

	// The client is at rest after a failed first attempt. There is nothing to close.
	if !conn.opened.Load() {
		s.detachConnectionLocked()

		return
	}

	conn.lastUsed = time.Now()

	if conn.idleTimer == nil {
		conn.idleTimer = time.AfterFunc(idleTimeout, func() { s.closeIdleConnection(conn) })
	} else {
		conn.idleTimer.Reset(idleTimeout)
	}
}

// takeConnection takes the connection from the service for a close. The next send opens a
// new one after that.
//
// Returns:
//   - *connection: the connection, which the caller has to close, or nil when there was
//     none.
func (s *Service) takeConnection() *connection {
	s.clientMutex.Lock()
	defer s.clientMutex.Unlock()

	conn := s.connection
	if conn != nil {
		s.takeConnectionLocked()
	}

	return conn
}

// takeConnectionLocked takes the connection from the service for a close, and makes the
// next one wait for it. The caller holds clientMutex and has checked that there is a
// connection.
func (s *Service) takeConnectionLocked() {
	s.closing = s.connection.client.Done()

	s.detachConnectionLocked()
}

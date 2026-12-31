package mqtt

import (
	"bytes"
	"crypto/tls"
	"log"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newServiceWithLogger returns an uninitialized service that logs to the test
// output.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Service: the service.
func newServiceWithLogger(t *testing.T) *Service {
	t.Helper()

	service := &Service{}
	service.SetLogger(log.New(t.Output(), "", 0))

	return service
}

// newTestConnection returns a connection of a service that has not been opened.
//
// Parameters:
//   - t: the test.
//   - service: the service.
//
// Returns:
//   - *connection: the connection.
func newTestConnection(t *testing.T, service *Service) *connection {
	t.Helper()

	conn, err := service.newConnectionLocked(t.Context(), &Config{Host: "broker.example.com", Port: DefaultTLSPort, Topic: "t"})
	require.NoError(t, err)

	return conn
}

// TestGetID verifies the service identifier and the scheme constants.
func TestGetID(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "mqtt", (&Service{}).GetID())
	assert.Equal(t, "mqtt", Scheme)
	assert.Equal(t, "mqtts", SchemeTLS)
}

// TestInitialize verifies that Initialize applies the struct tag defaults, reads
// the URL into the config, and connects lazily.
func TestInitialize(t *testing.T) {
	t.Parallel()

	// defaults is the config for a URL without credentials or query parameters.
	defaults := Config{
		Host: "broker.example.com", Port: 1883, Topic: "test/topic",
		QoS: QoSAtMostOnce, CleanSession: true, DisableTLS: true,
	}

	// with returns defaults changed by change.
	with := func(change func(*Config)) Config {
		config := defaults
		change(&config)

		return config
	}

	// tests lists service URLs with the config Initialize should produce.
	tests := []struct {
		name   string
		rawURL string
		want   Config
	}{
		{name: "defaults", rawURL: "mqtt://broker.example.com:1883/test/topic", want: defaults},
		{name: "mqtts port", rawURL: "mqtts://broker.example.com:8883/test/topic", want: with(func(c *Config) { c.Port, c.DisableTLS = 8883, false })},
		{name: "custom port", rawURL: "mqtt://broker.example.com:9999/test/topic", want: with(func(c *Config) { c.Port = 9999 })},
		{
			name:   "query parameters",
			rawURL: "mqtt://broker.example.com:1883/test/topic?clientid=myclient&qos=1&retained=yes",
			want: with(func(c *Config) {
				c.ClientID = "myclient"
				c.QoS = QoSAtLeastOnce
				c.Retained = true
			}),
		},
		{
			name:   "credentials",
			rawURL: "mqtt://user:pass@broker.example.com:1883/test/topic",
			want: with(func(c *Config) {
				c.Username = "user"
				c.Password = "pass"
			}),
		},
		{name: "username only", rawURL: "mqtt://user@broker.example.com:1883/test/topic", want: with(func(c *Config) { c.Username = "user" })},
		{name: "TLS disabled", rawURL: "mqtts://broker.example.com:8883/test/topic?disabletls=yes", want: with(func(c *Config) { c.Port, c.DisableTLS = 8883, true })},
		{
			name:   "TLS verification skipped",
			rawURL: "mqtts://broker.example.com:8883/test/topic?skiptlsverify=yes",
			want:   with(func(c *Config) { c.Port, c.SkipTLSVerify, c.DisableTLS = 8883, true, false }),
		},
		{
			name:   "deprecated verification key",
			rawURL: "mqtts://broker.example.com:8883/test/topic?disabletlsverification=yes",
			want:   with(func(c *Config) { c.Port, c.SkipTLSVerify, c.DisableTLS = 8883, true, false }),
		},
		{name: "persistent session", rawURL: "mqtt://broker.example.com:1883/test/topic?cleansession=no", want: with(func(c *Config) { c.CleanSession = false })},
		{name: "deeply nested topic", rawURL: "mqtt://broker.example.com:1883/l1/l2/l3/l4/l5", want: with(func(c *Config) { c.Topic = "l1/l2/l3/l4/l5" })},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			serviceURL := parseTestURL(t, tt.rawURL)

			service := &Service{}
			require.NoError(t, service.Initialize(serviceURL, log.New(t.Output(), "", 0)))
			require.NotNil(t, service.Config)
			assert.Equal(t, tt.want, *service.Config)
			assert.Nil(t, service.connection, "Initialize must not connect")
		})
	}
}

// TestCreateTLSConfig verifies that the TLS config requires TLS 1.2 and is
// new on every call. It verifies certificates unless SkipTLSVerify is set,
// which logs the shared warning once.
func TestCreateTLSConfig(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	service := &Service{}
	service.SetLogger(log.New(&logs, "", 0))

	verified := service.createTLSConfig(t.Context(), &Config{})
	require.NotNil(t, verified)
	assert.False(t, verified.InsecureSkipVerify)
	assert.Equal(t, uint16(tls.VersionTLS12), verified.MinVersion)

	unverified := service.createTLSConfig(t.Context(), &Config{SkipTLSVerify: true})
	require.NotNil(t, unverified)
	assert.True(t, unverified.InsecureSkipVerify)
	assert.Equal(t, uint16(tls.VersionTLS12), unverified.MinVersion)
	service.createTLSConfig(t.Context(), &Config{SkipTLSVerify: true})
	assert.Equal(t, "WARN skipping TLS certificate verification\n", logs.String())

	assert.NotSame(t, verified, service.createTLSConfig(t.Context(), &Config{}))
}

// TestCloseWithoutConnection verifies that Close succeeds, repeatedly, when no
// connection was opened.
func TestCloseWithoutConnection(t *testing.T) {
	t.Parallel()

	service := newServiceWithLogger(t)

	for range 3 {
		require.NoError(t, service.Close())
	}
}

// TestCloseIdleConnection verifies when the idle timer of a connection closes it. The
// timer can fire while a send uses the connection, right after one has ended, or after
// the service has let go of the connection.
func TestCloseIdleConnection(t *testing.T) {
	t.Parallel()

	// tests lists states of a connection with whether the service keeps the one it has.
	tests := []struct {
		name        string
		lastUsed    time.Duration
		activeSends int
		replaced    bool
		want        bool
	}{
		{name: "idle", lastUsed: idleTimeout},
		{name: "in use", lastUsed: idleTimeout, activeSends: 1, want: true},
		{name: "just used", lastUsed: idleTimeout - time.Second, want: true},
		{name: "replaced", lastUsed: idleTimeout, replaced: true, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				service := newServiceWithLogger(t)
				conn := newTestConnection(t, service)
				conn.lastUsed = time.Now().Add(-tt.lastUsed)
				conn.activeSends = tt.activeSends

				service.connection = conn
				if tt.replaced {
					service.connection = newTestConnection(t, service)
				}

				before := service.connection
				service.closeIdleConnection(conn)

				if tt.want {
					assert.Same(t, before, service.connection)
				} else {
					assert.Nil(t, service.connection)
				}
			})
		})
	}
}

// TestReleaseReplacedConnection verifies that the end of a send leaves a newer connection
// alone. A close can replace the connection of a send in progress, whose first attempt to
// connect can then fail.
func TestReleaseReplacedConnection(t *testing.T) {
	t.Parallel()

	service := newServiceWithLogger(t)
	older := newTestConnection(t, service)
	older.activeSends = 1
	older.sends.Add(1)

	newer := newTestConnection(t, service)
	service.connection = newer

	service.releaseConnection(older)

	assert.Same(t, newer, service.connection)
	assert.Nil(t, older.idleTimer)
}

// TestClientConfig verifies the settings of the MQTT client for a service URL.
//
// The session and the login decide what a broker keeps and accepts. Each combination has
// its own case. A connection without TLS has no TLS settings. One with TLS verifies the
// certificate unless the config says otherwise.
func TestClientConfig(t *testing.T) {
	t.Parallel()

	// want holds the settings that depend on the URL.
	type want struct {
		address       string
		clientID      string
		sessionExpiry time.Duration
		adoptSession  bool
		tls           bool
		skipVerify    bool
	}

	// tests lists service URLs, or configs built in code, with the settings.
	tests := []struct {
		config *Config
		name   string
		rawURL string
		want   want
	}{
		{name: "defaults", rawURL: "mqtt://broker.example.com/t?clientid=app", want: want{address: "broker.example.com:1883", clientID: "app"}},
		{
			name:   "TLS",
			rawURL: "mqtts://broker.example.com/t?clientid=app",
			want:   want{address: "broker.example.com:8883", clientID: "app", tls: true},
		},
		{
			name:   "TLS without verification",
			rawURL: "mqtts://broker.example.com/t?clientid=app&skiptlsverify=yes",
			want:   want{address: "broker.example.com:8883", clientID: "app", tls: true, skipVerify: true},
		},
		{
			name:   "TLS on the mqtt scheme",
			rawURL: "mqtt://broker.example.com:1884/t?clientid=app&disabletls=no",
			want:   want{address: "broker.example.com:1884", clientID: "app", tls: true},
		},
		{
			name:   "no TLS on the mqtts scheme",
			rawURL: "mqtts://broker.example.com:1884/t?clientid=app&disabletls=yes",
			want:   want{address: "broker.example.com:1884", clientID: "app"},
		},
		{
			name:   "built in code",
			config: &Config{Host: "broker.example.com", Topic: "t", ClientID: "app", CleanSession: true},
			want:   want{address: "broker.example.com:8883", clientID: "app", tls: true},
		},
		{
			name:   "QoS 2",
			rawURL: "mqtt://broker.example.com/t?clientid=app&qos=2",
			want:   want{address: "broker.example.com:1883", clientID: "app", sessionExpiry: time.Minute},
		},
		{
			name:   "kept session",
			rawURL: "mqtt://broker.example.com/t?clientid=app&cleansession=no",
			want:   want{address: "broker.example.com:1883", clientID: "app", sessionExpiry: time.Minute, adoptSession: true},
		},
		{
			name:   "kept session at QoS 2",
			rawURL: "mqtt://broker.example.com/t?clientid=app&cleansession=no&qos=2",
			want:   want{address: "broker.example.com:1883", clientID: "app", sessionExpiry: time.Minute},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			config := tt.config
			if config == nil {
				service := &Service{}
				require.NoError(t, service.Initialize(parseTestURL(t, tt.rawURL), log.New(t.Output(), "", 0)))

				config = service.Config
			}

			require.NoError(t, config.prepare())

			settings := newServiceWithLogger(t).clientConfigLocked(t.Context(), config)

			assert.Equal(t, tt.want, want{
				address:       settings.Address,
				clientID:      settings.ClientID,
				sessionExpiry: settings.SessionExpiry,
				adoptSession:  settings.AdoptSession,
				tls:           settings.TLS != nil,
				skipVerify:    settings.TLS != nil && settings.TLS.InsecureSkipVerify,
			})
			assert.Equal(t, 20*time.Second, settings.KeepAlive)
			assert.Equal(t, uint32(1<<20), settings.MaximumPacketSize)

			if settings.TLS != nil {
				assert.Equal(t, uint16(tls.VersionTLS12), settings.TLS.MinVersion)
			}
		})
	}
}

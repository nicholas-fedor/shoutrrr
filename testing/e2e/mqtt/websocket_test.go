package e2e_test

import (
	"net"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestMQTTWebSocket verifies that messages are published to a real MQTT broker over
// WebSocket, with and without TLS, and that a path without a broker fails.
//
// It uses the ports and the path that EMQX has by default.
//
//nolint:paralleltest // Publishes to a live broker one message at a time.
func TestMQTTWebSocket(t *testing.T) {
	t.Run("without TLS", func(t *testing.T) {
		sendAndClose(t, webSocketURL(t, "mqtt", "8083", "/mqtt"), "E2E Test: WebSocket message", nil)
	})

	t.Run("with TLS", func(t *testing.T) {
		sendAndClose(t, addTLSParam(webSocketURL(t, "mqtts", "8084", "/mqtt")), "E2E Test: WebSocket message over TLS", nil)
	})

	t.Run("wrong path fails", func(t *testing.T) {
		sendExpectingFailure(t, webSocketURL(t, "mqtt", "8083", "/other"))
	})
}

// webSocketURL returns the broker URL for a connection over WebSocket at QoS 1, whose
// send confirms the delivery. It keeps the host and the topic, with the credentials from
// the environment.
//
// Parameters:
//   - t: the test.
//   - scheme: the scheme, which is mqtt or mqtts.
//   - port: the port of the WebSocket listener.
//   - path: the path of the WebSocket listener.
//
// Returns:
//   - string: the service URL.
func webSocketURL(t *testing.T, scheme, port, path string) string {
	t.Helper()

	serviceURL, err := url.Parse(brokerURL(t))
	require.NoError(t, err)

	serviceURL.Scheme = scheme
	serviceURL.Host = net.JoinHostPort(serviceURL.Hostname(), port)
	serviceURL.RawQuery = url.Values{"qos": {"1"}, "websocketpath": {path}}.Encode()

	return addCredentialsToURL(serviceURL.String())
}

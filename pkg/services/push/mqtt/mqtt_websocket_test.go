package mqtt_test

import (
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/nicholas-fedor/mqtt-client/mqtttest"
	"github.com/nicholas-fedor/mqtt-client/packet"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/internal/httpclient"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/push/mqtt"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// dialRecord notes the addresses that a dial function gets.
type dialRecord struct {
	// addresses holds the addresses in order.
	addresses []string
	// mu guards addresses.
	mu sync.Mutex
}

// webSocketServer is an HTTP server with a broker at the path /mqtt.
type webSocketServer struct {
	*httptest.Server

	// open counts the connections that still speak HTTP.
	open atomic.Int32
	// requests holds the requests in order.
	requests []*http.Request
	// mu guards requests.
	mu sync.Mutex
}

// TestWebSocketSend verifies that a message reaches a broker behind WebSocket, with and
// without TLS. The request has the path of the URL and does not hold the login. The
// message is larger than a WebSocket message of the client.
//
// The server with TLS offers HTTP/2 too, which cannot carry the request.
func TestWebSocketSend(t *testing.T) {
	t.Parallel()

	// tests lists schemes with the start of the server and the rest of the query.
	tests := []struct {
		start  func(server *httptest.Server)
		scheme string
		query  string
	}{
		{scheme: "mqtt", start: (*httptest.Server).Start},
		{scheme: "mqtts", start: (*httptest.Server).StartTLS, query: "&skiptlsverify=yes"},
	}

	for _, tt := range tests {
		t.Run(tt.scheme, func(t *testing.T) {
			t.Parallel()

			broker := mqtttest.NewBroker(t)
			server := newWebSocketServer(t, broker, tt.start)
			address := server.Listener.Addr().String()
			service := newService(t,
				tt.scheme+"://user:hunter2@"+address+"/t?qos=2&websocketpath=/mqtt"+tt.query, nil, t.Output())
			message := strings.Repeat("x", 100<<10)

			require.NoError(t, service.Send(message, nil))
			require.NoError(t, service.Send("second", nil))

			conns := broker.Conns()
			require.Len(t, conns, 1)
			assert.Equal(t, []string{message, "second"}, payloads(conns[0]))
			assert.Equal(t, packet.Secret("hunter2"), conns[0].Received[*packet.Connect]()[0].Password)

			require.NoError(t, service.Close())
			assert.Eventually(t, func() bool { return len(conns[0].Received[*packet.Disconnect]()) == 1 }, 2*time.Second, time.Millisecond)

			requests := server.received()
			require.Len(t, requests, 1)
			assert.Equal(t, "/mqtt", requests[0].RequestURI)
			assert.Empty(t, requests[0].Header.Get("Authorization"))
		})
	}
}

// TestWebSocketRefusals verifies that a send fails at once when the server cannot carry
// MQTT at the path, and when its certificate cannot be verified. The error says why.
func TestWebSocketRefusals(t *testing.T) {
	t.Parallel()

	plain := newWebSocketServer(t, mqtttest.NewBroker(t), (*httptest.Server).Start).Listener.Addr().String()
	secure := newWebSocketServer(t, mqtttest.NewBroker(t), (*httptest.Server).StartTLS).Listener.Addr().String()

	// tests lists service URLs with the end of the error.
	tests := []struct {
		name    string
		rawURL  string
		wantErr string
	}{
		{
			name: "wrong path", rawURL: "mqtt://" + plain + "/t?websocketpath=/other",
			wantErr: "server refused the WebSocket connection: 404 Not Found",
		},
		{
			name: "another protocol", rawURL: "mqtt://" + plain + "/t?websocketpath=/chat",
			wantErr: "server did not select the mqtt subprotocol",
		},
		{
			name: "certificate", rawURL: "mqtts://" + secure + "/t?websocketpath=/mqtt",
			wantErr: "certificate signed by unknown authority",
		},
		{
			name: "no TLS", rawURL: "mqtts://" + plain + "/t?websocketpath=/mqtt",
			wantErr: "server gave HTTP response to HTTPS client",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := newService(t, tt.rawURL, nil, t.Output()).Send("message", nil)

			require.ErrorContains(t, err, "connecting to MQTT broker: opening the connection: ")
			require.ErrorContains(t, err, tt.wantErr)
			assert.NotErrorIs(t, err, context.DeadlineExceeded)
		})
	}
}

// TestWebSocketRefusedConnectionIsClosed verifies that a refused request leaves no
// connection to the server behind, with the default dial function and with a custom one.
func TestWebSocketRefusedConnectionIsClosed(t *testing.T) {
	t.Parallel()

	// tests lists dial functions by name.
	tests := map[string]types.DialContextFunc{"default": nil, "custom": new(net.Dialer).DialContext}

	for name, dial := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := newWebSocketServer(t, mqtttest.NewBroker(t), (*httptest.Server).Start)
			service := newService(t, "mqtt://"+server.Listener.Addr().String()+"/t?websocketpath=/other", dial, t.Output())

			require.ErrorContains(t, service.Send("message", nil), "404 Not Found")
			assert.Eventually(t, func() bool { return server.open.Load() == 0 }, 2*time.Second, time.Millisecond)
		})
	}
}

// TestWebSocketRedirect verifies that a connection does not follow a redirect to another
// host, which would get the login. The send fails at once.
func TestWebSocketRedirect(t *testing.T) {
	t.Parallel()

	broker := mqtttest.NewBroker(t)
	target := newWebSocketServer(t, broker, (*httptest.Server).Start)
	_, port, err := net.SplitHostPort(target.Listener.Addr().String())
	require.NoError(t, err)

	server := httptest.NewServer(http.RedirectHandler("http://localhost:"+port+"/mqtt", http.StatusFound))
	t.Cleanup(server.Close)

	err = newService(t, "mqtt://"+server.Listener.Addr().String()+"/t?websocketpath=/mqtt", nil, t.Output()).
		Send("message", nil)

	require.ErrorIs(t, err, httpclient.ErrRedirectRefused)
	require.NotErrorIs(t, err, context.DeadlineExceeded)
	assert.Empty(t, broker.Conns())
}

// TestWebSocketCloseReason verifies that the password stays out of the error and the
// logs when the server repeats it in the reason that ends the connection. The client
// cuts the text of a long reason, which control characters make four times as long. Words
// of the WebSocket library stay, because their absence would give the password away.
func TestWebSocketCloseReason(t *testing.T) {
	t.Parallel()

	// tests lists reasons with the part of the message that is left.
	tests := []struct {
		name     string
		password string
		reason   string
		want     string
	}{
		{name: "short", password: "hunter2", reason: "no access for user:hunter2", want: `reason = "no access for user:[redacted]"`},
		{
			name: "cut", password: "hunter2", reason: "hunter2 is wrong" + strings.Repeat("\x01", 100),
			want: `reason = "[redacted] is wrong`,
		},
		{
			name: "word of the library", password: "status", reason: "wrong status",
			want: `status = StatusPolicyViolation and reason = "wrong [redacted]"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				conn, err := websocket.Accept(writer, request, &websocket.AcceptOptions{Subprotocols: []string{"mqtt"}})
				if err == nil {
					_ = conn.Close(websocket.StatusPolicyViolation, tt.reason)
				}
			}))
			t.Cleanup(server.Close)

			var logs syncBuffer

			service := newService(t, "mqtt://user:"+tt.password+"@"+server.Listener.Addr().String()+"/t?websocketpath=/mqtt", nil, &logs)

			err := sendOnce(t, service, &logs)
			require.ErrorContains(t, err, tt.want)
			assert.Contains(t, logs.String(), "[redacted]")
			assert.NotContains(t, err.Error()+logs.String(), tt.reason)
			assert.NotContains(t, err.Error()+logs.String(), "hunter2")
		})
	}
}

// TestWebSocketRoute verifies the way of a connection over WebSocket. It goes through a
// tunnel of the proxy that the HTTP transport uses. A custom dial function gets the
// address of the broker, with the default port of the scheme, and takes the place of the
// proxy.
//
// It replaces the default transport and cannot run in parallel.
//
//nolint:paralleltest // The default transport is global.
func TestWebSocketRoute(t *testing.T) {
	original := http.DefaultTransport

	t.Cleanup(func() { http.DefaultTransport = original })

	// tests lists service URLs with the start of the server and the address of the broker.
	tests := []struct {
		start   func(server *httptest.Server)
		name    string
		rawURL  string
		address string
	}{
		{
			name: "TLS", start: (*httptest.Server).StartTLS, address: "broker.example.invalid:443",
			rawURL: "mqtts://broker.example.invalid/t?websocketpath=/mqtt&skiptlsverify=yes",
		},
		{
			name: "no TLS", start: (*httptest.Server).Start, address: "broker.example.invalid:80",
			rawURL: "mqtt://broker.example.invalid/t?websocketpath=/mqtt",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			broker := mqtttest.NewBroker(t)
			server := newWebSocketServer(t, broker, tt.start)

			var throughProxy, dialed dialRecord

			proxy := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				throughProxy.add(request.Method + " " + request.Host)
				tunnel(request.Context(), t, writer, server.Listener.Addr().String())
			}))
			t.Cleanup(proxy.Close)

			proxyURL, err := url.Parse(proxy.URL)
			require.NoError(t, err)

			http.DefaultTransport = &http.Transport{Proxy: http.ProxyURL(proxyURL)}

			service := newService(t, tt.rawURL, nil, t.Output())
			require.NoError(t, service.Send("message", nil))
			require.NoError(t, service.Close())
			assert.Equal(t, []string{"CONNECT " + tt.address}, throughProxy.list())

			service.SetDialContext(func(ctx context.Context, network, address string) (net.Conn, error) {
				dialed.add(address)

				return new(net.Dialer).DialContext(ctx, network, server.Listener.Addr().String())
			})
			require.NoError(t, service.Send("message", nil))
			assert.Equal(t, []string{tt.address}, dialed.list())
			assert.Len(t, throughProxy.list(), 1)
			assert.Len(t, broker.Conns(), 2)
		})
	}
}

// newWebSocketServer starts a server with the broker at the path /mqtt and another
// protocol at /chat. It runs until the test ends.
//
// Parameters:
//   - t: the test.
//   - broker: the broker.
//   - start: starts the server, with TLS or without it. With TLS it prefers HTTP/2.
//
// Returns:
//   - *webSocketServer: the server.
func newWebSocketServer(t *testing.T, broker *mqtttest.Broker, start func(server *httptest.Server)) *webSocketServer {
	t.Helper()

	server := &webSocketServer{}
	mux := http.NewServeMux()
	mux.HandleFunc("/mqtt", func(writer http.ResponseWriter, request *http.Request) {
		server.mu.Lock()
		server.requests = append(server.requests, request)
		server.mu.Unlock()

		conn, err := websocket.Accept(writer, request, &websocket.AcceptOptions{Subprotocols: []string{"mqtt"}})
		if err == nil {
			//nolint:contextcheck // The connection outlives the request.
			broker.Serve(websocket.NetConn(context.Background(), conn, websocket.MessageBinary))
		}
	})
	mux.HandleFunc("/chat", func(writer http.ResponseWriter, request *http.Request) {
		_, _ = websocket.Accept(writer, request, &websocket.AcceptOptions{Subprotocols: []string{"chat"}})
	})

	server.Server = httptest.NewUnstartedServer(mux)
	// A client that does not trust the certificate is a failure the tests ask for.
	server.Config.ErrorLog = log.New(io.Discard, "", 0)

	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		switch state {
		case http.StateNew:
			server.open.Add(1)
		case http.StateClosed, http.StateHijacked:
			server.open.Add(-1)
		case http.StateActive, http.StateIdle:
		default:
		}
	}
	server.EnableHTTP2 = true
	start(server.Server)
	t.Cleanup(server.Close)

	return server
}

// sendOnce sends a message whose first attempt to connect fails. It gives up when the
// client has logged that failure, which it does before it waits for another attempt.
//
// Parameters:
//   - t: the test.
//   - service: the service.
//   - logs: the log output of the service.
//
// Returns:
//   - error: the error of the send, which holds the failure.
func sendOnce(t *testing.T, service *mqtt.Service, logs *syncBuffer) error {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	go func() {
		for ctx.Err() == nil && !strings.Contains(logs.String(), "MQTT client error") {
			time.Sleep(time.Millisecond)
		}

		cancel()
	}()

	return service.SendContext(ctx, "message", nil)
}

// tunnel answers a CONNECT request and copies the bytes between the client and a server
// until either side ends.
//
// Parameters:
//   - ctx: cancellation for the connection to the server.
//   - t: the test.
//   - writer: the answer to the client.
//   - address: the address of the server.
func tunnel(ctx context.Context, t *testing.T, writer http.ResponseWriter, address string) {
	t.Helper()

	target, err := new(net.Dialer).DialContext(ctx, "tcp", address)
	if err != nil {
		t.Errorf("connecting to the server: %v", err)

		return
	}

	defer func() { _ = target.Close() }()

	client, _, err := http.NewResponseController(writer).Hijack()
	if err != nil {
		t.Errorf("taking over the connection: %v", err)

		return
	}

	defer func() { _ = client.Close() }()

	if _, err := io.WriteString(client, "HTTP/1.1 200 OK\r\n\r\n"); err != nil {
		return
	}

	ended := make(chan struct{}, 2)

	for _, pair := range [][2]net.Conn{{target, client}, {client, target}} {
		go func() {
			_, _ = io.Copy(pair[0], pair[1])

			ended <- struct{}{}
		}()
	}

	<-ended
}

// add notes an address.
//
// Parameters:
//   - address: the address.
func (d *dialRecord) add(address string) {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.addresses = append(d.addresses, address)
}

// list returns the addresses so far.
//
// Returns:
//   - []string: the addresses in order.
func (d *dialRecord) list() []string {
	d.mu.Lock()
	defer d.mu.Unlock()

	return d.addresses
}

// received returns the requests to the broker so far.
//
// Returns:
//   - []*http.Request: the requests in order.
func (s *webSocketServer) received() []*http.Request {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.requests
}

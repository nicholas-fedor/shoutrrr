package mqtt

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/mqtt-client/websocket"

	coder "github.com/coder/websocket"

	"github.com/nicholas-fedor/shoutrrr/internal/httpclient"
	"github.com/nicholas-fedor/shoutrrr/internal/redact"
	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/internal/transport"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// webSocketConn is a connection over WebSocket. It keeps the credential of the login out of
// the errors that hold the server's reason for ending the connection. The client cuts the
// text of an error, so the credential has to go before the client gets it.
type webSocketConn struct {
	net.Conn

	// credential is the password of the login, or the username of one without a password.
	credential string
}

// webSocketDial returns the dial function for a broker behind WebSocket. Such a
// connection starts as an HTTP request, so it uses the proxy of the HTTP_PROXY and
// HTTPS_PROXY environment variables and the redirect policy of the HTTP services. In a
// browser, the browser decides about both and about TLS.
//
// Parameters:
//   - config: the configuration, with its defaults applied and its checks passed.
//   - tlsConfig: the TLS settings, or nil for a connection without TLS.
//   - dial: the custom function that opens the TCP connection, or nil. With it, the
//     connection uses no proxy.
//
// Returns:
//   - types.DialContextFunc: the dial function, which ignores its network and address.
func webSocketDial(config *Config, tlsConfig *tls.Config, dial types.DialContextFunc) types.DialContextFunc {
	broker := &url.URL{
		Scheme: "wss",
		Host:   serviceurl.JoinHostPortNumber(config.Host, config.brokerPort()),
		Path:   config.WebSocketPath,
	}
	if config.DisableTLS {
		broker.Scheme = "ws"
	}

	options := websocket.Options{Header: nil, HTTPClient: nil}

	// A browser handles TLS, proxies and redirects itself, so the library accepts no HTTP
	// client there. A custom function cannot work there either, and its error says so.
	if runtime.GOOS != "js" || dial != nil {
		options.HTTPClient = httpclient.NewClient(webSocketTransport(tlsConfig, dial), 0)
	}

	connect, credential := websocket.Dialer(broker.String(), options), config.credential()

	return func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := connect(ctx, network, address)
		if err != nil {
			// The library leaves the server's words out of this error. The client needs
			// the error as it is to tell whether another attempt can succeed.
			return nil, err
		}

		return &webSocketConn{Conn: conn, credential: credential}, nil
	}
}

// webSocketTransport returns the HTTP transport for the request that starts a connection.
//
// Parameters:
//   - tlsConfig: the TLS settings, or nil for a connection without TLS.
//   - dial: the custom function that opens the TCP connection, or nil.
//
// Returns:
//   - *http.Transport: the transport.
func webSocketTransport(tlsConfig *tls.Config, dial types.DialContextFunc) *http.Transport {
	var roundTripper *http.Transport

	if dial == nil {
		roundTripper = transport.New(tlsConfig)
	} else {
		// The custom function can hold a policy about destinations. It has to see the
		// address of the broker and not that of a proxy.
		roundTripper = &http.Transport{DialContext: dial, TLSClientConfig: tlsConfig}
	}

	// A connection whose request was refused has no further use.
	roundTripper.DisableKeepAlives = true

	return roundTripper
}

// closeError removes the credential of the login from the server's reason for ending a
// WebSocket connection, which can repeat it. It also puts that reason on one line and cuts
// it to 500 characters.
//
// Parameters:
//   - err: the error of the connection, which may be nil.
//   - credential: the password of the login, or the username of one without a password.
//
// Returns:
//   - error: err when it holds no such reason. Otherwise an error with the cleaned
//     message, which matches the same errors with errors.Is.
func closeError(err error, credential string) error {
	if err == nil {
		return nil
	}

	text := err.Error()
	cleaned := text

	if closing, ok := errors.AsType[coder.CloseError](err); ok {
		original := closing.Error()
		closing.Reason = redact.ServerText(closing.Reason, nil, credential)
		cleaned = strings.ReplaceAll(text, original, closing.Error())
	} else if runtime.GOOS == "js" && credential != "" {
		// The error of a browser has no type, and its text has the reason in quotes.
		quoted := strconv.Quote(credential)
		cleaned = redact.ServerText(text, nil, credential, quoted[1:len(quoted)-1])
	}

	// The client compares some errors by identity, such as the end of the data.
	if cleaned == text {
		return err
	}

	return redact.WithMessage(err, cleaned)
}

// Read reads from the connection.
//
// Parameters:
//   - buffer: takes the bytes.
//
// Returns:
//   - int: the number of bytes.
//   - error: the reason why the connection ended, without the credential, or nil.
func (c *webSocketConn) Read(buffer []byte) (int, error) {
	count, err := c.Conn.Read(buffer)

	return count, closeError(err, c.credential)
}

// Write writes to the connection.
//
// Parameters:
//   - data: the bytes.
//
// Returns:
//   - int: the number of bytes that were written.
//   - error: the reason why the connection ended, without the credential, or nil.
func (c *webSocketConn) Write(data []byte) (int, error) {
	count, err := c.Conn.Write(data)

	return count, closeError(err, c.credential)
}

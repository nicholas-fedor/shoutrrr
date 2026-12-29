package smtp

import (
	"context"
	"crypto/tls"
	"net"
	"net/smtp"
	"strconv"
	"time"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// limitedConn is a connection that stops reading once the server has sent too much.
// [net/smtp] keeps a whole reply in memory and does not limit its size.
type limitedConn struct {
	// Conn is the wrapped connection.
	net.Conn

	// left is the number of bytes that can still be read.
	left int64
}

// Limits on what the server can send in a session. TLS records and certificates count
// too.
const (
	// maxSessionRead is the number of bytes for a session without its recipients, 1 MiB.
	// A certificate message of the TLS handshake can hold up to 256 KiB.
	maxSessionRead = 1 << 20
	// maxRecipientRead is the number of bytes added for each recipient, 16 KiB. A
	// recipient takes five replies, which are usually one line of at most 512 bytes.
	maxRecipientRead = 16 << 10
)

// Read reads from the connection until the limit is reached.
//
// Parameters:
//   - buffer: receives the data.
//
// Returns:
//   - int: the number of bytes read.
//   - error: an error once the limit is reached, or the connection's error.
func (c *limitedConn) Read(buffer []byte) (int, error) {
	if c.left == 0 {
		return 0, errTooMuchData
	}

	count, err := c.Conn.Read(buffer[:min(int64(len(buffer)), c.left)])
	c.left -= int64(count)

	return count, err //nolint:wrapcheck // The connection's own error is the result.
}

// dialClient establishes a connection to the SMTP server using the provided configuration.
//
// A custom dial function is used when non-nil; otherwise a default [net.Dialer]
// opens the TCP connection. Implicit TLS is applied after the TCP dial when
// [useImplicitTLS] reports that it is required. The context deadline is applied
// to the connection when present. When the context ends before the returned
// stop function is called, the connection's blocked reads and writes return at
// once. Reading more than 1 MiB plus 16 KiB for each recipient fails, unless dial
// returned a TLS connection.
//
// Parameters:
//   - ctx: Context that bounds dialing and the connection deadline.
//   - config: SMTP configuration providing host, port, encryption, and TLS options.
//   - dial: Optional custom TCP dial function. Nil uses [net.Dialer.DialContext].
//
// Returns:
//   - *smtp.Client: the client wrapping the established connection.
//   - func() bool: the [context.AfterFunc] stop function of that watch. Call it
//     once the session is over.
//   - error: an error if dialing, applying the deadline, or creating the client
//     fails.
func dialClient(ctx context.Context, config *Config, dial types.DialContextFunc) (*smtp.Client, func() bool, error) {
	addr := net.JoinHostPort(config.Host, strconv.FormatUint(uint64(config.Port), 10))

	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}

	conn, err := dial(ctx, "tcp", addr)
	if err != nil {
		return nil, nil, fail(FailConnectToServer, err)
	}

	// The limit covers the whole session. One that started again with each command could be
	// evaded, because a server can make the TLS client write in the middle of a reply. It
	// sits below TLS, because net/smtp recognizes a TLS connection by its type. A custom
	// dial function can return a TLS connection, which has no limit. Wrapped, it would
	// count as unencrypted, and the login would be refused.
	if _, isTLS := conn.(*tls.Conn); !isTLS {
		conn = &limitedConn{Conn: conn, left: maxSessionRead + int64(len(config.ToAddresses))*maxRecipientRead}
	}

	if useImplicitTLS(config.Encryption, config.Port) {
		tlsConn := tls.Client(conn, newTLSConfig(config))
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			_ = conn.Close()

			return nil, nil, fail(FailConnectToServer, err)
		}

		conn = tlsConn
	}

	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			_ = conn.Close()

			return nil, nil, fail(FailConnectToServer, err)
		}
	}

	// A deadline in the past ends the reads and writes the session is blocked
	// in, so a canceled send stops at once instead of at its deadline. The
	// connection is safe to change from another goroutine.
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) }) //nolint:errcheck // Fails only on a closed connection.

	client, err := smtp.NewClient(conn, config.Host)
	if err != nil {
		stop()

		_ = conn.Close()

		return nil, nil, fail(FailCreateSMTPClient, config.replyError(err, nil))
	}

	return client, stop, nil
}

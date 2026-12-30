package transport

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"time"
)

// limitedConn is a connection that stops reading once the server has sent too much.
type limitedConn struct {
	// Conn is the wrapped connection.
	net.Conn

	// left is the number of bytes that can still be read.
	left int64
}

// ErrTooMuchData is returned by the reads of a connection from [LimitConn] once the
// server has sent more than its limit.
var ErrTooMuchData = errors.New("the server sent too much data")

// LimitConn limits what the server can send over a connection. Clients of protocols such
// as SMTP and XMPP keep what they read in memory until it is complete, and set no limit.
//
// The limit covers the whole connection. One that started again with each request could be
// evaded, because a server can make a TLS client write in the middle of a reply.
//
// Wrap the connection before its TLS handshake, whose data counts too. A connection that
// is already TLS, such as one from a custom dial function, is returned without a limit.
// The clients recognize TLS by that type and would treat a wrapped one as unencrypted.
//
// Parameters:
//   - conn: the connection.
//   - limit: the number of bytes that can be read.
//
// Returns:
//   - net.Conn: the connection, whose reads fail with [ErrTooMuchData] past the limit.
func LimitConn(conn net.Conn, limit int64) net.Conn {
	if _, isTLS := conn.(*tls.Conn); isTLS {
		return conn
	}

	return &limitedConn{Conn: conn, left: limit}
}

// WithContextErr adds ctx's error to the error of a connection that was stopped because
// ctx ended.
//
// Such a connection fails with a timeout or as closed, which does not match ctx's error by
// itself. Any other error keeps its own cause, even when ctx ended at the same moment. Once
// ctx's deadline has passed, ctx counts as ended even before its own timer has fired.
//
// Parameters:
//   - ctx: the context of the send.
//   - err: the error, or nil.
//
// Returns:
//   - error: err, wrapped with ctx's error when ctx stopped the connection.
func WithContextErr(ctx context.Context, err error) error {
	stopped := errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, net.ErrClosed) || errors.Is(err, io.ErrClosedPipe)
	if !stopped {
		return err
	}

	ctxErr := ctx.Err()
	if deadline, ok := ctx.Deadline(); ctxErr == nil && ok && !time.Now().Before(deadline) {
		ctxErr = context.DeadlineExceeded
	}

	if ctxErr == nil || errors.Is(err, ctxErr) {
		return err
	}

	return fmt.Errorf("%w: %w", err, ctxErr)
}

// Read reads from the connection until the limit is reached.
//
// Parameters:
//   - buffer: receives the data.
//
// Returns:
//   - int: the number of bytes read.
//   - error: [ErrTooMuchData] once the limit is reached, or the connection's error.
func (c *limitedConn) Read(buffer []byte) (int, error) {
	if c.left == 0 {
		return 0, ErrTooMuchData
	}

	count, err := c.Conn.Read(buffer[:min(int64(len(buffer)), c.left)])
	c.left -= int64(count)

	return count, err //nolint:wrapcheck // The connection's own error is the result.
}

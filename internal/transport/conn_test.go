package transport

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLimitConn verifies that the reads of a limited connection return exactly the limit
// and then fail, however much of the data each read asks for.
func TestLimitConn(t *testing.T) {
	t.Parallel()

	client, server := net.Pipe()

	t.Cleanup(func() { _ = client.Close() })

	go func() { _, _ = io.WriteString(server, strings.Repeat("x", 100)) }()

	read, err := io.ReadAll(LimitConn(client, 40))

	require.ErrorIs(t, err, ErrTooMuchData)
	assert.Equal(t, strings.Repeat("x", 40), string(read))
}

// TestLimitConnTLS verifies that a TLS connection keeps its type, by which the clients of
// a protocol recognize it.
func TestLimitConnTLS(t *testing.T) {
	t.Parallel()

	client, _ := net.Pipe()
	conn := tls.Client(client, TLSConfig("mail.example.com"))

	assert.Same(t, conn, LimitConn(conn, 40))
}

// TestWithContextErr verifies that only the error of a stopped connection gains the error
// of a context that ended. A failure with its own cause, such as a rejected login, keeps
// it even when the context ended at the same moment.
func TestWithContextErr(t *testing.T) {
	t.Parallel()

	timeout := fmt.Errorf("reading reply: %w", os.ErrDeadlineExceeded)
	rejected := errors.New("535 authentication failed")

	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	expired, stop := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	t.Cleanup(stop)

	// tests lists errors and contexts with the context error the result
	// should match, if any.
	tests := []struct {
		ctx     context.Context //nolint:containedctx // Each case needs its own context.
		err     error
		wantCtx error
		name    string
	}{
		{name: "timeout after cancel", ctx: canceled, err: timeout, wantCtx: context.Canceled},
		{name: "timeout after deadline", ctx: expired, err: timeout, wantCtx: context.DeadlineExceeded},
		{name: "closed after cancel", ctx: canceled, err: net.ErrClosed, wantCtx: context.Canceled},
		{name: "closed pipe after deadline", ctx: expired, err: io.ErrClosedPipe, wantCtx: context.DeadlineExceeded},
		{name: "timeout with a live context", ctx: t.Context(), err: timeout},
		{name: "other error after cancel", ctx: canceled, err: rejected},
		{name: "other error after deadline", ctx: expired, err: rejected},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := WithContextErr(tt.ctx, tt.err)

			require.ErrorIs(t, got, tt.err)

			if tt.wantCtx != nil {
				require.ErrorIs(t, got, tt.wantCtx)
			} else {
				assert.Equal(t, tt.err, got)
			}
		})
	}

	assert.NoError(t, WithContextErr(canceled, nil))
}

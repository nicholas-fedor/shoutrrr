package app

import (
	"context"
	"io"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// blockingReader blocks every read until its channel closes, as a terminal does
// while no one types.
type blockingReader struct {
	// release ends the blocked reads.
	release chan struct{}
	// reads counts the reads started.
	reads int
}

// Read blocks until the reader is released, then reports the end of input.
//
// Parameters:
//   - _: the buffer, which is never filled.
//
// Returns:
//   - int: zero.
//   - error: io.EOF once released.
func (r *blockingReader) Read([]byte) (int, error) {
	r.reads++
	<-r.release

	return 0, io.EOF
}

// TestContextReaderReadsSource verifies that the source's bytes and its end come
// through unchanged.
func TestContextReaderReadsSource(t *testing.T) {
	t.Parallel()

	read, err := io.ReadAll(newContextReader(t.Context(), strings.NewReader("hello")))
	require.NoError(t, err)
	assert.Equal(t, "hello", string(read))
}

// TestContextReaderStopsAtCancel verifies that a read blocked on its source
// returns the context's error once the context ends. It also checks that the
// source is not read before the first read.
func TestContextReaderStopsAtCancel(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		source := &blockingReader{release: make(chan struct{}), reads: 0}
		ctx, cancel := context.WithCancel(t.Context())

		reader := newContextReader(ctx, source)

		synctest.Wait()
		assert.Zero(t, source.reads, "the source is read only once asked")

		result := make(chan error, 1)

		go func() {
			_, err := reader.Read(make([]byte, 8))
			result <- err
		}()

		synctest.Wait()
		cancel()

		require.ErrorIs(t, <-result, context.Canceled)

		close(source.release)
	})
}

// TestContextReaderAfterCancel verifies that every read after the context ends
// returns the context's error. That holds when the context ended before the first
// read, and when the source had already reported its end. A context that ended
// first also leaves the source unread.
func TestContextReaderAfterCancel(t *testing.T) {
	t.Parallel()

	t.Run("before the first read", func(t *testing.T) {
		t.Parallel()

		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			cancel()

			source := &blockingReader{release: make(chan struct{}), reads: 0}
			n, err := newContextReader(ctx, source).Read(make([]byte, 8))

			require.ErrorIs(t, err, context.Canceled)
			assert.Zero(t, n)

			synctest.Wait()
			assert.Zero(t, source.reads, "an ended context leaves the source unread")
		})
	})

	t.Run("after the end of input", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(t.Context())
		reader := newContextReader(ctx, strings.NewReader(""))

		_, err := reader.Read(make([]byte, 8))
		require.ErrorIs(t, err, io.EOF)

		cancel()

		_, err = reader.Read(make([]byte, 8))
		require.ErrorIs(t, err, context.Canceled)
	})
}

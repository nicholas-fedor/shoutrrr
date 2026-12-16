package app

import (
	"context"
	"io"
	"sync"
)

// contextReader reads from a source until a context ends. A command waiting on
// stdin, such as a generator's prompt, therefore stops at a signal.
type contextReader struct {
	// ctx ends the reads when canceled.
	ctx context.Context //nolint:containedctx // The reader serves reads made after it is built.
	// source is the reader copied from, such as os.Stdin.
	source io.Reader
	// pipe returns what was copied from the source, then the source's error or
	// the context's error.
	pipe *io.PipeReader
	// writer feeds the pipe.
	writer *io.PipeWriter
	// start begins copying at the first read, which leaves stdin untouched for a
	// command that never reads it.
	start sync.Once
}

// newContextReader returns a reader that reads from a source until a context
// ends, after which every read returns the context's error.
//
// Parameters:
//   - ctx: ends the reads when canceled.
//   - source: the reader to read from.
//
// Returns:
//   - io.Reader: the reader.
func newContextReader(ctx context.Context, source io.Reader) io.Reader {
	pipe, writer := io.Pipe()

	return &contextReader{ctx: ctx, source: source, pipe: pipe, writer: writer, start: sync.Once{}}
}

// Read reads from the source. Once the context ends, it returns the context's
// error, even while the source is still blocked.
//
// Parameters:
//   - buffer: receives the bytes read.
//
// Returns:
//   - int: the number of bytes read.
//   - error: io.EOF at the end of the source, the source's error, or the
//     context's error.
func (r *contextReader) Read(buffer []byte) (int, error) {
	// An ended context admits no more input, even when the source has some
	// ready or has already reported its end.
	if err := r.ctx.Err(); err != nil {
		return 0, err //nolint:wrapcheck // The reader reports the context's error unchanged.
	}

	r.start.Do(func() {
		// The copy goroutine ends with the source. A source still blocked when
		// the context ends keeps it until the process exits.
		go func() {
			_, err := io.Copy(r.writer, r.source)
			_ = r.writer.CloseWithError(err)
		}()

		context.AfterFunc(r.ctx, func() { _ = r.writer.CloseWithError(r.ctx.Err()) })
	})

	return r.pipe.Read(buffer) //nolint:wrapcheck // The reader passes its source's errors through unchanged.
}

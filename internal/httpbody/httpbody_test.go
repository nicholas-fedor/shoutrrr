package httpbody_test

import (
	"bufio"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/internal/jsonopts"
)

// countingReader counts the bytes read through it.
type countingReader struct {
	// r is the wrapped reader.
	r io.Reader
	// n is the number of bytes read so far.
	n int64
}

// named is the JSON value the DecodeJSON tests decode.
type named struct {
	// Name is the decoded name.
	Name string `json:"name"`
}

// closeRecorder is a response body that counts the bytes read through it and
// records whether it was closed.
type closeRecorder struct {
	// countingReader counts the bytes read.
	countingReader

	// closed is true once Close was called.
	closed bool
}

// errRead is the failure returned by the failing readers in the tests.
var errRead = errors.New("read failed")

// Read reads from the wrapped reader and counts the bytes.
//
// Parameters:
//   - p: the buffer to read into.
//
// Returns:
//   - int: the number of bytes read.
//   - error: the wrapped reader's error.
func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)

	return n, err
}

// Close records that the body was closed.
//
// Returns:
//   - error: always nil.
func (c *closeRecorder) Close() error {
	c.closed = true

	return nil
}

// TestLimit verifies that a limited body reads at most [httpbody.MaxSize]+1
// bytes and then fails with [httpbody.ErrTooLarge]. Its Close reads the rest of
// a body whose declared length is within the limit before it closes the body,
// and closes a body of unknown or larger length without reading on. A body that
// declares no bytes but holds some, as a client other than net/http can return,
// is still limited and read to its end.
func TestLimit(t *testing.T) {
	t.Parallel()

	// tests lists body sizes and declared lengths with the bytes a read to the
	// end takes, and the bytes taken by a 10-byte read followed by a Close.
	tests := map[string]struct {
		size          int64
		length        int64
		wantRead      int64
		wantAfterRead int64
	}{
		"within the limit":        {size: 100, length: 100, wantRead: 100, wantAfterRead: 100},
		"at the limit":            {size: httpbody.MaxSize, length: httpbody.MaxSize, wantRead: httpbody.MaxSize, wantAfterRead: httpbody.MaxSize},
		"declared over the limit": {size: 3 * httpbody.MaxSize, length: 3 * httpbody.MaxSize, wantRead: httpbody.MaxSize + 1, wantAfterRead: 10},
		"unknown length":          {size: 100, length: -1, wantRead: 100, wantAfterRead: 10},
		"unknown length over it":  {size: 3 * httpbody.MaxSize, length: -1, wantRead: httpbody.MaxSize + 1, wantAfterRead: 10},
		"declared empty":          {size: 100, length: 0, wantRead: 100, wantAfterRead: 100},
	}

	for name, tt := range tests {
		t.Run(name+" read", func(t *testing.T) {
			t.Parallel()

			body := &closeRecorder{r: strings.NewReader(strings.Repeat("a", int(tt.size)))}
			limited := httpbody.Limit(body, tt.length)

			read, err := io.Copy(io.Discard, limited)

			if tt.size > httpbody.MaxSize {
				require.ErrorIs(t, err, httpbody.ErrTooLarge)
			} else {
				require.NoError(t, err)
			}

			assert.Equal(t, tt.wantRead, read)
			assert.False(t, body.closed)

			require.NoError(t, limited.Close())
			assert.Equal(t, tt.wantRead, body.n)
			assert.True(t, body.closed)
		})

		t.Run(name+" close after a partial read", func(t *testing.T) {
			t.Parallel()

			body := &closeRecorder{r: strings.NewReader(strings.Repeat("a", int(tt.size)))}
			limited := httpbody.Limit(body, tt.length)

			_, err := io.ReadFull(limited, make([]byte, 10))
			require.NoError(t, err)
			require.NoError(t, limited.Close())

			assert.Equal(t, tt.wantAfterRead, body.n)
			assert.True(t, body.closed)
		})
	}
}

// TestLimitNoBody verifies that [http.NoBody], which net/http gives a reply
// without a body, is returned as it is, since it has nothing to limit or read.
func TestLimitNoBody(t *testing.T) {
	t.Parallel()

	limited := httpbody.Limit(http.NoBody, 0)

	assert.Equal(t, http.NoBody, limited)
	require.NoError(t, limited.Close())
}

// TestMalformedTrailer verifies that the read error of a body with a malformed
// trailer does not repeat the trailer, which net/http quotes. A body from
// [httpbody.Limit] and [httpbody.Read] each remove it on their own.
func TestMalformedTrailer(t *testing.T) {
	t.Parallel()

	const reply = "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n2\r\nOK\r\n0\r\nsecret trailer\r\n\r\n"

	// tests lists the ways to read a reply by name.
	tests := map[string]func(res *http.Response) ([]byte, error){
		"Limit": func(res *http.Response) ([]byte, error) {
			return io.ReadAll(httpbody.Limit(res.Body, res.ContentLength))
		},
		"Read": func(res *http.Response) ([]byte, error) { return httpbody.Read(res.Body) },
	}

	for name, read := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			res, err := http.ReadResponse(bufio.NewReader(strings.NewReader(reply)), nil)
			require.NoError(t, err)

			got, err := read(res)

			assert.Equal(t, "OK", string(got))
			require.ErrorContains(t, err, "malformed MIME header")
			assert.NotContains(t, err.Error(), "secret")
			require.NoError(t, res.Body.Close())
		})
	}
}

// TestRead verifies that a body within the limit is returned whole, and that a
// larger one is cut to the limit and reported as [httpbody.ErrTooLarge] after
// reading one byte past the limit.
func TestRead(t *testing.T) {
	t.Parallel()

	// tests lists body sizes with the bytes that are read and returned.
	tests := map[string]struct {
		size     int
		want     int
		wantRead int64
	}{
		"empty body":              {size: 0, want: 0, wantRead: 0},
		"under the limit":         {size: 3, want: 3, wantRead: 3},
		"at the limit":            {size: httpbody.MaxSize, want: httpbody.MaxSize, wantRead: httpbody.MaxSize},
		"one byte over the limit": {size: httpbody.MaxSize + 1, want: httpbody.MaxSize, wantRead: httpbody.MaxSize + 1},
		"far over the limit":      {size: 3 * httpbody.MaxSize, want: httpbody.MaxSize, wantRead: httpbody.MaxSize + 1},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			body := strings.Repeat("a", tc.size)
			reader := &countingReader{r: strings.NewReader(body), n: 0}

			got, err := httpbody.Read(reader)

			if tc.size > httpbody.MaxSize {
				require.ErrorIs(t, err, httpbody.ErrTooLarge)
			} else {
				require.NoError(t, err)
			}

			// A failed comparison of the bodies would print up to 1 MiB.
			assert.Len(t, got, tc.want)
			assert.True(t, strings.HasPrefix(body, string(got)), "the bytes differ from the body")
			assert.Equal(t, tc.wantRead, reader.n)
		})
	}
}

// TestReadError verifies that a read error is returned as is, with the bytes
// read before it, cut to the limit when the error comes with the byte past it.
func TestReadError(t *testing.T) {
	t.Parallel()

	// tests lists failing readers with the number of bytes each gives.
	tests := map[string]struct {
		reader io.Reader
		want   int
	}{
		"after a partial body": {
			reader: io.MultiReader(strings.NewReader("partial"), iotest.ErrReader(errRead)),
			want:   len("partial"),
		},
		"with the byte past the limit": {
			// DataErrReader gives the last bytes together with the error.
			reader: iotest.DataErrReader(io.MultiReader(
				strings.NewReader(strings.Repeat("a", httpbody.MaxSize+1)),
				iotest.ErrReader(errRead),
			)),
			want: httpbody.MaxSize,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, err := httpbody.Read(tc.reader)

			require.ErrorIs(t, err, errRead)
			require.NotErrorIs(t, err, httpbody.ErrTooLarge)
			assert.Len(t, got, tc.want)
		})
	}
}

// TestDecodeJSON verifies that a body is decoded up to the limit and that a
// body over the limit fails as too large and as one that could not be read, both
// through a body from [httpbody.Limit] and through a bare reader. A body from
// Limit is closed afterwards without being read further.
func TestDecodeJSON(t *testing.T) {
	t.Parallel()

	const value = `{"name":"shoutrrr"}`

	padded := func(size int) string {
		return value + strings.Repeat(" ", size-len(value))
	}

	tooLong := `{"name":"` + strings.Repeat("a", httpbody.MaxSize) + `"}`

	tests := map[string]struct {
		wantErr  error
		body     string
		want     string
		wantRead int64
		bare     bool
	}{
		"within the limit": {
			wantErr:  nil,
			body:     value,
			want:     "shoutrrr",
			wantRead: int64(len(value)),
			bare:     false,
		},
		"at the limit": {
			wantErr:  nil,
			body:     padded(httpbody.MaxSize),
			want:     "shoutrrr",
			wantRead: httpbody.MaxSize,
			bare:     false,
		},
		"whitespace past the limit": {
			wantErr:  httpbody.ErrTooLarge,
			body:     padded(httpbody.MaxSize + 1),
			want:     "",
			wantRead: httpbody.MaxSize + 1,
			bare:     false,
		},
		"value past the limit": {
			wantErr:  httpbody.ErrTooLarge,
			body:     tooLong,
			want:     "",
			wantRead: httpbody.MaxSize + 1,
			bare:     false,
		},
		"bare reader within the limit": {
			wantErr:  nil,
			body:     value,
			want:     "shoutrrr",
			wantRead: int64(len(value)),
			bare:     true,
		},
		"bare reader past the limit": {
			wantErr:  httpbody.ErrTooLarge,
			body:     tooLong,
			want:     "",
			wantRead: httpbody.MaxSize + 1,
			bare:     true,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			body := &closeRecorder{r: strings.NewReader(tc.body), n: 0, closed: false}

			var reader io.Reader = body

			limited := httpbody.Limit(body, int64(len(tc.body)))
			if !tc.bare {
				reader = limited
			}

			var got named

			err := httpbody.DecodeJSON(reader, &got)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				require.ErrorIs(t, err, httpbody.ErrReadFailed)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tc.want, got.Name)
			}

			assert.Equal(t, tc.wantRead, body.n)

			if !tc.bare {
				require.NoError(t, limited.Close())
				assert.Equal(t, tc.wantRead, body.n)
				assert.True(t, body.closed)
			}
		})
	}
}

// TestDecodeJSONErrors verifies that a body that is not one JSON value fails
// with the decoding error. A JSON body that breaks off fails with
// [httpbody.ErrReadFailed] and the read error. A body that is invalid before it
// breaks off or reaches the limit, or that ends early without a read error, is
// not reported as a failed read.
func TestDecodeJSONErrors(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		reader  io.Reader
		wantErr error
	}{
		"empty body": {
			reader:  strings.NewReader(""),
			wantErr: nil,
		},
		"not JSON": {
			reader:  strings.NewReader("<html>"),
			wantErr: nil,
		},
		"two values": {
			reader:  strings.NewReader(`{"name":"a"} {"name":"b"}`),
			wantErr: nil,
		},
		"JSON that ends early": {
			reader:  strings.NewReader(`{"name":`),
			wantErr: nil,
		},
		"wrong type before a read error": {
			reader:  io.MultiReader(strings.NewReader(`{"name":true,`), iotest.ErrReader(errRead)),
			wantErr: nil,
		},
		"not JSON before a read error": {
			reader:  io.MultiReader(strings.NewReader("<html>"), iotest.ErrReader(errRead)),
			wantErr: nil,
		},
		"not JSON with a read error": {
			reader:  iotest.DataErrReader(io.MultiReader(strings.NewReader("<html>"), iotest.ErrReader(errRead))),
			wantErr: nil,
		},
		"not JSON before the limit": {
			// The string ends just before the limit, so the decoder has read all
			// the limit allows by the time it reaches the invalid x.
			reader:  strings.NewReader(`{"name":"` + strings.Repeat("a", httpbody.MaxSize-30) + `"x` + strings.Repeat(" ", httpbody.MaxSize)),
			wantErr: nil,
		},
		"read error before any byte": {
			reader:  iotest.ErrReader(errRead),
			wantErr: errRead,
		},
		"read error inside the value": {
			reader:  io.MultiReader(strings.NewReader(`{"name":`), iotest.ErrReader(errRead)),
			wantErr: errRead,
		},
		"read error after the value": {
			reader:  io.MultiReader(strings.NewReader(`{"name":"a"}`), iotest.ErrReader(errRead)),
			wantErr: errRead,
		},
		"unexpected end inside the value": {
			reader:  io.MultiReader(strings.NewReader(`{"name":`), iotest.ErrReader(io.ErrUnexpectedEOF)),
			wantErr: io.ErrUnexpectedEOF,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var got named

			err := httpbody.DecodeJSON(tc.reader, &got)

			require.Error(t, err)
			require.NotErrorIs(t, err, httpbody.ErrTooLarge)

			if tc.wantErr == nil {
				require.NotErrorIs(t, err, httpbody.ErrReadFailed)

				return
			}

			require.ErrorIs(t, err, httpbody.ErrReadFailed)
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

// TestDecodeJSONUnneededReply verifies that a JSON object is accepted whether it is whole,
// breaks off or is larger than [httpbody.MaxSize]. A reply that is not a JSON object fails,
// also when it breaks off or is oversized.
func TestDecodeJSONUnneededReply(t *testing.T) {
	t.Parallel()

	// accepted lists the replies that pass.
	accepted := map[string]io.Reader{
		"whole":                      strings.NewReader(`{"name":"a"}`),
		"read error before any byte": iotest.ErrReader(errRead),
		"read error inside":          io.MultiReader(strings.NewReader(`{"name":`), iotest.ErrReader(errRead)),
		"read error after the value": io.MultiReader(strings.NewReader(`{"name":"a"}`), iotest.ErrReader(errRead)),
		"oversized":                  strings.NewReader(`{"name":"` + strings.Repeat("a", httpbody.MaxSize) + `"}`),
	}

	for name, reader := range accepted {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			require.NoError(t, httpbody.DecodeJSON(reader, &httpbody.UnneededReply{}))
		})
	}

	// rejected lists the replies that fail.
	rejected := map[string]io.Reader{
		"empty":                    strings.NewReader(""),
		"page":                     strings.NewReader("<html>"),
		"array":                    strings.NewReader("[]"),
		"JSON that ends early":     strings.NewReader(`{"name":`),
		"page before a read error": io.MultiReader(strings.NewReader("<html>"), iotest.ErrReader(errRead)),
		"oversized page":           strings.NewReader("<html>" + strings.Repeat("a", httpbody.MaxSize)),
		"oversized whitespace":     strings.NewReader(strings.Repeat(" ", httpbody.MaxSize+1)),
	}

	for name, reader := range rejected {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			require.Error(t, httpbody.DecodeJSON(reader, &httpbody.UnneededReply{}))
		})
	}
}

// TestDecodeErrorReply verifies that only an error reply that decodes whole is
// returned. A body in another format gives the zero value without an error, also
// when a part of it did decode. A JSON body that was not read to its end gives the
// zero value with [httpbody.ErrReadFailed].
func TestDecodeErrorReply(t *testing.T) {
	t.Parallel()

	// tests lists bodies with the reply and the error each gives.
	tests := map[string]struct {
		body    io.Reader
		want    named
		wantErr error
	}{
		"error reply": {
			body:    strings.NewReader(`{"name":"refused"}`),
			want:    named{Name: "refused"},
			wantErr: nil,
		},
		"empty body": {
			body:    strings.NewReader(""),
			want:    named{Name: ""},
			wantErr: nil,
		},
		"error page": {
			body:    strings.NewReader("<html>"),
			want:    named{Name: ""},
			wantErr: nil,
		},
		"text after the reply": {
			body:    strings.NewReader(`{"name":"refused"} trailing`),
			want:    named{Name: ""},
			wantErr: nil,
		},
		"error page that breaks off": {
			body:    io.MultiReader(strings.NewReader("<html>"), iotest.ErrReader(errRead)),
			want:    named{Name: ""},
			wantErr: nil,
		},
		"reply that breaks off": {
			body:    io.MultiReader(strings.NewReader(`{"name":"refused"`), iotest.ErrReader(errRead)),
			want:    named{Name: ""},
			wantErr: errRead,
		},
		"reply past the limit": {
			body:    strings.NewReader(`{"name":"` + strings.Repeat("a", httpbody.MaxSize) + `"}`),
			want:    named{Name: ""},
			wantErr: httpbody.ErrTooLarge,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, err := httpbody.DecodeErrorReply[named](tc.body)

			assert.Equal(t, tc.want, got)

			if tc.wantErr == nil {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, httpbody.ErrReadFailed)
			require.ErrorIs(t, err, tc.wantErr)
		})
	}
}

// TestRefusalError verifies that the error names the status, then the reason or the error of
// reading the reply. It wraps the service's error and the read error.
func TestRefusalError(t *testing.T) {
	t.Parallel()

	errRefused := errors.New("refused")

	// tests lists what is known about a refusal with the text of its error.
	tests := map[string]struct {
		readErr error
		reason  string
		want    string
		status  int
	}{
		"status alone":           {status: http.StatusBadGateway, reason: "", readErr: nil, want: "refused: 502 Bad Gateway"},
		"status without a name":  {status: 599, reason: "", readErr: nil, want: "refused: 599"},
		"reason":                 {status: http.StatusForbidden, reason: "invalid token", readErr: nil, want: "refused: 403 Forbidden: invalid token"},
		"reason with formatting": {status: http.StatusForbidden, reason: "100%d", readErr: nil, want: "refused: 403 Forbidden: 100%d"},
		"read error":             {status: http.StatusForbidden, reason: "", readErr: errRead, want: "refused: 403 Forbidden: " + errRead.Error()},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := httpbody.RefusalError(errRefused, tc.status, tc.reason, tc.readErr)

			require.EqualError(t, err, tc.want)
			require.ErrorIs(t, err, errRefused)

			if tc.readErr != nil {
				require.ErrorIs(t, err, tc.readErr)
			}
		})
	}
}

// TestDecodeJSONOversizedWhitespace verifies that a body with only whitespace up
// to the limit is too large but is not reported as a failed read, because it
// does not show that the reply is JSON.
func TestDecodeJSONOversizedWhitespace(t *testing.T) {
	t.Parallel()

	var got named

	err := httpbody.DecodeJSON(strings.NewReader(strings.Repeat(" \t\r\n", httpbody.MaxSize/4)+" <html>"), &got)

	require.ErrorIs(t, err, httpbody.ErrTooLarge)
	require.NotErrorIs(t, err, httpbody.ErrReadFailed)
}

// TestDecodeJSONAllocations verifies that DecodeJSON allocates no more than
// decoding the same body from [httpbody.Limit] directly, so it counts through
// the limited body instead of wrapping it again. It cannot run in parallel,
// since parallel tests would add their allocations to the count. It is skipped
// under the race detector, which drops pooled decoders at random and so
// changes the counts.
func TestDecodeJSONAllocations(t *testing.T) { //nolint:paralleltest // Allocation counts need a quiet process.
	if raceEnabled {
		t.Skip("the race detector changes allocation counts")
	}

	const value = `{"name":"shoutrrr"}`

	reader := strings.NewReader(value)

	var got named

	direct := testing.AllocsPerRun(100, func() {
		reader.Reset(value)

		_ = json.UnmarshalRead(httpbody.Limit(io.NopCloser(reader), int64(len(value))), &got, jsonopts.Default)
	})

	limited := testing.AllocsPerRun(100, func() {
		reader.Reset(value)

		_ = httpbody.DecodeJSON(httpbody.Limit(io.NopCloser(reader), int64(len(value))), &got)
	})

	assert.LessOrEqual(t, limited, direct)
}

package httpbody

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/nicholas-fedor/shoutrrr/internal/jsonopts"
	"github.com/nicholas-fedor/shoutrrr/internal/redact"
)

// limitedBody is a response body that [Limit] caps and whose Close reads it to
// its limit first.
type limitedBody struct {
	// body is the response body.
	body io.ReadCloser
	// left is the number of bytes left to read before the limit. It is 0 once
	// one byte more than [MaxSize] has been read.
	left int64
	// drain is true when Close reads the rest of the body first.
	drain bool
	// done is true once the body has reached its end.
	done bool
	// started is true once a byte other than JSON whitespace has been read.
	started bool
	// failed is true once a read of the body failed, or went past the limit of a
	// started body.
	failed bool
}

// UnneededReply is the target to decode a success reply into when the service does not
// need what it says. [DecodeJSON] then fails only a reply that is not a JSON object, such
// as a page from an intermediate server. It accepts one that breaks off or is larger than
// [MaxSize], because the provider already has the message.
//
// It is only for a provider that reports every refusal by status.
type UnneededReply struct{}

// Limits on reading response bodies.
const (
	// MaxSize is the most of a response body that services read, 1 MiB.
	//
	// It is larger than any response the services expect. The largest are
	// Signal's per-recipient results for a send to a full group and the
	// Telegram generator's batch of updates.
	MaxSize = 1 << 20

	// tooLargeFormat formats the error for a body over a limit, from
	// [ErrTooLarge] and the limit in bytes.
	tooLargeFormat = "%w: more than %d bytes"
)

// Errors from reading response bodies.
var (
	// ErrReadFailed reports a JSON response body that was not read to its end,
	// because the connection dropped, the context ended, or the body is over
	// the read limit. [DecodeJSON] and [DecodeErrorReply] return it. A body that
	// is not JSON, or that holds only whitespace up to the limit, does not give
	// it. Neither does one decoded into an [UnneededReply]. [Read] cannot tell
	// whether the body is JSON, so it returns the plain read error or
	// [ErrTooLarge] instead.
	ErrReadFailed = errors.New("response body could not be read")

	// ErrTooLarge reports a response body larger than the read limit.
	ErrTooLarge = errors.New("response body is too large")
)

// Read reads r until EOF or until it holds more than [MaxSize] bytes.
//
// It reads at most [MaxSize]+1 bytes, so an oversized body is detected without
// buffering it. The bytes read before an error are returned with it, because
// the start of a reply can already tell a caller what the provider answered.
//
// Parameters:
//   - r: the response body.
//
// Returns:
//   - []byte: the body, or its first [MaxSize] bytes when it is larger. It
//     never holds more, also when returned with a read error.
//   - error: an error wrapping [ErrTooLarge] when the body holds more than
//     [MaxSize] bytes, or the read error without any text that net/http quotes
//     from the server.
func Read(r io.Reader) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, MaxSize+1))
	if err != nil {
		// A reader can return its last bytes with the error, so the bytes read
		// can already be one past the limit.
		return body[:min(len(body), MaxSize)], redact.ReadError(err)
	}

	if len(body) > MaxSize {
		return body[:MaxSize], fmt.Errorf(tooLargeFormat, ErrTooLarge, MaxSize)
	}

	return body, nil
}

// Limit returns a response body that reads at most [MaxSize]+1 bytes of body,
// the most any read of a response needs to detect an oversized one. A read past
// them fails with an error wrapping [ErrTooLarge]. The error of a failed read
// leaves out any text that net/http quotes from the server.
//
// Its Close reads what is left of a body whose length the response declares,
// up to [MaxSize], then closes body. The body is then read to its end, which
// lets its connection carry the next request at once, where a body closed
// early leaves the transport to read the rest in the background. A body of
// unknown or larger length is closed without reading on, so a server that
// streams or stalls cannot hold up the send, and the transport reads what it
// can in the background. [http.NoBody], which net/http gives a reply without
// a body, is returned as it is.
//
// Parameters:
//   - body: the response body.
//   - length: the body length the response declares, or -1 when it is unknown.
//
// Returns:
//   - io.ReadCloser: the limited body.
func Limit(body io.ReadCloser, length int64) io.ReadCloser {
	// The body is compared, not the declared length, because a client other
	// than net/http can declare a length of 0 for a body that holds bytes.
	if body == http.NoBody {
		return body
	}

	left := int64(MaxSize) + 1
	drain := length >= 0 && length <= MaxSize

	return &limitedBody{body: body, left: left, drain: drain, done: false, started: false, failed: false}
}

// DecodeJSON decodes one JSON value from a response body into out, with the
// options every service decodes replies with.
//
// It reads at most [MaxSize]+1 bytes, as [Limit] does, and reads to the end of
// a body whose value decodes. A body that [Limit] returned is read without
// another allocation.
//
// Parameters:
//   - body: the response body, preferably as [Limit] returns it.
//   - out: a non-nil pointer to the value to decode into.
//
// Returns:
//   - error: an error wrapping [ErrReadFailed] for a body that was not read to
//     its end, or the decoding error as [redact.JSONError] returns it. The
//     first also wraps [ErrTooLarge] when the body holds more than [MaxSize]
//     bytes, or else the body's read error.
//     A body of only whitespace up to the limit gives [ErrTooLarge] alone.
//     What out received before the end of the read stays in it. An
//     [UnneededReply] never gives [ErrReadFailed].
func DecodeJSON(body io.Reader, out any) error {
	limited, ok := body.(*limitedBody)
	if !ok {
		limited = &limitedBody{body: io.NopCloser(body), left: MaxSize + 1, drain: false, done: false, started: false, failed: false}
	}

	err := json.UnmarshalRead(limited, out, jsonopts.Default)

	if limited.failed && err != nil {
		// A body that is already invalid before it breaks off or reaches the
		// limit, such as an HTML page, is reported as invalid.
		_, invalid := errors.AsType[*jsontext.SyntacticError](err)
		_, mismatched := errors.AsType[*json.SemanticError](err)

		if !invalid && !mismatched {
			if _, unneeded := out.(*UnneededReply); unneeded {
				return nil
			}

			return fmt.Errorf("%w: %w", ErrReadFailed, err)
		}
	}

	return redact.JSONError(err)
}

// DecodeErrorReply decodes the provider's error reply from the body of a
// response whose status is not a success.
//
// Only a reply that decodes whole counts. Any other body, such as the page of a
// proxy, gives the zero value, for which a service shows the HTTP status alone.
// The body is read as [DecodeJSON] reads it.
//
// Parameters:
//   - body: the response body, preferably as [Limit] returns it.
//
// Returns:
//   - T: the reply, or the zero value.
//   - error: an error wrapping [ErrReadFailed] for a JSON body that was not
//     read to its end. A body in another format gives none.
func DecodeErrorReply[T any](body io.Reader) (T, error) {
	var reply, none T

	err := DecodeJSON(body, &reply)

	switch {
	case err == nil:
		return reply, nil
	case errors.Is(err, ErrReadFailed):
		return none, err
	default:
		return none, nil
	}
}

// RefusalError returns the error for a response that refuses a request. It names the
// status, then why the provider refused the request, such as "unexpected status: 403
// Forbidden: invalid token".
//
// Parameters:
//   - refusal: the service's own error for a refused request. It can name the recipient too.
//   - status: the status code of the response.
//   - reason: why the provider refused the request, without credentials. Empty when the
//     reply does not say.
//   - readErr: the error of reading the reply, which takes the place of the reason, or nil.
//
// Returns:
//   - error: an error wrapping refusal, and readErr when there is one.
func RefusalError(refusal error, status int, reason string, readErr error) error {
	switch {
	case readErr != nil:
		return fmt.Errorf("%w: %s: %w", refusal, redact.Status(status), readErr)
	case reason != "":
		return fmt.Errorf("%w: %s: %s", refusal, redact.Status(status), reason)
	default:
		return fmt.Errorf("%w: %s", refusal, redact.Status(status))
	}
}

// Close reads what is left of the limited body when its length is known and
// within the limit, then closes the response body. A body read to its end is
// closed at once.
//
// Returns:
//   - error: the error from closing the response body.
func (b *limitedBody) Close() error {
	if b.drain && !b.done && b.left > 0 {
		_, _ = io.Copy(io.Discard, b) //nolint:errcheck // A failed read only keeps the connection from being reused.
	}

	return b.body.Close() //nolint:wrapcheck // The body's own close error, as from any response body.
}

// Read reads from the body, up to its limit.
//
// Parameters:
//   - buf: the buffer to read into.
//
// Returns:
//   - int: the number of bytes read.
//   - error: [io.EOF] at the end of the body, an error wrapping [ErrTooLarge]
//     once one byte more than [MaxSize] has been read, or the body's read
//     error after [redact.ReadError].
func (b *limitedBody) Read(buf []byte) (int, error) {
	if b.left <= 0 {
		// Whitespace alone does not show that the body is JSON, so an
		// intermediate server may have sent it.
		b.failed = b.started

		return 0, fmt.Errorf(tooLargeFormat, ErrTooLarge, MaxSize)
	}

	if b.done {
		return 0, io.EOF
	}

	if int64(len(buf)) > b.left {
		buf = buf[:b.left]
	}

	read, err := b.body.Read(buf)
	b.left -= int64(read)

	if !b.started {
		b.started = len(bytes.TrimLeft(buf[:read], " \t\r\n")) > 0
	}

	switch {
	case err == nil:
	case errors.Is(err, io.EOF):
		b.done = true
	default:
		b.failed = true
		err = redact.ReadError(err)
	}

	return read, err
}

package redact

import (
	"errors"
	"net/url"
	"regexp"
)

// redactedError is an error whose message has had its URLs or its quoted text
// redacted.
//
// It does not unwrap to the original error, whose message still carries them.
// errors.Is still matches the original's chain, and Timeout and Temporary report
// the original's classification.
type redactedError struct {
	// err is the original cause.
	err error
	// msg is the cause's redacted message.
	msg string
}

// Placeholder replaces a URL that cannot be reduced to its scheme and host.
const Placeholder = "[redacted]"

// ErrInvalidURL replaces the detail of a URL parse error, which can quote the URL.
var ErrInvalidURL = errors.New("invalid URL")

// Patterns for the text that error messages can quote.
var (
	// urlPattern matches an absolute URL in free text.
	urlPattern = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\s"'\\]+`)
	// quotedPatterns match the values that net/http and net/url quote in parse
	// errors, which can be relative URLs or URL fragments. Each is replaced with
	// its label and a quoted [Placeholder].
	quotedPatterns = []struct {
		pattern *regexp.Regexp
		label   string
	}{
		{regexp.MustCompile(`Location header "(?:[^"\\]|\\.)*"`), "Location header"},
		{regexp.MustCompile(`parse "(?:[^"\\]|\\.)*"`), "parse"},
		{regexp.MustCompile(`invalid port "(?:[^"\\]|\\.)*"`), "invalid port"},
	}
	// quotedText matches a string as the %q verb writes it.
	quotedText = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)
)

// RequestURL reduces rawURL to its scheme and host, dropping userinfo, path, query
// and fragment, which can carry credentials.
//
// Parameters:
//   - rawURL: the URL to redact.
//
// Returns:
//   - string: "scheme://host", with any percent escapes in the host, such as an
//     IPv6 zone, kept escaped so the result parses, or [Placeholder] when
//     rawURL has no parsable host.
func RequestURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return Placeholder
	}

	// The URL type escapes the host that url.Parse decoded.
	return (&url.URL{Scheme: parsed.Scheme, Host: parsed.Host}).String()
}

// URLError redacts the URL in a *url.Error, such as the errors returned by
// [http.Client.Do] and [url.Parse].
//
// The operation is kept, and the underlying error stays matchable with errors.Is
// and keeps its Timeout and Temporary classification. Parse errors also replace
// the underlying error with [ErrInvalidURL], because net/url quotes parts of the
// URL in them. An outermost *url.Error is rebuilt. Any other error, such as one
// from a custom HTTP client, has the URLs in its message redacted instead.
//
// Parameters:
//   - err: the error to redact, which may be nil.
//
// Returns:
//   - error: the redacted error, or err when it quotes no URL.
func URLError(err error) error {
	urlErr, ok := err.(*url.Error) //nolint:errorlint // Only an outermost *url.Error can be rebuilt.
	if !ok {
		return redactCause(err)
	}

	if urlErr.Op == "parse" {
		return &url.Error{Op: urlErr.Op, URL: Placeholder, Err: ErrInvalidURL}
	}

	return &url.Error{Op: urlErr.Op, URL: RequestURL(urlErr.URL), Err: redactCause(urlErr.Err)}
}

// ReadError redacts the text a server sent from the error of reading its
// response body.
//
// net/http quotes a malformed trailer in that error. It also quotes the data an
// HTTP/2 server sends when it closes the connection. Either can repeat a
// credential from the request. Each quoted string is replaced with a quoted
// [Placeholder]. The original error stays matchable with errors.Is and keeps its
// Timeout and Temporary classification.
//
// Parameters:
//   - err: the read error, which may be nil.
//
// Returns:
//   - error: the redacted error, or err when it quotes nothing.
func ReadError(err error) error {
	if err == nil {
		return nil
	}

	msg := err.Error()

	redacted := quotedText.ReplaceAllLiteralString(msg, `"`+Placeholder+`"`)
	if redacted == msg {
		return err
	}

	return &redactedError{err: err, msg: redacted}
}

// redactCause redacts the URLs quoted in an error message, such as both copies of
// the Location header that net/http quotes for a malformed redirect.
//
// Parameters:
//   - cause: the error to redact, which may be nil.
//
// Returns:
//   - error: cause itself when its message quotes no URL, otherwise a
//     *redactedError with the redacted message.
func redactCause(cause error) error {
	if cause == nil {
		return nil
	}

	msg := cause.Error()

	redacted := msg
	for _, quoted := range quotedPatterns {
		redacted = quoted.pattern.ReplaceAllLiteralString(redacted, quoted.label+` "`+Placeholder+`"`)
	}

	redacted = urlPattern.ReplaceAllStringFunc(redacted, RequestURL)

	if redacted == msg {
		return cause
	}

	return &redactedError{err: cause, msg: redacted}
}

// Error returns the redacted message.
//
// Returns:
//   - string: the cause's message after redaction.
func (e *redactedError) Error() string {
	return e.msg
}

// Is reports whether the original error's chain matches target, so sentinel errors
// such as context.DeadlineExceeded remain matchable without exposing the original.
//
// Parameters:
//   - target: the error to match.
//
// Returns:
//   - bool: true when the original error's chain contains target.
func (e *redactedError) Is(target error) bool {
	return errors.Is(e.err, target)
}

// Temporary reports whether the original cause, or any error it wraps, is
// temporary, so that url.Error.Temporary keeps working on redacted errors.
//
// Returns:
//   - bool: true when the cause chain reports a temporary failure.
func (e *redactedError) Temporary() bool {
	var temporary interface{ Temporary() bool }

	return errors.As(e.err, &temporary) && temporary.Temporary()
}

// Timeout reports whether the original cause, or any error it wraps, is a timeout,
// so that url.Error.Timeout keeps working on redacted errors.
//
// Returns:
//   - bool: true when the cause chain reports a timeout.
func (e *redactedError) Timeout() bool {
	var timeout interface{ Timeout() bool }

	return errors.As(e.err, &timeout) && timeout.Timeout()
}

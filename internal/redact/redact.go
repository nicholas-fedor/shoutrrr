package redact

import (
	"cmp"
	"encoding/base64"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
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

// minURLSecret is the length from which the password or a part of the query of a URL
// is taken for a credential.
const minURLSecret = 6

// ErrInvalidURL replaces the detail of a URL parse error, which can quote the URL.
var ErrInvalidURL = errors.New("invalid URL")

// Patterns for the text that error messages can quote.
var (
	// urlPattern matches an absolute URL in free text.
	urlPattern = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\s"'\\]+`)
	// unsafeQuotes lists texts after which net/http and net/url quote a URL or
	// the text of a server.
	unsafeQuotes = [...]string{
		// A URL that could not be parsed, or a part of it.
		`Location header "`,
		`parse "`,
		`invalid port "`,
		`invalid host: ParseAddr("`,
		// A reply that could not be read.
		"HTTP/1.x transport connection broken: ",
		"stream error: ",
		"server sent GOAWAY",
		// The same reports without the texts above, as in the errors for a
		// proxy's reply to CONNECT.
		"malformed HTTP ",
		"malformed MIME ",
		"bad Content-Length ",
		"multiple Content-Length headers",
		"unsupported transfer encoding",
		"too many transfer encodings",
	}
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
// net/http also quotes the text of a reply it cannot parse, such as a malformed
// header line. A server can repeat a credential from the request there. Everything
// from the first quote of such a report to the last quote of the message is
// replaced with [Placeholder]. Other quoted text is kept, such as an invalid
// request method.
//
// Parameters:
//   - err: the error to redact, which may be nil.
//
// Returns:
//   - error: the redacted error, or err when there is nothing to redact.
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
// credential from the request. Everything between the first quote and the last is
// replaced with [Placeholder]. The original error stays matchable with errors.Is
// and keeps its Timeout and Temporary classification.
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

	redacted := redactQuoted(msg)
	if redacted == msg {
		return err
	}

	return &redactedError{err: err, msg: redacted}
}

// Secrets removes the credentials of a request from text that a server sent, such as
// an OAuth2 provider's error description.
//
// A URL that holds one of them, percent-encoded or not, is reduced to its scheme
// and host. So is a URL whose escapes cannot be decoded. Elsewhere a credential is
// replaced with [Placeholder], whether it is plain or encoded as form data. Other
// text is kept, including any other URL.
//
// The request URL's own credentials are its path, password and query. The password
// is also matched as net/http sends it in the Authorization header. The path is
// matched together with the host, whose letter case does not matter. Parts of the
// query and a password that are shorter than 6 characters are kept, because other
// text can hold them by chance. A version number is one example.
//
// Parameters:
//   - text: the text to redact.
//   - requestURL: the URL the request was sent to.
//   - secrets: the other credentials the request carried. Empty ones are ignored.
//
// Returns:
//   - string: the redacted text.
func Secrets(text, requestURL string, secrets ...string) string {
	secrets = slices.DeleteFunc(slices.Clone(secrets), func(secret string) bool { return secret == "" })

	// The request URL is matched without its scheme, because a server behind a TLS
	// proxy names itself with http.
	var host, path string

	if sent, err := url.Parse(requestURL); err == nil {
		secrets = append(secrets, urlSecrets(sent)...)

		// Without a path, the host alone would match every help link on that host.
		if strings.Trim(sent.Path, "/") != "" {
			host, path = sent.Host, sent.Path
			secrets = append(secrets, host+path)
		}
	}

	text = urlPattern.ReplaceAllStringFunc(text, func(rawURL string) string {
		decoded, err := url.PathUnescape(rawURL)
		holds := func(secret string) bool { return strings.Contains(decoded, secret) }

		if err != nil || slices.ContainsFunc(secrets, holds) || len(addresses(decoded, host, path)) > 0 {
			return RequestURL(rawURL)
		}

		return rawURL
	})

	// A credential can start with another one. The longer one must match first.
	secrets = append(secrets, addresses(text, host, path)...)
	slices.SortFunc(secrets, func(a, b string) int { return cmp.Compare(len(b), len(a)) })

	replacements := make([]string, 0, 4*len(secrets)) //nolint:mnd // Two pairs for each secret.
	for _, secret := range secrets {
		replacements = append(replacements, secret, Placeholder, url.QueryEscape(secret), Placeholder)
	}

	return strings.NewReplacer(replacements...).Replace(text)
}

// addresses finds a host and path in text. The host matches in any letter case. The
// path must match exactly.
//
// Parameters:
//   - text: the text to search.
//   - host: the host.
//   - path: the path that follows the host. An empty one finds nothing.
//
// Returns:
//   - []string: each host and path as text spells it.
func addresses(text, host, path string) []string {
	if path == "" {
		return nil
	}

	var found []string

	for from := 0; ; from++ {
		next := strings.Index(text[from:], path)
		if next < 0 {
			return found
		}

		from += next

		start := from - len(host)
		if start >= 0 && strings.EqualFold(text[start:from], host) {
			found = append(found, text[start:from+len(path)])
		}
	}
}

// urlSecrets returns the password and the query of a URL, which can be credentials.
//
// Parameters:
//   - sent: the URL.
//
// Returns:
//   - []string: the password, the Basic credentials with it, the whole query and each
//     query value, except for those shorter than 6 characters.
func urlSecrets(sent *url.URL) []string {
	password, _ := sent.User.Password()
	basic := base64.StdEncoding.EncodeToString([]byte(sent.User.Username() + ":" + password))
	parts := []string{password, basic, sent.RawQuery}

	for _, values := range sent.Query() {
		parts = append(parts, values...)
	}

	return slices.DeleteFunc(parts, func(part string) bool { return len(part) < minURLSecret })
}

// redactCause redacts the URLs quoted in an error message, such as both copies of
// the Location header that net/http quotes for a malformed redirect. It also
// redacts the text that net/http quotes from a reply it cannot parse.
//
// Parameters:
//   - cause: the error to redact, which may be nil.
//
// Returns:
//   - error: cause itself when its message holds nothing to redact, otherwise
//     a *redactedError with the redacted message.
func redactCause(cause error) error {
	if cause == nil {
		return nil
	}

	msg := cause.Error()
	redacted := msg

	// Most causes, such as a timeout or a refused connection, hold neither a
	// quoted string nor a URL.
	if strings.Contains(msg, `"`) {
		// from is where the first of the unsafe quotes can start in msg.
		from := len(msg)

		for _, text := range unsafeQuotes {
			if start := strings.Index(msg, text); start >= 0 {
				from = min(from, start)
			}
		}

		redacted = msg[:from] + redactQuoted(msg[from:])
	}

	if strings.Contains(redacted, "://") {
		redacted = urlPattern.ReplaceAllStringFunc(redacted, RequestURL)
	}

	if redacted == msg {
		return cause
	}

	return &redactedError{err: cause, msg: redacted}
}

// redactQuoted replaces everything between the first quote in text and the last.
// The quotes between them are not paired, because a message can nest them or hold
// one that stands alone. Pairing them could then mistake a quoted credential for
// the text between two quoted strings and keep it.
//
// Parameters:
//   - text: the text to redact.
//
// Returns:
//   - string: text with [Placeholder] between those quotes, or text itself when
//     it holds fewer than two.
func redactQuoted(text string) string {
	first, last := strings.IndexByte(text, '"'), strings.LastIndexByte(text, '"')
	if first == last {
		return text
	}

	return text[:first+1] + Placeholder + text[last:]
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

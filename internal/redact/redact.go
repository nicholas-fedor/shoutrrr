package redact

import (
	"cmp"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nicholas-fedor/shoutrrr/internal/msgtext"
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

// wrappedJSONError stands for an error that wraps a JSON error. It shows only the
// JSON error without its names and values.
type wrappedJSONError struct {
	// redactedError matches the original error with errors.Is.
	*redactedError

	// clean is the JSON error without names and values, for errors.As.
	clean error
}

// replacement is one spelling of a credential.
type replacement struct {
	// form is the spelling.
	form string
	// shown is the text that replaces it.
	shown string
}

// Placeholder replaces a URL that cannot be reduced to its scheme and host.
const Placeholder = "[redacted]"

// quotes holds the characters that error messages put around the text of a server. The
// JSON decoder puts some text in backticks.
const quotes = "\"`"

// Limits on the text of a server.
const (
	// minQuerySecret is the length from which a part of a request's query is taken
	// for a credential.
	minQuerySecret = 6
	// maxServerText is the most characters of a server's text that is shown. The
	// longest texts that providers document are about 350 characters, such as
	// Microsoft's OAuth2 error descriptions.
	maxServerText = 500
)

// ErrInvalidURL replaces the detail of a URL parse error, which can quote the URL.
var ErrInvalidURL = errors.New("invalid URL")

// Patterns for the text that error messages can quote.
var (
	// urlPattern matches an absolute URL in free text.
	urlPattern = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\s"'\\]+`)
	// escapePattern matches a percent escape.
	escapePattern = regexp.MustCompile(`%[0-9A-Fa-f]{2}`)
	// tokenPattern matches the number in the error of converting a JSON token, such
	// as "jsontext.Token(1e999).Float error". The number has no quotes around it.
	tokenPattern = regexp.MustCompile(`jsontext\.Token\([^)]*\)`)
	// numberPattern matches the number that encoding/json shows without quotes when it
	// does not fit a Go type, such as "json: cannot unmarshal number 1e999 into".
	numberPattern = regexp.MustCompile(`(json: cannot unmarshal number )\S+( into )`)
	// googlePattern matches the text before a reply that the Google packages of
	// golang.org/x/oauth2 put at the end of an error. The group is what can be shown. It
	// also matches the text before the output of a credential program that they could
	// not read, which can hold a token.
	googlePattern = regexp.MustCompile(
		`(oauth2/google(?:/externalaccount)?: status code \d+|oauth2/google/externalaccount: unable to (?:retrieve AWS|parse) [A-Za-z ]+|downscope: unable to exchange token; \d+)(?:: | - |\. |\nResponse: )`,
	)
	// unsafeQuotes lists texts after which net/http, net/url and golang.org/x/oauth2
	// quote a URL or the text of a server.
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
		// A reply to a token request that could not be decoded.
		"oauth2: cannot parse json: ",
		"oauth2: cannot parse response: ",
		"oauth2: error decoding JWT token: ",
		"oauth2: cannot fetch token: invalid ",
		"oauth2: cannot fetch token: json: ",
		`oauth2: cannot fetch token: parsing time "`,
		"oauth2/google: failed to unmarshal ",
		"oauth2/google: invalid token JSON ",
		"oauth2/google: unable to parse ",
		"oauth2/google/externalaccount: failed to unmarshal ",
		"downscope: unable to unmarshal ",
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
// A client that gets its own OAuth2 token can fail with the provider's whole reply to
// the token request, which can repeat the client's credentials. The error then shows
// only the HTTP status of that reply. An OAuth2 error code and its description are kept.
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

// JSONError removes what a server sent from the error of decoding its JSON.
//
// The decoder names the members around a fault and can show the value that did not
// fit. A server can put a credential of the request in either. The kind of fault, its
// byte offset and the Go type stay, and so do the JSON error types for errors.As.
//
// A type that decodes itself must quote what it shows of the JSON in its errors. Other
// text of its errors is kept.
//
// Parameters:
//   - err: the decoding error, which may be nil.
//
// Returns:
//   - error: a copy of the JSON error without names and values. An error that wraps
//     a JSON error gets the message of that copy and still matches with errors.Is.
//     Any other error is returned as [ReadError] gives it.
func JSONError(err error) error {
	if semantic, ok := errors.AsType[*json.SemanticError](err); ok {
		clean := *semantic
		clean.JSONPointer = ""
		clean.JSONValue = nil
		clean.Err = JSONError(semantic.Err)

		return keepWrapped(err, semantic, &clean)
	}

	if syntactic, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
		clean := *syntactic
		clean.JSONPointer = ""
		clean.Err = ReadError(syntactic.Err)

		// The message of this error always ends with the repeated name.
		if errors.Is(clean.Err, jsontext.ErrDuplicateName) {
			clean.JSONPointer = "/" + Placeholder
		}

		return keepWrapped(err, syntactic, &clean)
	}

	return ReadError(err)
}

// ReadError redacts the text a server sent from the error of reading its
// response body.
//
// net/http quotes a malformed trailer in that error. It also quotes the data an
// HTTP/2 server sends when it closes the connection. Either can repeat a
// credential from the request. Everything between the first double quote or backtick
// and the last is replaced with [Placeholder]. So is a number that the JSON package
// could not convert, which it shows without quotes. The original error stays matchable
// with errors.Is and keeps its Timeout and Temporary classification.
//
// Parameters:
//   - err: the read error, which may be nil.
//
// Returns:
//   - error: the redacted error, or err when there is nothing to redact.
func ReadError(err error) error {
	if err == nil {
		return nil
	}

	msg := err.Error()

	redacted := tokenPattern.ReplaceAllLiteralString(redactQuoted(msg), "jsontext.Token("+Placeholder+")")
	if redacted == msg {
		return err
	}

	return &redactedError{err: err, msg: redacted}
}

// Status writes an HTTP status for an error, such as "404 Not Found". The phrase is
// Go's own, because a server can put anything in the one it sends, such as the path of
// the request.
//
// Parameters:
//   - code: the status code.
//
// Returns:
//   - string: the code and its phrase, or the code alone when it has no standard
//     phrase.
func Status(code int) string {
	return strings.TrimSpace(strconv.Itoa(code) + " " + http.StatusText(code))
}

// ServerText prepares text that a server sent for an error or a log record, such as
// the message in a provider's error reply. It removes the credentials of the request,
// puts the text on one line and cuts it to 500 characters. Each run of white space,
// unprintable characters and invalid bytes becomes one space. A text that is cut ends
// with " [...]".
//
// Give it only text from a reply in the provider's own format. An error page can
// repeat the request in ways that no list of credentials covers.
//
// The credentials in the request's URL and Authorization header are known. A
// credential that was sent anywhere else must be passed, such as a token in the path,
// in another header or in the body.
//
// A URL that holds a credential, percent-encoded up to twice or not at all, is reduced
// to its scheme and host. So is a URL whose escapes cannot be decoded. A URL with a
// credential before its path is replaced with [Placeholder]. So is a credential
// elsewhere, whether it is plain or encoded as form data, as a part of a path or in
// JSON. The letter case of an escape does not matter. Neither does the kind or amount of
// white space inside a credential. Other text is kept, including any other URL.
//
// The path of the request URL is replaced only after the host, whose letter case does
// not matter. The host itself stays, except when a credential is a part of it.
//
// A part of the request's query is kept when it is shorter than 6 characters, because
// it can be an ordinary value such as a version number. Pass a credential in the query
// that can be that short. Every other credential is removed at any length.
//
// Parameters:
//   - text: the text to prepare.
//   - req: the request that the server answered, or nil when only the passed credentials
//     apply, such as for a mail server.
//   - secrets: the other credentials the request carried. Empty ones are ignored.
//
// Returns:
//   - string: the text, which is empty when nothing printable is left.
func ServerText(text string, req *http.Request, secrets ...string) string {
	// The spellings of a credential are put on one line too, so it matches whatever white
	// space the text has at its spaces.
	text = oneLine(text)
	if text == "" {
		return ""
	}

	// An empty request holds no credentials and no address.
	if req == nil {
		req = &http.Request{URL: &url.URL{}}
	}

	secrets = slices.DeleteFunc(slices.Concat(secrets, requestSecrets(req)), func(secret string) bool { return secret == "" })

	// The host of an address stays, because it tells which server the text is about.
	// It goes when a credential is a part of it, such as a password that repeats the
	// server's name.
	hostIsSafe := !slices.ContainsFunc(secrets, func(secret string) bool {
		line := oneLine(secret)

		return line != "" && strings.Contains(strings.ToLower(req.URL.Host), strings.ToLower(line))
	})

	// The request URL is matched without its scheme, because a server behind a TLS
	// proxy names itself with http.
	var host, path string

	// Without a path, the host alone would match every help link on that host.
	if line := oneLine(req.URL.Path); strings.Trim(line, "/") != "" {
		host, path = req.URL.Host, line
		// The text can hold the path with escapes, which keep each space.
		secrets = append(secrets, host+req.URL.Path)
		secrets = append(secrets, addresses(text, host, path)...)
	}

	// The same credential can be listed twice, such as an address that the text repeats.
	slices.Sort(secrets)
	secrets = slices.Compact(secrets)

	var replacements []replacement

	for _, secret := range secrets {
		shown := Placeholder

		if name, found := strings.CutSuffix(oneLine(secret), path); found && path != "" && hostIsSafe && strings.EqualFold(name, host) {
			shown = name + "/" + Placeholder
		}

		quoted, _ := jsontext.AppendQuote(nil, secret) //nolint:errcheck // Invalid UTF-8 is replaced, as in a request's JSON.
		replacements = append(replacements, replacement{secret, shown}, replacement{string(quoted[1 : len(quoted)-1]), shown})

		// Some servers write their escapes in lower case.
		for _, escaped := range []string{url.QueryEscape(secret), url.PathEscape(secret)} {
			replacements = append(replacements, replacement{escaped, shown}, replacement{escapePattern.ReplaceAllStringFunc(escaped, strings.ToLower), shown})
		}
	}

	replacer := newReplacer(replacements)
	replace := func(text string) string {
		text = replacer.Replace(text)

		// Escapes in both letter cases match once all of them are in upper case. That
		// comes second, because a percent sign right before a credential can look
		// like the start of an escape.
		if upper := escapePattern.ReplaceAllStringFunc(text, strings.ToUpper); upper != text {
			if replaced := replacer.Replace(upper); replaced != upper {
				return replaced
			}
		}

		return text
	}

	text = replace(text)

	// The credentials are replaced first, because one can run into the scheme or the
	// host of a URL. Most messages hold no URL, and searching for the pattern costs
	// more than the rest of the function.
	if strings.Contains(text, "://") {
		text = urlPattern.ReplaceAllStringFunc(text, func(rawURL string) string {
			decoded, err := url.PathUnescape(rawURL)
			decoded = oneLine(decoded)

			// A URL inside the query of another one is escaped twice, so the
			// decoded text can still hold a credential in its encoded form.
			if err != nil || strings.Contains(rawURL, Placeholder) || replace(decoded) != decoded || len(addresses(decoded, host, path)) > 0 {
				return RequestURL(rawURL)
			}

			return rawURL
		})
	}

	// The text is cut last, because a credential that is cut would not match.
	return msgtext.Ellipsis(text, maxServerText)
}

// WithMessage gives an error another message, such as the original one without a
// credential that a server repeated in it.
//
// The original error stays matchable with errors.Is and keeps its Timeout and Temporary
// classification. errors.As does not find it, because it still holds the text.
//
// Parameters:
//   - err: the original error.
//   - msg: the message.
//
// Returns:
//   - error: the error with that message.
func WithMessage(err error, msg string) error {
	return &redactedError{err: err, msg: msg}
}

// keepWrapped keeps the errors that wrap a JSON error matchable, such as the
// sentinel of a type that decodes itself.
//
// Parameters:
//   - err: the error that is or wraps the JSON error.
//   - found: the JSON error in err.
//   - clean: the copy of found without names and values.
//
// Returns:
//   - error: clean when err is the JSON error itself, otherwise an error with
//     clean's message that matches what err matches.
func keepWrapped(err, found, clean error) error {
	if err == found { //nolint:err113,errorlint // Only the JSON error itself has nothing around it.
		return clean
	}

	return &wrappedJSONError{redactedError: &redactedError{err: err, msg: clean.Error()}, clean: clean}
}

// newReplacer makes a replacer for the spellings of credentials in a text on one line.
// The longest spelling matches first, because a shorter one can be the start of it.
//
// Parameters:
//   - replacements: the spellings.
//
// Returns:
//   - *strings.Replacer: the replacer.
func newReplacer(replacements []replacement) *strings.Replacer {
	for i := range replacements {
		replacements[i].form = oneLine(replacements[i].form)
	}

	slices.SortStableFunc(replacements, func(a, b replacement) int { return cmp.Compare(len(b.form), len(a.form)) })

	pairs := make([]string, 0, 2*len(replacements)) //nolint:mnd // The replacer takes pairs.

	for _, spelling := range replacements {
		// A credential of white space alone can only be found with escapes.
		if spelling.form != "" {
			pairs = append(pairs, spelling.form, spelling.shown)
		}
	}

	return strings.NewReplacer(pairs...)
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

// requestSecrets returns the credentials in the URL and the Authorization header of a
// request.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - []string: the credentials after the scheme of the Authorization header, the
//     password of either place and the URL's Basic credentials. One that the request
//     lacks can be empty. The whole query and each query value follow, except for those
//     shorter than 6 characters.
func requestSecrets(req *http.Request) []string {
	_, credentials, _ := strings.Cut(req.Header.Get("Authorization"), " ")
	_, headerPassword, _ := req.BasicAuth()
	secrets := []string{credentials, headerPassword}

	// net/http sends the user information of a URL as Basic credentials.
	if user := req.URL.User; user != nil {
		password, _ := user.Password()
		secrets = append(secrets, password, base64.StdEncoding.EncodeToString([]byte(user.Username()+":"+password)))
	}

	parts := []string{req.URL.RawQuery}
	for _, values := range req.URL.Query() {
		parts = append(parts, values...)
	}

	parts = slices.DeleteFunc(parts, func(part string) bool { return len(part) < minQuerySecret })

	return append(secrets, parts...)
}

// oneLine puts text on one line. Each run of spaces, unprintable characters and invalid
// bytes becomes one space. So does U+FFFD, which stands for an invalid byte. A run at
// either end is left out.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - string: the line, which is empty when nothing printable is left.
func oneLine(text string) string {
	var line strings.Builder

	spaced := false

	for _, char := range text {
		if char == ' ' || char == utf8.RuneError || !unicode.IsPrint(char) {
			spaced = line.Len() > 0

			continue
		}

		if spaced {
			line.WriteByte(' ')

			spaced = false
		}

		line.WriteRune(char)
	}

	return line.String()
}

// redactCause redacts the URLs quoted in an error message, such as both copies of
// the Location header that net/http quotes for a malformed redirect. It also
// redacts the text that net/http quotes from a reply it cannot parse, and the reply
// that golang.org/x/oauth2 adds to the error of a token request. A number that
// encoding/json could not convert is redacted too.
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
	redacted, tokenError := redactTokenRefusal(msg)

	// Most causes, such as a timeout or a refused connection, hold neither a
	// quoted string nor a URL.
	if strings.ContainsAny(redacted, quotes) {
		// from is where the first of the unsafe quotes can start in the message.
		from := len(redacted)

		for _, text := range unsafeQuotes {
			if start := strings.Index(redacted, text); start >= 0 {
				from = min(from, start)
			}
		}

		unsafe := redacted[from:]

		// The quoted text of a server can repeat a token error, so the cut can remove
		// the closing quote. The text after the last quote is safe only when it is
		// nothing but the token error.
		if first := strings.IndexAny(unsafe, quotes); first >= 0 && tokenError != "" {
			if tail := unsafe[strings.LastIndexAny(unsafe, quotes)+1:]; tail != ": "+tokenError {
				unsafe += unsafe[first : first+1]
			}
		}

		redacted = redacted[:from] + redactQuoted(unsafe)
	}

	if strings.Contains(redacted, "json: cannot unmarshal number ") {
		redacted = numberPattern.ReplaceAllString(redacted, "${1}"+Placeholder+"${2}")
	}

	if strings.Contains(redacted, "://") {
		redacted = urlPattern.ReplaceAllStringFunc(redacted, RequestURL)
	}

	if redacted == msg {
		return cause
	}

	return &redactedError{err: cause, msg: redacted}
}

// redactTokenRefusal cuts the reply from the error of a refused OAuth2 token request.
// Only its status code stays, with Go's own phrase. An error of the library's Google
// packages keeps all of its text before the reply. That includes the error of a
// credential program, whose output is cut. Nothing after the reply is kept, because its
// end cannot be found.
//
// Parameters:
//   - text: the message to redact.
//
// Returns:
//   - shown: the message without the reply, or text itself when it holds none.
//   - tokenError: the error that the reply belonged to, which ends the shown message. It
//     is empty when the message holds no reply.
func redactTokenRefusal(text string) (shown, tokenError string) { //nolint:nonamedreturns // Same-type returns need names.
	const refusal = "oauth2: cannot fetch token"

	// The texts are matched, because a check of the error's type would make every HTTP
	// service depend on golang.org/x/oauth2.
	before, reply, _ := strings.Cut(text, refusal+": ")

	if status, _, found := strings.Cut(reply, "\nResponse: "); found {
		tokenError = refusal

		// A custom transport can give a reply whose status text has no code.
		digits, _, _ := strings.Cut(status, " ")
		if code, err := strconv.Atoi(digits); err == nil && len(digits) == len("200") {
			tokenError += ": " + Status(code)
		}

		text = before + tokenError
	}

	// A reply can repeat the text of either kind of error. The reply to a refused request
	// is already cut here, so a Google error is found only when it starts before that reply.
	if strings.Contains(text, "oauth2/google") || strings.Contains(text, "downscope: ") {
		if match := googlePattern.FindStringSubmatchIndex(text); match != nil {
			return text[:match[3]], text[match[2]:match[3]]
		}
	}

	return text, tokenError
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
	first, last := strings.IndexAny(text, quotes), strings.LastIndexAny(text, quotes)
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

// Unwrap returns the JSON error without names and values.
//
// Returns:
//   - error: the JSON error.
func (e *wrappedJSONError) Unwrap() error {
	return e.clean
}

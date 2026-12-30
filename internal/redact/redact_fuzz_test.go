package redact

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/internal/jsonopts"
)

// errFuzzCause is the sentinel that the causes built by FuzzURLError wrap.
var errFuzzCause = errors.New("fuzz cause")

// FuzzRequestURL checks that a redacted request URL is either [Placeholder] or
// parses back to the input's scheme and host alone, with no userinfo, path,
// query, or fragment. The seed corpus covers credentials in the userinfo,
// path, query, and fragment, ports, IPv6 hosts, relative and opaque URLs, and
// malformed escapes.
func FuzzRequestURL(f *testing.F) {
	for _, seed := range []string{
		"",
		"https://user:" + testSecret + "@example.com/path?token=" + testSecret + "#frag",
		"https://api.telegram.org/bot" + testSecret + "/sendMessage",
		"http://[::1]:8080/" + testSecret,
		"mailto:" + testSecret + "@example.com",
		"/relative/" + testSecret,
		"https://example.com/%zz",
		"https://example.com:notaport/",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, rawURL string) {
		got := RequestURL(rawURL)
		if got == Placeholder {
			return
		}

		want, err := url.Parse(rawURL)
		require.NoError(t, err, "RequestURL(%q) = %q for a URL that does not parse", rawURL, got)

		parsed, err := url.Parse(got)
		require.NoError(t, err, "RequestURL(%q) = %q does not parse", rawURL, got)
		assert.Equal(t, want.Scheme, parsed.Scheme)
		assert.Equal(t, want.Host, parsed.Host)
		assert.Nil(t, parsed.User)
		assert.Empty(t, parsed.Opaque)
		assert.Empty(t, parsed.Path)
		assert.Empty(t, parsed.RawQuery)
		assert.Empty(t, parsed.Fragment)
	})
}

// FuzzURLError checks that redaction removes a password quoted in a *url.Error
// or in any other error's message, wherever the URL sits in the text, that every
// URL left in the message is already reduced to its scheme and host, and that the
// redacted error keeps its operation, carries the reduced URL, or [Placeholder]
// for a parse error, and still matches its cause with errors.Is.
// The URL's password is a fixed secret, and the fuzzer varies the operation, the
// host, the path and query after it, and the text around the URL, skipping
// inputs that repeat the secret anywhere else. The seed corpus covers request
// and parse operations, quoted and unquoted URLs, the Location header and parse
// messages that net/http and net/url quote, and a refused OAuth2 token request.
func FuzzURLError(f *testing.F) {
	for _, seed := range []struct {
		op, host, rest, prefix, suffix string
	}{
		{"Post", "example.com", "/hook?token=abc", "", ""},
		{"Get", "api.telegram.org", "/bot123/getMe", "dial tcp: lookup ", ": no such host"},
		{"parse", "example.com", "/%zz", `parse "`, `": invalid URL escape "%zz"`},
		{"Get", "example.com:8080", "/a b", `Location header "`, `"`},
		{"Get", "[::1]", "", "invalid port ", ""},
		{"Put", "", "/path", "'", "'"},
		{"Post", "example.com", "/token", "oauth2: cannot fetch token: 502 Bad Gateway\nResponse: ", ""},
	} {
		f.Add(seed.op, seed.host, seed.rest, seed.prefix, seed.suffix)
	}

	f.Fuzz(func(t *testing.T, op, host, rest, prefix, suffix string) {
		rawURL := "https://user:" + testSecret + "@" + host + rest

		// Redaction keeps the operation, the host, and text outside URLs, so the
		// secret may appear only as the password.
		if strings.Contains(op, testSecret) || strings.Count(prefix+rawURL+suffix, testSecret) != 1 {
			t.Skip()
		}

		cause := fmt.Errorf("%s%s%s: %w", prefix, rawURL, suffix, errFuzzCause)

		redacted := URLError(&url.Error{Op: op, URL: rawURL, Err: cause})
		requireRedacted(t, redacted)

		urlErr, ok := errors.AsType[*url.Error](redacted)
		require.True(t, ok, "URLError returned %T, want a *url.Error", redacted)
		assert.Equal(t, op, urlErr.Op)

		if op == "parse" {
			assert.Equal(t, Placeholder, urlErr.URL)
			require.ErrorIs(t, redacted, ErrInvalidURL)
		} else {
			assert.Equal(t, RequestURL(rawURL), urlErr.URL)
			require.ErrorIs(t, redacted, errFuzzCause)
		}

		redacted = URLError(cause)
		requireRedacted(t, redacted)
		require.ErrorIs(t, redacted, errFuzzCause)
	})
}

// FuzzServerText checks that a credential of a request is removed from a server's text
// however the text spells it, and that the text is one line of at most 500 characters.
// The credential is a fixed secret with a fuzzed end. The fuzzer also varies the text
// around it, skipping text that repeats the secret. The seed corpus covers characters
// that each encoding writes in its own way, credentials inside a URL, and text that is
// too long or holds line breaks.
func FuzzServerText(f *testing.F) {
	for _, seed := range []struct {
		end, prefix, suffix string
	}{
		{"", "unknown token ", ""},
		{"/+= \"\\", "bad request token=", "&to=a"},
		{"%2F", "see https://example.com/error?token=", " for help"},
		{"\xff\u202e", "line\r\nbreak ", "\t"},
		{"é", strings.Repeat("a", 490), strings.Repeat("b", 20)},
		{"\uFFFDa", "wrong password ", " try again"},
	} {
		f.Add(seed.end, seed.prefix, seed.suffix)
	}

	f.Fuzz(func(t *testing.T, end, prefix, suffix string) {
		if strings.Contains(prefix+end+suffix, testSecret) {
			t.Skip()
		}

		secret := testSecret + end

		quoted, err := json.Marshal(secret, jsontext.AllowInvalidUTF8(true))
		require.NoError(t, err)

		// mixed has every other escape in lower case.
		lower := false
		mixed := escapePattern.ReplaceAllStringFunc(url.QueryEscape(secret), func(escape string) string {
			lower = !lower
			if lower {
				return strings.ToLower(escape)
			}

			return escape
		})

		req := newRequest(t, "https://example.com/")

		// spaced has a line break and a tab in place of each space, and an invalid byte in
		// place of each U+FFFD.
		spaced := strings.NewReplacer(" ", "\r\n\t", "\uFFFD", "\xff").Replace(secret)

		for _, sent := range []string{secret, url.QueryEscape(secret), url.PathEscape(secret), mixed, string(quoted[1 : len(quoted)-1]), spaced} {
			got := ServerText(prefix+sent+suffix, req, secret)

			assert.NotContains(t, got, testSecret, "the credential was sent as %q", sent)
			assert.LessOrEqual(t, utf8.RuneCountInString(got), 500)
			assert.False(t, strings.ContainsAny(got, "\r\n\t"), "the text is not one line: %q", got)
			assert.NotContains(t, ServerText(prefix+sent+suffix, nil, secret), testSecret, "without a request, the credential was sent as %q", sent)
		}
	})
}

// FuzzJSONError verifies that the error of decoding JSON never shows a credential
// that is anywhere in the JSON, and that the error keeps its JSON type. The seeds
// put the credential into a repeated name, a name before a fault, a value of the
// wrong type and an escape sequence.
func FuzzJSONError(f *testing.F) {
	f.Add(`{"`, `":1,"a":1,"a":1}`)
	f.Add(`{"a":1,"a`, `":x}`)
	f.Add(`{"names":{"`, `":"a"}}`)
	f.Add(`{"value":"`, `"}`)
	f.Add(`{"names":"\ud800\u`, `"}`)
	f.Add(``, ``)

	f.Fuzz(func(t *testing.T, before, after string) {
		var out struct {
			Names map[string]int `json:"names"`
			Value *quotingValue  `json:"value"`
		}

		body := before + testSecret + after

		for _, sent := range []string{body, body + body, `{"` + testSecret + `":` + body + `}`} {
			cause := json.Unmarshal([]byte(sent), &out, jsonopts.Default)
			if cause == nil {
				continue
			}

			err := JSONError(cause)
			require.Error(t, err)
			assert.NotContains(t, err.Error(), testSecret)

			_, wantSyntactic := errors.AsType[*jsontext.SyntacticError](cause)
			_, wantSemantic := errors.AsType[*json.SemanticError](cause)
			_, syntactic := errors.AsType[*jsontext.SyntacticError](err)
			_, semantic := errors.AsType[*json.SemanticError](err)

			assert.Equal(t, wantSyntactic, syntactic)
			assert.Equal(t, wantSemantic, semantic)
		}
	})
}

// requireRedacted requires err's message to omit [testSecret] and every URL in
// it to be reduced to its scheme and host.
//
// Parameters:
//   - t: the test.
//   - err: the redacted error.
func requireRedacted(t *testing.T, err error) {
	t.Helper()

	require.Error(t, err)

	msg := err.Error()
	require.NotContains(t, msg, testSecret)

	for _, match := range urlPattern.FindAllString(msg, -1) {
		assert.Equal(t, RequestURL(match), match, "message %q keeps an unreduced URL", msg)
	}
}

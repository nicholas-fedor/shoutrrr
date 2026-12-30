package redact

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"
	"golang.org/x/oauth2/google/externalaccount"
	"golang.org/x/oauth2/jwt"
)

// subjectToken is a fixed token to exchange for a Google one.
type subjectToken string

// temporaryError is a cause that classifies itself as temporary.
type temporaryError struct{}

// numberValue is a type that decodes a number with [jsontext.Token.Int].
type numberValue struct{}

// quotingValue is a type whose decoding fails with an error that quotes the value.
type quotingValue struct{}

// testSecret is a credential embedded in test URLs that must never survive redaction.
const testSecret = "SECRETredactTOKEN"

// errQuotedValue is the cause of a [quotingValue] decoding error.
var errQuotedValue = errors.New("not a value")

// UnmarshalJSONFrom fails when the next token does not fit an integer.
//
// Parameters:
//   - dec: the decoder positioned at the value.
//
// Returns:
//   - error: the token's own error, which shows the number without quotes.
func (*numberValue) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	token, err := dec.ReadToken()
	if err != nil {
		return fmt.Errorf("reading number: %w", err)
	}

	if _, err := token.Int(); err != nil {
		return fmt.Errorf("converting number: %w", err)
	}

	return nil
}

// UnmarshalJSONFrom fails with an error that quotes the next token.
//
// Parameters:
//   - dec: the decoder positioned at the value.
//
// Returns:
//   - error: the error with the token's text, or the decoder's own error.
func (*quotingValue) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	token, err := dec.ReadToken()
	if err != nil {
		return fmt.Errorf("%w: reading value: %w", errQuotedValue, err)
	}

	return fmt.Errorf("parsing value %q: %w", token.String(), errQuotedValue)
}

// TestRequestURL verifies that only the scheme and host of a request URL are
// kept, and that the result parses back to the same scheme and host, with any
// percent escapes in the host, such as an IPv6 zone, kept escaped.
func TestRequestURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		rawURL string
		want   string
	}{
		{name: "path token", rawURL: "https://api.example.com/bot" + testSecret + "/send", want: "https://api.example.com"},
		{name: "query token", rawURL: "https://api.example.com/hook?token=" + testSecret, want: "https://api.example.com"},
		{name: "userinfo", rawURL: "https://user:" + testSecret + "@api.example.com:8443/", want: "https://api.example.com:8443"},
		{name: "unparsable", rawURL: "https://api.example.com/%zz" + testSecret, want: Placeholder},
		{name: "no host", rawURL: testSecret, want: Placeholder},
		{name: "percent-escaped host", rawURL: "https://user:" + testSecret + "@0%250:/path", want: "https://0%250:"},
		{name: "IPv6 zone", rawURL: "http://[fe80::1%25en0]:8080/" + testSecret, want: "http://[fe80::1%25en0]:8080"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := RequestURL(tt.rawURL)
			assert.Equal(t, tt.want, got)

			if got == Placeholder {
				return
			}

			want, err := url.Parse(tt.rawURL)
			require.NoError(t, err)

			parsed, err := url.Parse(got)
			require.NoError(t, err)
			assert.Equal(t, want.Scheme, parsed.Scheme)
			assert.Equal(t, want.Host, parsed.Host)
		})
	}
}

// TestURLError verifies that a *url.Error loses its secrets but keeps the operation,
// the underlying error, and the behavior callers rely on to classify failures.
func TestURLError(t *testing.T) {
	t.Parallel()

	var netErr net.Error = &net.DNSError{Err: "timeout", IsTimeout: true}

	err := URLError(&url.Error{
		Op:  http.MethodPost,
		URL: "https://api.example.com/bot" + testSecret + "/sendMessage",
		Err: netErr,
	})

	require.Error(t, err)
	assert.NotContains(t, err.Error(), testSecret)
	assert.Contains(t, err.Error(), "https://api.example.com")
	require.ErrorIs(t, err, netErr)

	urlErr, ok := errors.AsType[*url.Error](err)
	require.True(t, ok)
	assert.Equal(t, http.MethodPost, urlErr.Op)
	assert.True(t, urlErr.Timeout())
}

// TestURLErrorParse verifies that URL parse errors drop both the URL and the parse
// detail, because net/url quotes parts of the URL, such as an invalid port.
func TestURLErrorParse(t *testing.T) {
	t.Parallel()

	_, parseErr := url.Parse("https://api.example.com:" + testSecret + "/") //nolint:staticcheck // The invalid port is the point of the test.
	require.Error(t, parseErr)

	err := URLError(parseErr)

	assert.NotContains(t, err.Error(), testSecret)
	require.ErrorIs(t, err, ErrInvalidURL)
}

// TestURLErrorPassesThroughOtherErrors verifies that errors without a *url.Error at
// the top level are returned unchanged.
func TestURLErrorPassesThroughOtherErrors(t *testing.T) {
	t.Parallel()

	plain := errors.New("plain failure")

	assert.Same(t, plain, URLError(plain))
	assert.NoError(t, URLError(nil))
}

// TestURLErrorRedactsRedirectLocation verifies that the error of a malformed
// redirect does not leak its Location header. net/http quotes the header value
// in the cause of the *url.Error it returns, so the cause must be redacted as
// well as the URL.
func TestURLErrorRedactsRedirectLocation(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "https://hooks.example.invalid/%zz?token="+testSecret)
		w.WriteHeader(http.StatusFound)
	}))
	t.Cleanup(server.Close)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, http.NoBody)
	require.NoError(t, err)

	res, err := server.Client().Do(req)
	if res != nil {
		require.NoError(t, res.Body.Close())
	}

	err = URLError(err)

	require.Error(t, err)
	assert.NotContains(t, err.Error(), testSecret)
	assert.Contains(t, err.Error(), "Location header")
}

// TestURLErrorRedactsURLsInCause verifies that URLs quoted in the cause of a
// *url.Error are reduced to scheme and host, while the cause stays matchable.
func TestURLErrorRedactsURLsInCause(t *testing.T) {
	t.Parallel()

	cause := fmt.Errorf("redirect to https://hooks.example.invalid/%s refused: %w", testSecret, context.DeadlineExceeded)

	err := URLError(&url.Error{Op: http.MethodGet, URL: "https://api.example.com/", Err: cause})

	assert.NotContains(t, err.Error(), testSecret)
	assert.Contains(t, err.Error(), "https://hooks.example.invalid")
	require.ErrorIs(t, err, context.DeadlineExceeded)

	urlErr, ok := errors.AsType[*url.Error](err)
	require.True(t, ok)
	assert.True(t, urlErr.Timeout())
}

// TestURLErrorRedactsRelativeRedirectLocation verifies that the error of a
// malformed relative redirect leaks neither copy of its Location header.
// net/http quotes the value once in its own message and again in the parse
// error it wraps.
func TestURLErrorRedactsRelativeRedirectLocation(t *testing.T) {
	t.Parallel()

	for name, location := range map[string]string{
		"invalid escape": "/hook%zz?token=" + testSecret,
		"invalid port":   "https://hooks.example.invalid:" + testSecret + "/hook",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Location", location)
				w.WriteHeader(http.StatusFound)
			}))
			t.Cleanup(server.Close)

			req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, http.NoBody)
			require.NoError(t, err)

			res, err := server.Client().Do(req)
			if res != nil {
				require.NoError(t, res.Body.Close())
			}

			err = URLError(err)

			require.Error(t, err)
			assert.NotContains(t, err.Error(), testSecret)
		})
	}
}

// Error returns a message that quotes a URL, so the cause is redacted.
func (temporaryError) Error() string {
	return "retry https://hooks.example.invalid/" + testSecret
}

// Temporary reports that the failure is temporary.
func (temporaryError) Temporary() bool { return true }

// TestURLErrorPreservesTemporary verifies that a redacted cause keeps the temporary
// classification that url.Error.Temporary reports.
func TestURLErrorPreservesTemporary(t *testing.T) {
	t.Parallel()

	err := URLError(&url.Error{Op: http.MethodGet, URL: "https://api.example.com/", Err: temporaryError{}})

	urlErr, ok := errors.AsType[*url.Error](err)
	require.True(t, ok)
	assert.NotContains(t, urlErr.Error(), testSecret)
	assert.True(t, urlErr.Temporary())
}

// TestURLErrorRedactsOtherErrors verifies that errors other than *url.Error, such as
// those from a custom HTTP client, are redacted when they quote a URL.
func TestURLErrorRedactsOtherErrors(t *testing.T) {
	t.Parallel()

	blocked := fmt.Errorf("destination https://internal.example.invalid/%s blocked: %w", testSecret, context.Canceled)

	err := URLError(blocked)

	require.Error(t, err)
	assert.NotContains(t, err.Error(), testSecret)
	assert.Contains(t, err.Error(), "https://internal.example.invalid")
	require.ErrorIs(t, err, context.Canceled)
}

// TestURLErrorRedactsWrappedParseErrors verifies that the parts of a URL that
// net/url quotes are removed when a custom HTTP client wraps the parse error or
// returns only its cause.
func TestURLErrorRedactsWrappedParseErrors(t *testing.T) {
	t.Parallel()

	_, err := url.Parse(":" + testSecret) //nolint:staticcheck // The missing scheme is the point of the test.
	require.ErrorContains(t, err, testSecret)

	err = URLError(fmt.Errorf("choosing a gateway: %w", err))
	require.EqualError(t, err, `choosing a gateway: parse "[redacted]": missing protocol scheme`)

	_, err = url.Parse("https://api.example.com:" + testSecret) //nolint:staticcheck // The invalid port is the point of the test.
	err = URLError(errors.Unwrap(err))
	require.EqualError(t, err, `invalid port "[redacted]" after host`)

	_, err = url.Parse("https://[" + testSecret + "]") //nolint:staticcheck // The invalid host is the point of the test.
	err = URLError(errors.Unwrap(err))
	require.EqualError(t, err, `invalid host: ParseAddr("[redacted]"): unable to parse IP`)
}

// TestURLErrorKeepsOtherQuotedText verifies that quoted text that does not come
// from a malformed reply stays in the message, since it tells the user what to
// fix.
func TestURLErrorKeepsOtherQuotedText(t *testing.T) {
	t.Parallel()

	for name, cause := range map[string]string{
		"request method":   `net/http: invalid method "PO ST"`,
		"request header":   `net/http: invalid header field value for "Authorization"`,
		"OAuth2 code":      `oauth2: "invalid_grant" "Bad Request"`,
		"custom transport": `destination "internal" is blocked`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			plain := errors.New(cause)

			assert.Same(t, plain, URLError(plain))
			require.EqualError(t, URLError(&url.Error{Op: "Post", URL: "https://example.com", Err: plain}), `Post "https://example.com": `+cause)
		})
	}
}

// TestURLErrorRedactsAfterQuotedError verifies that a URL and a server's text are
// removed when a custom HTTP client puts other quotes before them or around them.
// The first quote after an unsafe text is then not always an opening one.
func TestURLErrorRedactsAfterQuotedError(t *testing.T) {
	t.Parallel()

	reply := fmt.Sprintf("malformed HTTP response %q", testSecret)

	// tests lists messages with the message each one is reduced to.
	tests := map[string]struct {
		msg  string
		want string
	}{
		"URL after a quoted error": {
			msg:  fmt.Sprintf(`first try: "stream error: CANCEL", second try: parse %q: invalid URI`, "/"+testSecret),
			want: `first try: "stream error: CANCEL"[redacted]": invalid URI`,
		},
		"URL between quotes without a pair": {
			msg:  fmt.Sprintf(`stream error: 5" disk, parse %q: invalid URI, 3" disk`, "/"+testSecret),
			want: `stream error: 5"[redacted]" disk`,
		},
		"reply after a quoted error": {
			msg:  `first try: "stream error: CANCEL", second try: ` + reply,
			want: `first try: "stream error: CANCEL"[redacted]"`,
		},
		"reply in a quoted error": {
			msg:  fmt.Sprintf("giving up: %q", reply),
			want: `giving up: "malformed HTTP response \"[redacted]"`,
		},
		"quoted error without a quote": {
			msg:  `giving up: "stream error: CANCEL"`,
			want: `giving up: "stream error: CANCEL"`,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			require.EqualError(t, URLError(errors.New(tc.msg)), tc.want)
		})
	}
}

// TestURLErrorOAuth2Client verifies that the error of a client that gets its own
// OAuth2 token does not repeat the reply to its token request. The client comes from
// the real library, so a change of the library's texts fails this test.
func TestURLErrorOAuth2Client(t *testing.T) {
	t.Parallel()

	const (
		jsonType = "application/json"
		formType = "application/x-www-form-urlencoded"
	)

	// tests lists replies to the token request with the cause that the error must
	// show. The start of the secret is not hexadecimal, so it makes an escape invalid.
	tests := []struct {
		name        string
		status      string
		contentType string
		body        string
		want        string
	}{
		{name: "error page", status: "502 Bad Gateway", contentType: "text/html", body: "<p>\nResponse: " + testSecret + "</p>\n" + testSecret, want: "oauth2: cannot fetch token: 502 Bad Gateway"},
		{name: "status text", status: "403 " + testSecret, contentType: "text/html", body: "no", want: "oauth2: cannot fetch token: 403 Forbidden"},
		{name: "JSON without a code", status: "400 Bad Request", contentType: jsonType, body: `{"message":"` + testSecret + `"}`, want: "oauth2: cannot fetch token: 400 Bad Request"},
		{
			name:        "JSON with a code",
			status:      "400 Bad Request",
			contentType: jsonType,
			body:        `{"error":"invalid_client","error_description":"unknown client"}`,
			want:        `oauth2: "invalid_client" "unknown client"`,
		},
		{name: "unreadable JSON", status: "200 OK", contentType: jsonType, body: `{"access_token":"a","expires_in":"` + testSecret + `"}`, want: "oauth2: cannot parse json: "},
		{name: "malformed escape in JSON", status: "200 OK", contentType: jsonType, body: `{"access_token":"\u` + testSecret + `"}`, want: "oauth2: cannot parse json: "},
		{name: "malformed escape in a form", status: "200 OK", contentType: formType, body: "access_token=%" + testSecret, want: "oauth2: cannot parse response: "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			credentials := clientcredentials.Config{
				ClientID:       "id",
				ClientSecret:   testSecret,
				TokenURL:       tokenServer(t, tt.status, tt.contentType, tt.body),
				Scopes:         nil,
				EndpointParams: nil,
				AuthStyle:      oauth2.AuthStyleInParams,
			}

			requireTokenError(t, credentials.Client(tokenContext(t)), tt.want)
		})
	}
}

// TestURLErrorJWTClient verifies the same for a client that gets its token with a
// signed assertion. That package of the library has its own texts for a reply that
// cannot be decoded.
func TestURLErrorJWTClient(t *testing.T) {
	t.Parallel()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Headers: nil, Bytes: x509.MarshalPKCS1PrivateKey(key)})

	// tests lists replies to the token request with the cause that the error must show.
	tests := []struct {
		name   string
		status string
		body   string
		want   string
	}{
		{name: "error page", status: "502 " + testSecret, body: testSecret, want: "oauth2: cannot fetch token: 502 Bad Gateway"},
		{name: "malformed escape", status: "200 OK", body: `{"access_token":"\u` + testSecret + `"}`, want: "oauth2: cannot fetch token: invalid escape sequence"},
		{name: "unreadable time", status: "200 OK", body: `{"expiry":"` + testSecret + `"}`, want: "oauth2: cannot fetch token: parsing time "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			config := jwt.Config{ //nolint:exhaustruct // The other settings are optional.
				Email:      "id",
				PrivateKey: keyPEM,
				TokenURL:   tokenServer(t, tt.status, "application/json", tt.body),
			}

			requireTokenError(t, config.Client(tokenContext(t)), tt.want)
		})
	}
}

// TestURLErrorJWTClientNumber verifies that the error does not repeat a number from the
// reply that does not fit its type. encoding/json shows it without quotes.
func TestURLErrorJWTClientNumber(t *testing.T) {
	t.Parallel()

	const number = "98765432109876543210987"

	for _, text := range []string{
		"oauth2: cannot fetch token: json: cannot unmarshal number %s into Go struct field .expires_in of type int64",
		"oauth2: error decoding JWT token: json: cannot unmarshal number %s into Go struct field ClaimSet.exp of type int64",
	} {
		require.EqualError(t, URLError(fmt.Errorf(text, number)), fmt.Sprintf(text, Placeholder))
	}
}

// TestURLErrorGoogleClient verifies that the error of a client that gets its token from
// Google's token exchange does not repeat the reply to that exchange.
func TestURLErrorGoogleClient(t *testing.T) {
	t.Parallel()

	// tests lists replies to the token request with the cause that the error must show.
	tests := []struct {
		name   string
		status string
		body   string
		want   string
	}{
		{name: "error page", status: "400 Bad Request", body: "<p>\n" + testSecret + "</p>", want: "oauth2/google: status code 400"},
		{name: "malformed escape", status: "200 OK", body: `{"access_token":"\u` + testSecret + `"}`, want: "oauth2/google: failed to unmarshal response body"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := tokenContext(t)

			source, err := externalaccount.NewTokenSource(ctx, externalaccount.Config{ //nolint:exhaustruct // The other settings are optional.
				Audience:             "audience",
				SubjectTokenType:     "urn:ietf:params:oauth:token-type:jwt",
				SubjectTokenSupplier: subjectToken(testSecret),
				TokenURL:             tokenServer(t, tt.status, "application/json", tt.body),
			})
			require.NoError(t, err)

			requireTokenError(t, oauth2.NewClient(ctx, source), tt.want)
		})
	}
}

// TestURLErrorGoogleReply verifies that the reply is cut from the other errors that the
// Google packages end with one, and so is the output of a credential program. Most of
// these servers have fixed addresses, so the test gives the texts of the errors.
func TestURLErrorGoogleReply(t *testing.T) {
	t.Parallel()

	for shown, separator := range map[string]string{
		"oauth2/google/externalaccount: status code 403":                             ": ",
		"oauth2/google/externalaccount: unable to retrieve AWS session token":        " - ",
		"oauth2/google/externalaccount: unable to retrieve AWS security credentials": " - ",
		"oauth2/google/externalaccount: unable to parse response":                    "\nResponse: ",
		"downscope: unable to exchange token; 403":                                   ". Server responded: ",
	} {
		require.EqualError(t, URLError(errors.New(shown+separator+testSecret+"\n"+testSecret)), shown)
	}

	// A decoding error keeps its reason.
	require.EqualError(t, URLError(errors.New("oauth2/google: unable to parse response: invalid escape sequence `\\u"+testSecret+"` in string")),
		"oauth2/google: unable to parse response: invalid escape sequence `"+Placeholder+"` in string")
}

// TestURLErrorNestedTokenReply verifies that nothing of a reply is shown when it repeats
// the text of another token error. The error that starts first decides what is shown.
func TestURLErrorNestedTokenReply(t *testing.T) {
	t.Parallel()

	const (
		refusal = "oauth2: cannot fetch token: 400 Bad Request"
		google  = "oauth2/google: status code 403"
	)

	// tests lists each message with what is shown of it.
	tests := map[string]struct {
		message string
		want    string
	}{
		"Google error in a refusal": {
			message: refusal + "\nResponse: " + testSecret + " " + google + ": " + testSecret,
			want:    refusal,
		},
		"refusal in a Google error": {
			message: google + ": " + testSecret + " " + refusal + "\nResponse: " + testSecret,
			want:    google,
		},
		"Google error after a refusal without a reply": {
			message: refusal + ": " + google + ": " + testSecret,
			want:    refusal + ": " + google,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			require.EqualError(t, URLError(errors.New(tt.message)), tt.want)
		})
	}
}

// TestURLErrorCutQuote verifies that the quoted text of a server stays hidden when it
// repeats the text of a token error. The cut then removes its closing quote. A quote that
// is closed before the token error leaves that error readable.
func TestURLErrorCutQuote(t *testing.T) {
	t.Parallel()

	const google = "oauth2/google: status code 403"

	// tests lists each message with what is shown of it.
	tests := map[string]struct {
		message string
		want    string
	}{
		"open quote": {
			message: "malformed HTTP response " + strconv.Quote(testSecret+" "+google+": "+testSecret),
			want:    `malformed HTTP response "` + Placeholder + `"`,
		},
		"open quote with escaped quotes": {
			message: "malformed HTTP response " + strconv.Quote(`\"`+testSecret+`" `+testSecret+`" `+google+": "+testSecret),
			want:    `malformed HTTP response "` + Placeholder + `"`,
		},
		"open backtick": {
			message: "oauth2: cannot parse json: invalid text `\"" + testSecret + "\" " + testSecret + " " + google + ": " + testSecret + "`",
			want:    "oauth2: cannot parse json: invalid text `" + Placeholder + "`",
		},
		"open quote after a lone one": {
			message: `oauth2: cannot parse json: invalid character '"': malformed HTTP response "` + testSecret + " " + google + ": " + testSecret + `"`,
			want:    `oauth2: cannot parse json: invalid character '"` + Placeholder + `"`,
		},
		"open quote before a refusal": {
			message: "oauth2: cannot parse json: invalid text `" + testSecret + " oauth2: cannot fetch token: 400\nResponse: " + testSecret + "`",
			want:    "oauth2: cannot parse json: invalid text `" + Placeholder + "`",
		},
		"open quote after a closed one": {
			message: `Location header "` + testSecret + `": invalid port "` + testSecret + " " + google + ": " + testSecret + `"`,
			want:    `Location header "` + Placeholder + `"`,
		},
		"closed quote before a refusal": {
			message: `invalid port "` + testSecret + `": oauth2: cannot fetch token: 400` + "\nResponse: " + testSecret,
			want:    `invalid port "` + Placeholder + `": oauth2: cannot fetch token: 400 Bad Request`,
		},
		"closed quote": {
			message: "malformed HTTP response " + strconv.Quote(testSecret+`"\`) + ": " + google + `: "` + testSecret + `"`,
			want:    `malformed HTTP response "` + Placeholder + `": ` + google,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			require.EqualError(t, URLError(errors.New(tt.message)), tt.want)
		})
	}
}

// TestURLErrorTokenRefusalWithoutStatus verifies that the reply is cut from the error
// of a refused token request whose status text holds no code. Only a custom transport
// gives such a reply.
func TestURLErrorTokenRefusalWithoutStatus(t *testing.T) {
	t.Parallel()

	refused := &oauth2.RetrieveError{
		Response:         &http.Response{Status: testSecret}, //nolint:exhaustruct // The error reads only the status.
		Body:             []byte(testSecret),
		ErrorCode:        "",
		ErrorDescription: "",
		ErrorURI:         "",
	}

	err := URLError(fmt.Errorf("getting token: %w", refused))

	require.EqualError(t, err, "getting token: oauth2: cannot fetch token")
	assert.ErrorIs(t, err, refused)
}

// TestURLErrorMalformedReply verifies that the error net/http gives for a reply
// it cannot parse does not repeat the server's text. The server is a proxy that
// answers CONNECT, whose error lacks the prefix net/http puts before the errors
// for other replies.
func TestURLErrorMalformedReply(t *testing.T) {
	t.Parallel()

	// tests lists replies that each break in another place.
	tests := map[string]string{
		"status line":        testSecret,
		"version":            "HTTP/" + testSecret + " 200 OK",
		"status code":        "HTTP/1.1 " + testSecret,
		"header":             "HTTP/1.1 200 OK\r\n" + testSecret,
		"content length":     "HTTP/1.1 200 OK\r\nContent-Length: " + testSecret,
		"content lengths":    "HTTP/1.1 200 OK\r\nContent-Length: 1\r\nContent-Length: " + testSecret,
		"transfer encoding":  "HTTP/1.1 200 OK\r\nTransfer-Encoding: " + testSecret,
		"transfer encodings": "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\nTransfer-Encoding: " + testSecret,
	}

	for name, reply := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			proxy := http.ProxyURL(&url.URL{Scheme: "http", Host: "proxy.example.com"})

			err := replyError(t, &http.Transport{Proxy: proxy}, "https://example.com", func(server net.Conn) {
				if _, err := http.ReadRequest(bufio.NewReader(server)); err == nil {
					_, _ = io.WriteString(server, reply+"\r\n\r\n")
				}
			})
			require.ErrorContains(t, err, testSecret)

			err = URLError(err)

			require.ErrorContains(t, err, `"[redacted]"`)
			assert.NotContains(t, err.Error(), testSecret)
		})
	}
}

// TestURLErrorMalformedHTTP2Reply verifies that the error net/http gives for an
// HTTP/2 header it cannot accept does not repeat the server's text.
func TestURLErrorMalformedHTTP2Reply(t *testing.T) {
	t.Parallel()

	var block bytes.Buffer

	// HTTP/2 allows only lower case field names, so the second one is malformed.
	encoder := hpack.NewEncoder(&block)
	require.NoError(t, encoder.WriteField(hpack.HeaderField{Name: ":status", Value: "200"}))
	require.NoError(t, encoder.WriteField(hpack.HeaderField{Name: testSecret, Value: "x"}))

	var protocols http.Protocols

	protocols.SetUnencryptedHTTP2(true)

	err := replyError(t, &http.Transport{Protocols: &protocols}, "http://example.com", func(server net.Conn) {
		_, _ = io.CopyN(io.Discard, server, int64(len(http2.ClientPreface)))

		framer := http2.NewFramer(server, server)

		// The reply waits for the request, which opens stream 1.
		for opened := false; !opened; {
			frame, err := framer.ReadFrame()
			if err != nil {
				return
			}

			_, opened = frame.(*http2.HeadersFrame)
		}

		go func() {
			_ = framer.WriteSettings()
			_ = framer.WriteHeaders(http2.HeadersFrameParam{StreamID: 1, BlockFragment: block.Bytes(), EndHeaders: true})
		}()

		_, _ = io.Copy(io.Discard, server)
	})
	require.ErrorContains(t, err, testSecret)

	err = URLError(err)

	require.ErrorContains(t, err, `invalid header field name "[redacted]"`)
	assert.NotContains(t, err.Error(), testSecret)
}

// TestQuotedServerText verifies that the text net/http quotes from a server is
// removed from a read error and from a request error, whose sentinel still matches.
func TestQuotedServerText(t *testing.T) {
	t.Parallel()

	// tests lists errors as net/http words them, with the message each one is
	// reduced to.
	tests := map[string]struct {
		msg  string
		want string
	}{
		"HTTP/1 trailer": {
			msg:  fmt.Sprintf("malformed MIME header: missing colon: %q", testSecret),
			want: `malformed MIME header: missing colon: "[redacted]"`,
		},
		"HTTP/1 trailer with quotes and a URL": {
			msg:  fmt.Sprintf("malformed MIME header line: %q", `"https://example.com/" \`+testSecret),
			want: `malformed MIME header line: "[redacted]"`,
		},
		"HTTP/1 reply": {
			msg:  fmt.Sprintf("net/http: HTTP/1.x transport connection broken: bad trailer key %q", testSecret),
			want: `net/http: HTTP/1.x transport connection broken: bad trailer key "[redacted]"`,
		},
		"HTTP/2 trailer": {
			msg:  fmt.Sprintf("stream error: stream ID 1; PROTOCOL_ERROR; invalid header field name %q", testSecret),
			want: `stream error: stream ID 1; PROTOCOL_ERROR; invalid header field name "[redacted]"`,
		},
		"HTTP/2 connection closed by the server": {
			msg:  fmt.Sprintf("http2: server sent GOAWAY and closed the connection; LastStreamID=1, ErrCode=NO_ERROR, debug=%q", testSecret),
			want: `http2: server sent GOAWAY and closed the connection; LastStreamID=1, ErrCode=NO_ERROR, debug="[redacted]"`,
		},
		"several strings": {
			msg:  fmt.Sprintf("http: message cannot contain multiple Content-Length headers; got %q", []string{"1", testSecret}),
			want: `http: message cannot contain multiple Content-Length headers; got ["[redacted]"]`,
		},
		"between quotes without a pair": {
			msg:  fmt.Sprintf(`stream error: 5" disk, malformed HTTP response %q, 3" disk`, testSecret),
			want: `stream error: 5"[redacted]" disk`,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cause := fmt.Errorf("%s: %w", tc.msg, context.DeadlineExceeded)
			want := tc.want + ": context deadline exceeded"

			err := ReadError(cause)

			require.EqualError(t, err, want)
			require.ErrorIs(t, err, context.DeadlineExceeded)

			err = URLError(&url.Error{Op: "Post", URL: "https://example.com/" + testSecret, Err: cause})

			require.EqualError(t, err, `Post "https://example.com": `+want)
			require.ErrorIs(t, err, context.DeadlineExceeded)
		})
	}
}

// TestReadErrorPassesThroughOtherErrors verifies that an error that quotes
// nothing is returned as it is.
func TestReadErrorPassesThroughOtherErrors(t *testing.T) {
	t.Parallel()

	assert.Same(t, io.ErrUnexpectedEOF, ReadError(io.ErrUnexpectedEOF))
	assert.NoError(t, ReadError(nil))
}

// TestJSONError verifies that a decoding error keeps its kind, its position and
// its Go type but shows no name or value of the JSON. The error found with
// errors.As holds none of them either.
func TestJSONError(t *testing.T) {
	t.Parallel()

	// secret is a credential that is also a JSON number.
	const secret = "123456789012345678901234"

	// reply is a reply with a field of each kind that can fail.
	type reply struct {
		Names  map[string]int `json:"names"`
		Value  *quotingValue  `json:"value"`
		Number int            `json:"number"`
		Token  *numberValue   `json:"token"`
	}

	// tests lists JSON with the text its error must hold and the error it must
	// match. A syntactic error is a fault in the JSON itself.
	tests := []struct {
		name          string
		body          string
		want          string
		wantIs        error
		wantSyntactic bool
	}{
		{name: "repeated name", body: `{"` + secret + `":1,"` + secret + `":1}`, want: `duplicate object member name "[redacted]"`, wantIs: jsontext.ErrDuplicateName, wantSyntactic: true},
		{name: "fault after a name", body: `{"` + secret + `":x}`, want: "invalid character 'x' at start of value after offset 28", wantSyntactic: true},
		{name: "cut off after a name", body: `{"` + secret + `":`, want: "unexpected EOF", wantIs: io.ErrUnexpectedEOF, wantSyntactic: true},
		{name: "wrong type under a name", body: `{"names":{"` + secret + `":"a"}}`, want: "JSON string into Go int after offset"},
		{name: "number out of range", body: `{"number":` + secret + `}`, want: "JSON number into Go int after offset 10: value out of range", wantIs: strconv.ErrRange},
		{name: "number out of range in a decoder", body: `{"token":` + secret + `}`, want: "converting number: jsontext.Token([redacted]).Int error: value out of range", wantIs: strconv.ErrRange},
		{name: "number of the wrong form in a decoder", body: `{"token":-` + secret + `.5e+1}`, want: "converting number: jsontext.Token([redacted]).Int error: ", wantIs: strconv.ErrSyntax},
		{name: "quoted by a decoder", body: `{"value":"` + secret + `"}`, want: `parsing value "[redacted]"`, wantIs: errQuotedValue},
		{name: "fault in a custom value", body: `{"value":"\q` + secret + `"}`, want: "invalid escape sequence", wantIs: errQuotedValue, wantSyntactic: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var out reply

			cause := json.Unmarshal([]byte(tt.body), &out)
			require.Error(t, cause)

			before := cause.Error()
			err := JSONError(cause)

			require.ErrorContains(t, err, tt.want)
			assert.Equal(t, before, cause.Error(), "the original error changed")

			if tt.wantIs != nil {
				require.ErrorIs(t, err, tt.wantIs)
			}

			for _, chained := range errorChain(err) {
				assert.NotContains(t, chained.Error(), secret)
			}

			syntactic, ok := errors.AsType[*jsontext.SyntacticError](err)
			assert.Equal(t, tt.wantSyntactic, ok)

			if ok {
				assert.NotContains(t, string(syntactic.JSONPointer), secret)
			}

			if semantic, ok := errors.AsType[*json.SemanticError](err); ok {
				assert.Empty(t, semantic.JSONPointer)
				assert.Empty(t, semantic.JSONValue)
			}
		})
	}
}

// TestJSONErrorEscapeSequence verifies that the error of a malformed escape sequence
// does not show the sequence. The decoder puts it in backticks, or in double quotes
// when it holds a backtick or white space. It is too short to hold a long credential,
// so the credential here has four characters.
func TestJSONErrorEscapeSequence(t *testing.T) {
	t.Parallel()

	// secret is a credential that fits into an escape sequence.
	const secret = "k7Qx"

	// tests lists JSON strings with the text their error must hold.
	tests := []struct {
		name string
		body string
		want string
	}{
		{name: "escape sequence", body: `"\u` + secret + `"`, want: "invalid escape sequence `[redacted]` in string"},
		{name: "surrogate pair", body: `"\ud800\u` + secret + `"`, want: "invalid surrogate pair `[redacted]` in string"},
		{name: "white space", body: `"\ud800` + secret + ` \n"`, want: `invalid surrogate pair "[redacted]" in string`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var out string

			cause := json.Unmarshal([]byte(tt.body), &out)
			require.ErrorContains(t, cause, secret)

			shown, ok := errors.AsType[*jsontext.SyntacticError](cause)
			require.True(t, ok)

			err := JSONError(cause)
			require.ErrorContains(t, err, tt.want)
			require.ErrorIs(t, err, shown.Err)

			for _, chained := range errorChain(err) {
				assert.NotContains(t, chained.Error(), secret)
			}
		})
	}
}

// TestJSONErrorPassesThroughOtherErrors verifies that nil and an error that is
// not about JSON are returned unchanged.
func TestJSONErrorPassesThroughOtherErrors(t *testing.T) {
	t.Parallel()

	require.NoError(t, JSONError(nil))
	assert.Same(t, io.ErrUnexpectedEOF, JSONError(io.ErrUnexpectedEOF))
}

// TestStatus verifies the text of a status code with a standard phrase and of one
// without.
func TestStatus(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "404 Not Found", Status(http.StatusNotFound))
	assert.Equal(t, "599", Status(599))
}

// SubjectToken returns the token.
//
// Returns:
//   - string: the token.
//   - error: always nil.
func (s subjectToken) SubjectToken(context.Context, externalaccount.SupplierOptions) (string, error) {
	return string(s), nil
}

// tokenServer starts a server that gives every request the same reply.
//
// Parameters:
//   - t: the test, which stops the server at its end.
//   - status: the status code and the text after it.
//   - contentType: the type of the body.
//   - body: the body.
//
// Returns:
//   - string: a URL on the server.
func tokenServer(t *testing.T, status, contentType, body string) string {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// net/http would write its own text after the status code.
		conn, _, err := http.NewResponseController(w).Hijack()
		if !assert.NoError(t, err) {
			return
		}

		defer func() { _ = conn.Close() }()

		_, _ = fmt.Fprintf(conn, "HTTP/1.1 %s\r\nContent-Type: %s\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s", status, contentType, len(body), body)
	}))
	t.Cleanup(server.Close)

	return server.URL + "/token"
}

// tokenContext returns a context that gives an OAuth2 client a transport of its own for
// its token requests.
//
// Parameters:
//   - t: the test, whose context is the parent.
//
// Returns:
//   - context.Context: the context.
func tokenContext(t *testing.T) context.Context {
	t.Helper()

	transport := &http.Transport{} //nolint:exhaustruct // The defaults apply.
	t.Cleanup(transport.CloseIdleConnections)

	return context.WithValue(t.Context(), oauth2.HTTPClient, &http.Client{Transport: transport}) //nolint:exhaustruct // The defaults apply.
}

// requireTokenError sends a request through a client whose token request fails. It
// requires the redacted error to show the cause and nothing of the reply.
//
// Parameters:
//   - t: the test.
//   - client: the client.
//   - want: the start of the cause that the error must show.
func requireTokenError(t *testing.T, client *http.Client, want string) {
	t.Helper()

	_, cause := client.Do(newRequest(t, "https://example.com/hook/"+testSecret))
	require.Error(t, cause)

	err := URLError(cause)
	require.ErrorContains(t, err, `Post "https://example.com": `+want)
	assert.NotContains(t, err.Error(), "Response:")

	// An invalid escape holds only the start of the secret.
	for _, chained := range errorChain(err) {
		assert.NotContains(t, chained.Error(), testSecret[:2])
	}
}

// newRequest returns a request to a URL.
//
// Parameters:
//   - t: the test.
//   - rawURL: the URL.
//
// Returns:
//   - *http.Request: the request, without an Authorization header.
func newRequest(t *testing.T, rawURL string) *http.Request {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, rawURL, http.NoBody)
	require.NoError(t, err)

	return req
}

// TestServerText verifies that the credentials a caller passes are removed from text
// whether they are plain or encoded. All other text and URLs must stay.
func TestServerText(t *testing.T) {
	t.Parallel()

	const (
		// token has characters that a URL and form data must encode.
		token = "1//SECRET+a"
		// phrase has characters that each encoding writes in its own way.
		phrase = `SECRET "a\ b`
		// route is a URL without its scheme.
		route = "login.example.com/SECRETtenant/token"
		// label can be a part of a host name.
		label = "secretlabel"
		// split has a character that ends the host of a URL.
		split = "SECRET#a"
		// digits starts with two hexadecimal digits, as a percent escape has them.
		digits = "deadSECRET"
	)

	// tests lists texts with the result each one gives.
	tests := map[string]struct {
		text string
		want string
	}{
		"nothing to remove": {
			text: `Token has expired. See https://login.example.com/error?code=70008 or "help".`,
			want: `Token has expired. See https://login.example.com/error?code=70008 or "help".`,
		},
		"as it is": {
			text: "unknown token " + token + ", again " + token,
			want: "unknown token [redacted], again [redacted]",
		},
		"form data": {
			text: "bad request grant_type=refresh_token&refresh_token=1%2F%2FSECRET%2Ba",
			want: "bad request grant_type=refresh_token&refresh_token=[redacted]",
		},
		"encoded for form data, a path and JSON": {
			text: `SECRET+%22a%5C+b, SECRET%20%22a%5C%20b, SECRET \"a\\ b`,
			want: "[redacted], [redacted], [redacted]",
		},
		"encoded with lower-case escapes": {
			text: `1%2f%2fSECRET%2ba, SECRET+%22a%5c+b, SECRET%20%22a%5c%20b`,
			want: "[redacted], [redacted], [redacted]",
		},
		"encoded with escapes in both cases": {
			text: `refresh_token=1%2f%2FSECRET%2ba, SECRET+%22a%5c+b, SECRET%20%22a%5C%20b`,
			want: "refresh_token=[redacted], [redacted], [redacted]",
		},
		"credential after a percent sign": {
			text: "100%" + digits + " and 1%2f%2FSECRET%2ba",
			want: "100%[redacted] and [redacted]",
		},
		"other text with escapes in both cases": {
			text: "bad escape %zz in 1%2f%2FSECRET%2Bb, 1%2f%2Fsecret%2ba and 100%de",
			want: "bad escape %zz in 1%2f%2FSECRET%2Bb, 1%2f%2Fsecret%2ba and 100%de",
		},
		"encoded twice in a URL with escapes in both cases": {
			text: "https://help.example.com/?from=https%3A%2F%2Fwww.example.com%2F%3Ft%3D1%252f%252FSECRET%252ba",
			want: "https://help.example.com",
		},
		"encoded twice in a URL": {
			text: "https://help.example.com/?from=https%3A%2F%2Fwww.example.com%2F%3Ft%3D1%252F%252FSECRET%252Ba",
			want: "https://help.example.com",
		},
		"URL query": {
			text: "see https://login.example.com/error?refresh_token=" + token + " for help",
			want: "see https://login.example.com for help",
		},
		"URL query in lowercase escapes": {
			text: "see https://login.example.com/error?refresh_token=1%2f%2fSECRET%2ba for help",
			want: "see https://login.example.com for help",
		},
		"URL path with another scheme and a query": {
			text: "no route for http://" + route + "?api-version=1.",
			want: "no route for http://login.example.com",
		},
		"URL in another URL": {
			text: "https://help.example.com/?from=https%3A%2F%2Flogin.example.com%2FSECRETtenant%2Ftoken",
			want: "https://help.example.com",
		},
		"URL host": {
			text: "https://" + label + ".example.com/ and https://1%2F%2FSECRET%2Ba.example.com/",
			want: "[redacted] and [redacted]",
		},
		"URL that starts with a credential": {
			text: "no route for https://" + token + "/error",
			want: "no route for [redacted]",
		},
		"URL host with the start of a credential": {
			text: "no route for https://" + split + " or https://user@" + split,
			want: "no route for [redacted] or [redacted]",
		},
		"URL with a bad escape": {
			text: "https://login.example.com/error?refresh_token=1%2f%2fSECRET%2ba%zz",
			want: "https://login.example.com",
		},
		"no URL scheme": {
			text: "no route for " + route + " or LOGIN.example.com/SECRETtenant/token",
			want: "no route for login.example.com/[redacted] or LOGIN.example.com/[redacted]",
		},
		"host in another case in another URL": {
			text: "https://help.example.com/?from=https%3A%2F%2FLOGIN.example.com%2FSECRETtenant%2Ftoken",
			want: "https://help.example.com",
		},
		"credential that runs into a URL": {
			text: "unknown " + label + "https://login.example.com?code=%zz",
			want: "unknown [redacted]https://login.example.com",
		},
		"path on another host": {
			text: "/SECRETtenant/token and https://www.example.com/SECRETtenant/token",
			want: "/SECRETtenant/token and https://www.example.com/SECRETtenant/token",
		},
		"credential that starts with another one": {
			text: "unknown " + label + "-long",
			want: "unknown [redacted]",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, ServerText(tt.text, newRequest(t, "https://"+route), "", token, phrase, label, label+"-long", split, digits))
		})
	}
}

// TestServerTextRequestURL verifies that the credentials in the request URL's path, query
// and user information are removed from text. A help link on the same host and a short
// setting, such as a version number, must stay whole.
func TestServerTextRequestURL(t *testing.T) {
	t.Parallel()

	const helpLink = "https://login.example.com/error?code=70008"

	// tests lists request URLs with a text and the result it gives.
	tests := map[string]struct {
		requestURL string
		text       string
		want       string
	}{
		"host in another case": {
			requestURL: "https://Login.example.com/SECRETtenant/token",
			text:       "no route for https://LOGIN.example.com/SECRETtenant/token see " + helpLink,
			want:       "no route for https://LOGIN.example.com see " + helpLink,
		},
		"path in another case": {
			requestURL: "https://login.example.com/Error",
			text:       helpLink,
			want:       helpLink,
		},
		"encoded outside a URL": {
			requestURL: "https://login.example.com/SECRETtenant/token",
			text:       "bad request url=https%3A%2F%2Flogin.example.com%2FSECRETtenant%2Ftoken",
			want:       "bad request url=https%3A%2F%2Flogin.example.com/[redacted]",
		},
		"query without a path": {
			requestURL: "https://login.example.com/?key=SECRETkey",
			text:       "no route for https://login.example.com/?key=SECRETkey see " + helpLink,
			want:       "no route for https://login.example.com see " + helpLink,
		},
		"query without a value": {
			requestURL: "https://login.example.com?SECRETkey",
			text:       "no route for https://login.example.com?SECRETkey see " + helpLink,
			want:       "no route for https://login.example.com see " + helpLink,
		},
		"query value alone": {
			requestURL: "https://login.example.com/token?key=SECRET%2Fkey",
			text:       "unknown key SECRET/key or SECRET%2Fkey",
			want:       "unknown key [redacted] or [redacted]",
		},
		"query value in a help link": {
			requestURL: "https://login.example.com?key=SECRETkey",
			text:       helpLink + "&key=SECRETkey",
			want:       "https://login.example.com",
		},
		"query values of 5 and 6 characters": {
			requestURL: "https://login.example.com?a=12345&b=SECRET",
			text:       "error 12345 for SECRET",
			want:       "error 12345 for [redacted]",
		},
		"version number": {
			requestURL: "https://login.example.com?v=2",
			text:       "error 70022 for https://login.example.com?v=2 see https://login.example.com/2/error",
			want:       "error 70022 for https://login.example.com?v=2 see https://login.example.com/2/error",
		},
		"password": {
			requestURL: "https://user:SECRETpassword@login.example.com/",
			text:       "unknown user:SECRETpassword",
			want:       "unknown user:[redacted]",
		},
		"short password": {
			requestURL: "https://u:abc@login.example.com/",
			text:       "unknown u:abc or " + base64.StdEncoding.EncodeToString([]byte("u:abc")),
			want:       "unknown u:[redacted] or [redacted]",
		},
		"password that is a part of the host": {
			requestURL: "https://user:SecretLabel@secretlabel.example.com/api/hook",
			text:       "no route for https://secretlabel.example.com/api/hook or SecretLabel.example.com/api/hook or https://SecretLabel.example.com/",
			want:       "no route for [redacted] or [redacted] or [redacted]",
		},
		"password in an Authorization header": {
			requestURL: "https://user:SECRETpassword@login.example.com/",
			text:       "unknown Basic " + base64.StdEncoding.EncodeToString([]byte("user:SECRETpassword")),
			want:       "unknown Basic [redacted]",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, ServerText(tt.text, newRequest(t, tt.requestURL)))
		})
	}
}

// TestServerTextAuthorization verifies that the credentials in the Authorization header
// are removed from text. A password is removed on its own too, whatever its length.
func TestServerTextAuthorization(t *testing.T) {
	t.Parallel()

	basic := func(password string) string {
		return base64.StdEncoding.EncodeToString([]byte("user:" + password))
	}

	// tests lists header values with a text and the result it gives.
	tests := map[string]struct {
		header string
		text   string
		want   string
	}{
		"bearer token": {
			header: "Bearer SECRETtoken",
			text:   "unknown Bearer SECRETtoken",
			want:   "unknown Bearer [redacted]",
		},
		"key with another scheme": {
			header: "GenieKey SECRETkey",
			text:   "key SECRETkey is disabled",
			want:   "key [redacted] is disabled",
		},
		"basic credentials": {
			header: "Basic " + basic("SECRETpassword"),
			text:   "unknown " + basic("SECRETpassword") + " or user:SECRETpassword",
			want:   "unknown [redacted] or user:[redacted]",
		},
		"token that is a part of the host": {
			header: "Bearer secretlabel",
			text:   "no route for https://secretlabel.example.com/api/hook or secretlabel.example.com/api/hook",
			want:   "no route for [redacted] or [redacted]",
		},
		"basic credentials with a short password": {
			header: "Basic " + basic("abc"),
			text:   "unknown user:abc or " + basic("abc"),
			want:   "unknown user:[redacted] or [redacted]",
		},
		"basic credentials without a password": {
			header: "Basic " + basic(""),
			text:   "unknown user: or " + basic(""),
			want:   "unknown user: or [redacted]",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			req := newRequest(t, "https://secretlabel.example.com/api/hook")
			req.Header.Set("Authorization", tt.header)

			assert.Equal(t, tt.want, ServerText(tt.text, req))
		})
	}
}

// TestServerTextForm verifies that text is put on one line and cut to 500 characters.
// The cut must come after the redaction, because a credential that is cut would not be
// found.
func TestServerTextForm(t *testing.T) {
	t.Parallel()

	// tests lists texts with the result each one gives.
	tests := map[string]struct {
		text string
		want string
	}{
		"empty":                     {text: "", want: ""},
		"nothing printable":         {text: " \n\t\x07 ", want: ""},
		"line breaks and tabs":      {text: "Invalid\r\nForm\tBody\n", want: "Invalid Form Body"},
		"space around the text":     {text: "\n  Invalid Form Body  \n", want: "Invalid Form Body"},
		"bidirectional override":    {text: "Unknown\u202eWebhook", want: "Unknown Webhook"},
		"at the limit":              {text: strings.Repeat("é", 500), want: strings.Repeat("é", 500)},
		"over the limit":            {text: strings.Repeat("é", 501), want: strings.Repeat("é", 494) + " [...]"},
		"far over the limit":        {text: strings.Repeat("é", 5000), want: strings.Repeat("é", 494) + " [...]"},
		"credential at the limit":   {text: strings.Repeat("a", 480) + testSecret, want: strings.Repeat("a", 480) + "[redacted]"},
		"credential past the limit": {text: strings.Repeat("a", 490) + testSecret, want: strings.Repeat("a", 490) + "[redacted]"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, ServerText(tt.text, newRequest(t, "https://example.com/"), testSecret))
		})
	}
}

// TestServerTextSpaceInPath verifies that the host stays when the path of the request's
// address has white space in it. A path of white space alone is not a credential.
func TestServerTextSpaceInPath(t *testing.T) {
	t.Parallel()

	req := newRequest(t, "https://example.com/SECRET%20%20path")
	assert.Equal(t, "no route example.com/[redacted] or EXAMPLE.com/[redacted]",
		ServerText("no route example.com/SECRET\tpath or EXAMPLE.com/SECRET  path", req))
	assert.Equal(t, "no route example.com/[redacted]", ServerText("no route example.com%2FSECRET%20%20path", req))

	assert.Equal(t, "see example.com/help", ServerText("see example.com/help", newRequest(t, "https://example.com/%20")))
}

// TestServerTextSpaceInHostCredential verifies that the host goes when it repeats a
// credential, even one that has white space beside the name. White space alone is not a
// credential, so the host then stays.
func TestServerTextSpaceInHostCredential(t *testing.T) {
	t.Parallel()

	const text = "no route example.com/SECRETpath"

	req := newRequest(t, "https://example.com/SECRETpath")

	assert.Equal(t, "no route [redacted]", ServerText(text, req, "example.com\t"))
	assert.Equal(t, "no route example.com/[redacted]", ServerText(text, req, "\t"))
}

// TestServerTextSpaceCredential verifies that a credential of white space alone is
// removed where the text writes it with escapes.
func TestServerTextSpaceCredential(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "bad password [redacted] here", ServerText("bad password %09%20 here", nil, "\t "))
}

// TestServerTextLongestForm verifies that the longest spelling of a credential is
// removed when another credential is the start of it, even one that is longer itself.
func TestServerTextLongestForm(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "token [redacted] is wrong", ServerText("token SECRET%20b is wrong", nil, "SECRET b", "SECRET%20"))
	assert.Equal(t, "token [redacted] is wrong", ServerText("token SECRET b  cd is wrong", nil, "SECRET  b  c", "SECRET b cd"))
	assert.Equal(t, "token [redacted] is wrong", ServerText("token SECRET\npass is wrong", nil, "SECRET", "SECRET pass"))
}

// TestServerTextFoldedCredential verifies that a credential with a space in it is
// removed when the text has other white space there. The text shows one space for it,
// which would complete the credential. That holds where the text is cut too.
// An invalid byte is shown as U+FFFD, which can complete a credential in the same way.
func TestServerTextFoldedCredential(t *testing.T) {
	t.Parallel()

	start := strings.Repeat("a", 490)
	assert.Equal(t, start+"[redacted]", ServerText(start+"SECRET\npass word", nil, "SECRET pass word"))

	// The text can complete a character that is cut off at the end of the credential.
	assert.Equal(t, "bad token [redacted]é", ServerText("bad token SECRET\xc3\xa9", nil, "SECRET\xc3"))

	// A URL can hold the credential with an escaped line break.
	assert.Equal(t, "see https://help.example.com", ServerText("see https://help.example.com/?q=SECRET%0Apass", nil, "SECRET pass"))

	// tests lists credentials with a text that spells each one with other white space.
	tests := map[string]struct {
		secret string
		text   string
	}{
		"line break":           {secret: "SECRET pass word", text: "SECRET\r\npass word"},
		"indented line":        {secret: "SECRET pass word", text: "SECRET pass \n\t word"},
		"two spaces":           {secret: "SECRET pass word", text: "SECRET  pass  word"},
		"no-break space":       {secret: "SECRET pass word", text: "SECRET\u00a0pass word"},
		"one space for two":    {secret: "SECRET  pass", text: "SECRET pass"},
		"space at the end":     {secret: "SECRET ", text: "SECRET\t"},
		"tab and JSON escapes": {secret: `SECRET "pass"`, text: "SECRET\t" + `\"pass\"`},
		"invalid byte":         {secret: "SECRET\ufffdpass", text: "SECRET\xffpass"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, "wrong password [redacted] try again",
				ServerText("wrong  password "+tt.text+" try again", newRequest(t, "https://example.com/"), tt.secret))
		})
	}
}

// TestServerTextWithoutCredentials verifies that text stays whole when no credential is
// known. Neither may a request without a URL or a header fail.
func TestServerTextWithoutCredentials(t *testing.T) {
	t.Parallel()

	const text = "see https://login.example.com/error?code=70008"

	assert.Equal(t, text, ServerText(text, newRequest(t, "https://login.example.com/")))
	assert.Equal(t, text, ServerText(text, &http.Request{URL: &url.URL{}}, ""))
	assert.Equal(t, text, ServerText(text, nil, "\t"))
}

// TestServerTextWithoutRequest verifies that only a passed credential is removed when
// there is no request, and that all other text stays.
func TestServerTextWithoutRequest(t *testing.T) {
	t.Parallel()

	const text = "5.7.8 Wrong password " + testSecret + ", see https://mail.example.com/help"

	assert.Equal(t, "5.7.8 Wrong password [redacted], see https://mail.example.com/help", ServerText(text, nil, testSecret))
	assert.Equal(t, text, ServerText(text, nil))
}

// TestRedactedErrorChainHidesCause verifies that no error reachable through the
// exposed chain carries the original cause or its message, while sentinel
// matching, Timeout and Temporary keep working.
func TestRedactedErrorChainHidesCause(t *testing.T) {
	t.Parallel()

	cause := fmt.Errorf("redirect to https://hooks.example.invalid/%s refused: %w", testSecret, context.DeadlineExceeded)

	err := URLError(&url.Error{Op: http.MethodGet, URL: "https://api.example.com/", Err: cause})

	for _, chained := range errorChain(err) {
		assert.NotContains(t, chained.Error(), testSecret)
		assert.NotEqual(t, cause, chained, "the original cause must not be reachable")
	}

	require.ErrorIs(t, err, context.DeadlineExceeded)

	urlErr, ok := errors.AsType[*url.Error](err)
	require.True(t, ok)
	assert.True(t, urlErr.Timeout())
}

// replyError returns the error of a GET request whose connection leads to serve.
//
// Parameters:
//   - t: the test, which closes the client's idle connections when it ends.
//   - transport: the transport to send through. Its DialContext is replaced.
//   - target: the URL to request.
//   - serve: answers the request on the server's end of the connection, which
//     is closed when it returns.
//
// Returns:
//   - error: the error from the HTTP client.
func replyError(t *testing.T, transport *http.Transport, target string, serve func(server net.Conn)) error {
	t.Helper()

	transport.DialContext = func(context.Context, string, string) (net.Conn, error) {
		conn, server := net.Pipe()

		go func() {
			defer func() { _ = server.Close() }()

			serve(server)
		}()

		return conn, nil
	}

	client := &http.Client{Transport: transport}
	t.Cleanup(client.CloseIdleConnections)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, target, http.NoBody)
	require.NoError(t, err)

	res, err := client.Do(req)
	if err == nil {
		require.NoError(t, res.Body.Close())
	}

	return err
}

// errorChain returns every error reachable from err through Unwrap.
//
// Parameters:
//   - err: the error to walk.
//
// Returns:
//   - []error: err and every error it wraps, depth first.
func errorChain(err error) []error {
	if err == nil {
		return nil
	}

	chain := []error{err}

	switch wrapped := err.(type) {
	case interface{ Unwrap() error }:
		chain = append(chain, errorChain(wrapped.Unwrap())...)
	case interface{ Unwrap() []error }:
		for _, inner := range wrapped.Unwrap() {
			chain = append(chain, errorChain(inner)...)
		}
	}

	return chain
}

package oauthredact

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

// Values of the token requests in these tests.
const (
	// testClientID is the OAuth2 client ID, which errors may show.
	testClientID = "client"
	// testSecret is a credential that must never appear in an error.
	testSecret = "SECRETrefresh"
	// testTokenURL is a token URL whose path must never appear in an error.
	testTokenURL = "https://login.example.com/SECRETtenant/token"
)

// requestToken sends a refresh token request to a server and returns its error.
//
// Parameters:
//   - t: the test.
//   - handler: the server's reply.
//
// Returns:
//   - error: the error golang.org/x/oauth2 returned.
func requestToken(t *testing.T, handler http.HandlerFunc) error {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	conf := oauth2.Config{
		ClientID:     testClientID,
		ClientSecret: testSecret,
		Endpoint:     oauth2.Endpoint{TokenURL: server.URL + "/" + testSecret, AuthStyle: oauth2.AuthStyleInParams},
	}
	ctx := context.WithValue(t.Context(), oauth2.HTTPClient, server.Client())

	_, err := conf.TokenSource(ctx, &oauth2.Token{RefreshToken: testSecret}).Token()
	require.Error(t, err)

	return err
}

// TestTokenErrorReply verifies the message for refused requests whose reply repeats a
// credential or the token URL, and that the rest of a provider's own error stays.
// errors.As finds the original error for each of them.
func TestTokenErrorReply(t *testing.T) {
	t.Parallel()

	const helpLink = "https://login.example.com/error?code=70008"

	// tests lists replies with the message each one gives.
	tests := []struct {
		name   string
		body   string
		want   string
		status int
	}{
		{
			name:   "page",
			body:   "<html>refresh_token=" + testSecret + "</html>",
			want:   "oauth2: cannot fetch token: 502 Bad Gateway",
			status: http.StatusBadGateway,
		},
		{
			name:   "error in another format",
			body:   `{"message":"unknown token ` + testSecret + `"}`,
			want:   "oauth2: cannot fetch token: 401 Unauthorized",
			status: http.StatusUnauthorized,
		},
		{
			name:   "status without a text",
			body:   testSecret,
			want:   "oauth2: cannot fetch token: 599",
			status: 599,
		},
		{
			name:   "provider error",
			body:   `{"error":"invalid_grant","error_description":"Token has expired.","error_uri":"` + helpLink + `"}`,
			want:   `oauth2: "invalid_grant" "Token has expired." "` + helpLink + `"`,
			status: http.StatusBadRequest,
		},
		{
			name:   "code with nothing printable",
			body:   `{"error":"\u200b","error_description":"unknown ` + testSecret + `"}`,
			want:   "oauth2: cannot fetch token: 400 Bad Request",
			status: http.StatusBadRequest,
		},
		{
			name:   "code with a credential",
			body:   `{"error":"unknown_` + testSecret + `"}`,
			want:   `oauth2: "unknown_[redacted]"`,
			status: http.StatusBadRequest,
		},
		{
			name:   "description with a credential and the token URL",
			body:   `{"error":"invalid_request","error_description":"No ` + testSecret + ` at ` + testTokenURL + `. See ` + helpLink + `"}`,
			want:   `oauth2: "invalid_request" "No [redacted] at https://login.example.com See ` + helpLink + `"`,
			status: http.StatusBadRequest,
		},
		{
			name:   "help link with a credential",
			body:   `{"error":"invalid_grant","error_uri":"` + helpLink + `&refresh_token=` + testSecret + `"}`,
			want:   `oauth2: "invalid_grant" "https://login.example.com"`,
			status: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := requestToken(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			})

			redacted := TokenError(err, testTokenURL, testClientID, testSecret)

			require.EqualError(t, redacted, tt.want)

			found, ok := errors.AsType[*oauth2.RetrieveError](redacted)
			require.True(t, ok)
			assert.Same(t, err, found)
		})
	}
}

// TestTokenErrorMissedCode verifies that the provider's code and description stay in the
// message when golang.org/x/oauth2 does not read them from the reply, and that
// errors.As finds an error with that code.
func TestTokenErrorMissedCode(t *testing.T) {
	t.Parallel()

	// tests lists replies by the reason their code is missed.
	tests := map[string]struct {
		contentType string
		body        string
	}{
		"JSON sent as text": {
			contentType: "text/plain; charset=utf-8",
			body:        `{"error":"invalid_grant","error_description":"Token has expired."}`,
		},
		"member of another type": {
			contentType: "application/json",
			body:        `{"error":"invalid_grant","error_description":"Token has expired.","expires_in":"never"}`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := requestToken(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", tt.contentType)
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, tt.body)
			})
			require.ErrorContains(t, err, "cannot fetch token", "the package must miss the code")

			redacted := TokenError(err, testTokenURL, testClientID, testSecret)

			require.EqualError(t, redacted, `oauth2: "invalid_grant" "Token has expired."`)

			found, ok := errors.AsType[*oauth2.RetrieveError](redacted)
			require.True(t, ok)
			assert.Equal(t, "invalid_grant", found.ErrorCode)
			assert.Equal(t, http.StatusBadRequest, found.Response.StatusCode)
		})
	}
}

// TestTokenErrorBasicCredentials verifies that the credentials of the Authorization
// header stay out of a provider's own error, whether it repeats them in the code, the
// description or the help link. The header holds the client's credentials or those in
// the token URL.
func TestTokenErrorBasicCredentials(t *testing.T) {
	t.Parallel()

	const (
		clientID     = "client/1"
		clientSecret = "SECRET/client"
	)

	// tests lists where the client's credentials are sent, with the user information
	// of the token URL and the credentials the header must hold.
	tests := map[string]struct {
		userInfo string
		header   string
		style    oauth2.AuthStyle
	}{
		"client": {
			header: "client%2F1:SECRET%2Fclient",
			style:  oauth2.AuthStyleInHeader,
		},
		"token URL": {
			userInfo: "gateway:SECRETpassword@",
			header:   "gateway:SECRETpassword",
			style:    oauth2.AuthStyleInParams,
		},
		"token URL after the client": {
			userInfo: "gateway:SECRETpassword@",
			header:   "gateway:SECRETpassword",
			style:    oauth2.AuthStyleAutoDetect,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var sent string

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				sent = strings.TrimPrefix(r.Header.Get("Authorization"), "Basic ")

				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, `{"error":"invalid_client `+sent+`","error_description":"Unknown `+sent+
					` in Authorization: Basic `+sent+`","error_uri":"https://help.example.com/?auth=`+url.QueryEscape("Basic "+sent)+`"}`)
			}))
			t.Cleanup(server.Close)

			tokenURL := strings.Replace(server.URL, "://", "://"+tt.userInfo, 1) + "/token"
			conf := oauth2.Config{
				ClientID:     clientID,
				ClientSecret: clientSecret,
				Endpoint:     oauth2.Endpoint{TokenURL: tokenURL, AuthStyle: tt.style},
			}
			ctx := context.WithValue(t.Context(), oauth2.HTTPClient, server.Client())

			_, err := conf.TokenSource(ctx, &oauth2.Token{RefreshToken: testSecret}).Token()

			header, decodeErr := base64.StdEncoding.DecodeString(sent)
			require.NoError(t, decodeErr)
			require.Equal(t, tt.header, string(header))

			require.EqualError(t, TokenError(err, tokenURL, clientID, clientSecret, testSecret),
				`oauth2: "invalid_client [redacted]" "Unknown [redacted] in Authorization: Basic [redacted]" "https://help.example.com"`)
		})
	}
}

// TestTokenErrorReasonPhrase verifies that the message leaves out the server's own
// status text, and that unwrapping the error does not reach the reply.
func TestTokenErrorReasonPhrase(t *testing.T) {
	t.Parallel()

	err := TokenError(&oauth2.RetrieveError{
		Response: &http.Response{Status: "403 " + testSecret, StatusCode: http.StatusForbidden},
		Body:     []byte(testSecret),
	}, testTokenURL, testClientID, testSecret)

	require.EqualError(t, err, "oauth2: cannot fetch token: 403 Forbidden")
	require.NoError(t, errors.Unwrap(err))

	_, ok := errors.AsType[*url.Error](err)
	assert.False(t, ok)
}

// TestTokenErrorUnreadableReply verifies that the error leaves out a credential when
// the server repeats it where net/http cannot parse the reply or where the token
// cannot be decoded.
func TestTokenErrorUnreadableReply(t *testing.T) {
	t.Parallel()

	// tests lists replies with a part of the message each one gives.
	tests := map[string]struct {
		reply string
		want  string
	}{
		"malformed header": {
			reply: "HTTP/1.1 200 OK\r\n" + testSecret + "\r\n\r\n",
			want:  "malformed MIME header",
		},
		"malformed trailer": {
			reply: "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n2\r\n{}\r\n0\r\n" + testSecret + "\r\n\r\n",
			want:  "malformed MIME header",
		},
		"text for a number": {
			reply: "HTTP/1.1 200 OK\r\nConnection: close\r\n\r\n" + `{"expires_in":"` + testSecret + `"}`,
			want:  `cannot unmarshal string "[redacted]"`,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := TokenError(requestToken(t, func(w http.ResponseWriter, r *http.Request) {
				// Closing a connection with unread data can lose the reply.
				_, _ = io.Copy(io.Discard, r.Body)

				conn, _, err := http.NewResponseController(w).Hijack()
				if !assert.NoError(t, err) {
					return
				}

				_, _ = io.WriteString(conn, tt.reply)
				_ = conn.Close()
			}), testTokenURL, testClientID, testSecret)

			require.ErrorContains(t, err, tt.want)
			assert.NotContains(t, err.Error(), testSecret)
		})
	}
}

// TestTokenErrorRequestError verifies that a failure to send the request or to read
// the reply hides the path of the token URL and keeps its cause. An HTTP client's
// own token error inside it does not count as the provider's.
func TestTokenErrorRequestError(t *testing.T) {
	t.Parallel()

	timeout := TokenError(&url.Error{Op: "Post", URL: testTokenURL, Err: context.DeadlineExceeded}, testTokenURL, testClientID, testSecret)
	require.EqualError(t, timeout, `Post "https://login.example.com": context deadline exceeded`)
	require.ErrorIs(t, timeout, context.DeadlineExceeded)

	read := TokenError(fmt.Errorf("reading %s failed: %w", testTokenURL, io.ErrUnexpectedEOF), testTokenURL, testClientID, testSecret)
	require.EqualError(t, read, "reading https://login.example.com failed: unexpected EOF")
	require.ErrorIs(t, read, io.ErrUnexpectedEOF)

	nested := TokenError(&url.Error{Op: "Post", URL: testTokenURL, Err: &oauth2.RetrieveError{ErrorCode: "invalid_client"}}, testTokenURL, testClientID, testSecret)
	require.EqualError(t, nested, `Post "https://login.example.com": oauth2: "invalid_client"`)
}

// TestTokenErrorInvalidURL verifies that the credentials are removed from a provider's
// error even when the token URL does not parse.
func TestTokenErrorInvalidURL(t *testing.T) {
	t.Parallel()

	refused := &oauth2.RetrieveError{ErrorCode: "invalid_client", ErrorDescription: "unknown secret " + testSecret}

	require.EqualError(t, TokenError(refused, "://", testClientID, testSecret), `oauth2: "invalid_client" "unknown secret [redacted]"`)
}

// TestTokenErrorNothing verifies that an error without credentials and a nil error
// are returned as they are.
func TestTokenErrorNothing(t *testing.T) {
	t.Parallel()

	plain := errors.New("oauth2: server response missing access_token")

	assert.Same(t, plain, TokenError(plain, testTokenURL, testClientID, testSecret))
	require.NoError(t, TokenError(nil, testTokenURL, testClientID, testSecret))
}

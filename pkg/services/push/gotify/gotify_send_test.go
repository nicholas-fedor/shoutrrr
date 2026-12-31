package gotify

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	typesmocks "github.com/nicholas-fedor/shoutrrr/pkg/types/mocks"
	"github.com/nicholas-fedor/shoutrrr/pkg/util/jsonclient"
)

// testRequest is the message request the send tests post.
var testRequest = &MessageRequest{Message: "Hello", Title: "Backup", Priority: new(5)}

// TestSendRequest verifies that a send posts JSON to the config's message URL.
// Header authentication puts the token in the X-Gotify-Key header. Otherwise
// the token goes in the query. A created message is a success.
func TestSendRequest(t *testing.T) {
	t.Parallel()

	// tests lists service URLs with the URL and headers each request should
	// carry.
	tests := []struct {
		wantHeader http.Header
		name       string
		serviceURL string
		wantURL    string
	}{
		{
			name:       "token in a header",
			serviceURL: testServiceURL,
			wantURL:    testEndpoint,
			wantHeader: http.Header{"Content-Type": {"application/json"}, "X-Gotify-Key": {testToken}},
		},
		{
			name:       "token in the query",
			serviceURL: testServiceURL + "?useheader=no",
			wantURL:    testEndpoint + "?token=" + testToken,
			wantHeader: http.Header{"Content-Type": {"application/json"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newTestService(t, tt.serviceURL)

			var got *http.Request

			client := typesmocks.NewMockHTTPClient(t)
			client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
				got = req

				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(sentBody))}, nil
			}).Once()

			require.NoError(t, service.sendRequest(t.Context(), client, service.Config, testRequest))

			body, err := io.ReadAll(got.Body)
			require.NoError(t, err)
			assert.Equal(t, http.MethodPost, got.Method)
			assert.Equal(t, tt.wantURL, got.URL.String())
			assert.Equal(t, tt.wantHeader, got.Header)
			assert.JSONEq(t, `{"message":"Hello","title":"Backup","priority":5}`, string(body))
		})
	}
}

// TestSendRequestErrorResponses verifies the error for each failed response.
// A status outside 200 to 299, a redirect included, gives
// [jsonclient.ErrUnexpectedStatus]. The server's error follows when the body of
// an error status has one, also in a body over [httpbody.MaxSize]. A success
// body that is not JSON gives the decoding error. Every error wraps
// [ErrSendFailed].
func TestSendRequestErrorResponses(t *testing.T) {
	t.Parallel()

	// tests lists responses with the error each should produce, after the
	// ErrSendFailed text.
	tests := []struct {
		wantErr   error
		name      string
		wantError string
		response  cannedResponse
	}{
		{
			name:      "client error response",
			response:  cannedResponse{statusCode: http.StatusUnauthorized, body: unauthorizedBody},
			wantErr:   jsonclient.ErrUnexpectedStatus,
			wantError: "got unexpected HTTP status: 401 Unauthorized: server responded with Unauthorized (401): you need to provide a valid access token or user credentials to access this api",
		},
		{
			name:      "bad request response",
			response:  cannedResponse{statusCode: http.StatusBadRequest, body: `{"error":"Bad Request","errorCode":400,"errorDescription":"Field 'message' is required"}`},
			wantErr:   jsonclient.ErrUnexpectedStatus,
			wantError: "got unexpected HTTP status: 400 Bad Request: server responded with Bad Request (400): Field 'message' is required",
		},
		{
			name:      "server error response",
			response:  cannedResponse{statusCode: http.StatusInternalServerError, body: `{"error":"Internal Server Error","errorCode":500,"errorDescription":"database is locked"}`},
			wantErr:   jsonclient.ErrUnexpectedStatus,
			wantError: "got unexpected HTTP status: 500 Internal Server Error: server responded with Internal Server Error (500): database is locked",
		},
		{
			name:      "client status without an error body",
			response:  cannedResponse{statusCode: http.StatusNotFound, body: "404 page not found"},
			wantErr:   jsonclient.ErrUnexpectedStatus,
			wantError: "got unexpected HTTP status: 404 Not Found",
		},
		{
			name:      "server status without an error body",
			response:  cannedResponse{statusCode: http.StatusBadGateway, body: "<html>Bad Gateway</html>"},
			wantErr:   jsonclient.ErrUnexpectedStatus,
			wantError: "got unexpected HTTP status: 502 Bad Gateway",
		},
		{
			name:      "JSON body without an error",
			response:  cannedResponse{statusCode: http.StatusBadRequest, body: `{}`},
			wantErr:   jsonclient.ErrUnexpectedStatus,
			wantError: "got unexpected HTTP status: 400 Bad Request",
		},
		{
			name:      "redirect with a success body",
			response:  cannedResponse{statusCode: http.StatusTemporaryRedirect, body: sentBody},
			wantErr:   jsonclient.ErrUnexpectedStatus,
			wantError: "got unexpected HTTP status: 307 Temporary Redirect",
		},
		{
			name:      "redirect with an error body",
			response:  cannedResponse{statusCode: http.StatusTemporaryRedirect, body: unauthorizedBody},
			wantErr:   jsonclient.ErrUnexpectedStatus,
			wantError: "got unexpected HTTP status: 307 Temporary Redirect",
		},
		{
			name:      "success body not JSON",
			response:  cannedResponse{statusCode: http.StatusOK, body: "OK"},
			wantError: "jsontext: invalid character 'O' at start of value",
		},
		{
			name:      "oversized success body not JSON",
			response:  cannedResponse{statusCode: http.StatusOK, body: "<html>" + strings.Repeat(" ", httpbody.MaxSize)},
			wantError: "jsontext: invalid character '<' at start of value",
		},
		{
			name:      "oversized success body of whitespace",
			response:  cannedResponse{statusCode: http.StatusOK, body: strings.Repeat(" ", httpbody.MaxSize+1) + "<html>"},
			wantError: "jsontext: read error: response body is too large: more than 1048576 bytes",
		},
		{
			name: "oversized server error response",
			response: cannedResponse{
				statusCode: http.StatusInternalServerError,
				body:       `{"error":"Internal Server Error","errorCode":500,"errorDescription":"database is locked"}` + strings.Repeat(" ", httpbody.MaxSize),
			},
			wantErr:   httpbody.ErrTooLarge,
			wantError: "got unexpected HTTP status: 500 Internal Server Error: response body is too large: more than 1048576 bytes: server responded with Internal Server Error (500): database is locked",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newTestService(t, testServiceURL)
			client, _ := newRecordingClient(t, tt.response)

			err := service.sendRequest(t.Context(), client, service.Config, testRequest)

			require.ErrorIs(t, err, ErrSendFailed)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			}

			if tt.wantError != "" {
				assert.EqualError(t, err, ErrSendFailed.Error()+": "+tt.wantError)
			}
		})
	}
}

// TestSendRequestOversizedReply verifies that a send counts as sent when
// Gotify's copy of the message makes its reply larger than [httpbody.MaxSize].
func TestSendRequestOversizedReply(t *testing.T) {
	t.Parallel()

	service := newTestService(t, testServiceURL)
	client, _ := newRecordingClient(t, cannedResponse{
		statusCode: http.StatusOK,
		body:       `{"id":1,"message":"` + strings.Repeat("a", httpbody.MaxSize) + `"}`,
	})

	require.NoError(t, service.sendRequest(t.Context(), client, service.Config, testRequest))
}

// TestSendRequestCutOffReply verifies how sendRequest treats a reply whose body breaks off.
// A success status counts as sent, because Gotify reports every failure with an
// error status. An error status and a page that is not JSON fail. The error for an
// error status wraps the read error, also after the whole Gotify error was read.
func TestSendRequestCutOffReply(t *testing.T) {
	t.Parallel()

	// tests lists what each reply holds before its body breaks off.
	tests := []struct {
		name       string
		body       string
		statusCode int
		wantErr    bool
	}{
		{name: "success before any byte", statusCode: http.StatusOK, body: ""},
		{name: "success inside the reply", statusCode: http.StatusOK, body: `{"id":1,`},
		{name: "success status with an HTML page", statusCode: http.StatusOK, body: "<html>", wantErr: true},
		{name: "error status", statusCode: http.StatusInternalServerError, body: `{"id":1,`, wantErr: true},
		{name: "error status after the whole error", statusCode: http.StatusUnauthorized, body: unauthorizedBody, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := typesmocks.NewMockHTTPClient(t)
			client.EXPECT().Do(mock.Anything).Return(&http.Response{
				StatusCode: tt.statusCode,
				Status:     http.StatusText(tt.statusCode),
				Body:       io.NopCloser(io.MultiReader(strings.NewReader(tt.body), iotest.ErrReader(io.ErrUnexpectedEOF))),
			}, nil).Once()

			service := newTestService(t, testServiceURL)

			err := service.sendRequest(t.Context(), client, service.Config, testRequest)
			if !tt.wantErr {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, ErrSendFailed)

			if tt.statusCode != http.StatusOK {
				require.ErrorIs(t, err, jsonclient.ErrUnexpectedStatus)
				require.ErrorIs(t, err, io.ErrUnexpectedEOF)
			}
		})
	}
}

// TestSendRequestFailures verifies that each of these failures fails the send
// with [ErrSendFailed]:
//   - a transport error
//   - a request that cannot be built
//   - a request that cannot be encoded
//
// The error of a transport failure or an unbuildable request leaves out the
// token.
func TestSendRequestFailures(t *testing.T) {
	t.Parallel()

	t.Run("transport error", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, testServiceURL)
		client, _ := newRecordingClient(t, cannedResponse{err: errTransport})

		err := service.sendRequest(t.Context(), client, service.Config, testRequest)

		require.ErrorIs(t, err, ErrSendFailed)
		require.ErrorIs(t, err, errTransport)
		assert.NotContains(t, err.Error(), testToken)
	})

	t.Run("unparsable URL", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, testServiceURL+"?useheader=no")
		service.Config.Host = "bad host"
		// The mock has no expectations, so a request fails the test.
		client := typesmocks.NewMockHTTPClient(t)

		err := service.sendRequest(t.Context(), client, service.Config, testRequest)

		require.ErrorIs(t, err, ErrSendFailed)

		_, isURLErr := errors.AsType[*url.Error](err)
		require.True(t, isURLErr, "error %v is not a *url.Error", err)
		assert.NotContains(t, err.Error(), testToken)
	})

	t.Run("request not JSON", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, testServiceURL)
		// The mock has no expectations, so a request fails the test.
		client := typesmocks.NewMockHTTPClient(t)
		request := &MessageRequest{Message: "Hello", Extras: map[string]any{"channel": make(chan int)}}

		require.ErrorIs(t, service.sendRequest(t.Context(), client, service.Config, request), ErrSendFailed)
	})
}

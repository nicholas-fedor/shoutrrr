package watchgoose

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/internal/meta"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	"github.com/nicholas-fedor/shoutrrr/pkg/types/mocks"
)

// capturedRequest records the parts of a request that an HTTP client received.
type capturedRequest struct {
	// method is the request method.
	method string
	// url is the full request URL.
	url string
	// contentType is the request's Content-Type header.
	contentType string
	// userAgent is the request's User-Agent header.
	userAgent string
	// body is the request body.
	body string
}

// reply is the answer a test client gives to a ping.
type reply struct {
	// contentType is the reply's Content-Type header.
	contentType string
	// body is the reply's body.
	body string
	// statusCode is the reply's status code.
	statusCode int
}

// failingBody is a reply body that cannot be read.
type failingBody struct{}

// okReply is the answer Watchgoose gives to a ping it accepts.
var okReply = reply{statusCode: http.StatusOK, contentType: "text/plain; charset=utf-8", body: "OK"}

// errTransport is the transport failure returned by the failing HTTP client.
var errTransport = errors.New("transport failure")

// errBodyRead is the error a failing reply body returns.
var errBodyRead = errors.New("reply body failed")

// Close closes nothing.
//
// Returns:
//   - error: always nil.
func (failingBody) Close() error {
	return nil
}

// Read fails every read.
//
// Returns:
//   - int: always 0.
//   - error: the read failure.
func (failingBody) Read([]byte) (int, error) {
	return 0, errBodyRead
}

// response builds the HTTP response of a reply.
//
// Returns:
//   - *http.Response: the response, with the status line of the status code,
//     such as "404 Not Found".
func (r reply) response() *http.Response {
	return &http.Response{
		Status:     strconv.Itoa(r.statusCode) + " " + http.StatusText(r.statusCode),
		StatusCode: r.statusCode,
		Header:     http.Header{"Content-Type": {r.contentType}},
		Body:       io.NopCloser(strings.NewReader(r.body)),
	}
}

// newRespondingClient returns a mock HTTP client that expects one request,
// records it, and answers with a reply.
//
// Parameters:
//   - t: the test that owns the mock.
//   - answer: the reply.
//
// Returns:
//   - *mocks.MockHTTPClient: the client.
//   - *capturedRequest: the request, filled in once the client receives it.
func newRespondingClient(t *testing.T, answer reply) (*mocks.MockHTTPClient, *capturedRequest) {
	t.Helper()

	captured := &capturedRequest{}
	client := mocks.NewMockHTTPClient(t)
	client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
		requestBody, err := io.ReadAll(req.Body)
		require.NoError(t, err)

		*captured = capturedRequest{
			method:      req.Method,
			url:         req.URL.String(),
			contentType: req.Header.Get("Content-Type"),
			userAgent:   req.Header.Get("User-Agent"),
			body:        string(requestBody),
		}

		return answer.response(), nil
	}).Once()

	return client, captured
}

// newTestService returns a service initialized from rawURL that logs to the
// test output.
//
// Parameters:
//   - tb: the test or benchmark.
//   - rawURL: the service URL.
//
// Returns:
//   - *Service: the service.
func newTestService(tb testing.TB, rawURL string) *Service {
	tb.Helper()

	service := &Service{}
	require.NoError(tb, service.Initialize(parseTestURL(tb, rawURL), log.New(tb.Output(), "", 0)))

	return service
}

// TestGetID verifies that the service identifies itself by its scheme.
func TestGetID(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "watchgoose", (&Service{}).GetID())
}

// TestInitialize verifies that Initialize keeps the config of a URL it reads.
// A URL it rejects leaves the service without a config. A later send then
// cannot use the config of an earlier URL.
func TestInitialize(t *testing.T) {
	t.Parallel()

	service := &Service{}

	require.NoError(t, service.Initialize(parseTestURL(t, "watchgoose://"+testUUID+"?state=start"), nil))
	assert.Equal(t, Config{Key: testUUID, State: "start"}, withoutURLKeys(service.Config))

	require.ErrorIs(t, service.Initialize(parseTestURL(t, "watchgoose://"+testPingKey), nil), ErrInvalidUUID)
	assert.Nil(t, service.Config)
	require.ErrorIs(t, service.Send("Message", nil), types.ErrServiceNotInitialized)
}

// TestSend verifies the ping a send makes. It is a POST of plain text to the
// ping URL, with the title as the first line of the body.
func TestSend(t *testing.T) {
	t.Parallel()

	// tests lists sends with the URL and body of the ping each one makes.
	tests := []struct {
		params   *types.Params
		name     string
		rawURL   string
		message  string
		wantURL  string
		wantBody string
	}{
		{
			name:     "check UUID",
			rawURL:   "watchgoose://" + testUUID,
			message:  "backup ok",
			wantURL:  "https://watchgoose.com/ping/" + testUUID,
			wantBody: "backup ok",
		},
		{
			name:     "no message",
			rawURL:   "watchgoose://" + testUUID,
			message:  "",
			wantURL:  "https://watchgoose.com/ping/" + testUUID,
			wantBody: "",
		},
		{
			name:     "title from the URL",
			rawURL:   "watchgoose://" + testUUID + "?title=Nightly+backup",
			message:  "12 GB copied",
			wantURL:  "https://watchgoose.com/ping/" + testUUID,
			wantBody: "Nightly backup\n12 GB copied",
		},
		{
			name:     "title alone",
			rawURL:   "watchgoose://" + testUUID,
			message:  "",
			params:   &types.Params{"title": "Nightly backup"},
			wantURL:  "https://watchgoose.com/ping/" + testUUID,
			wantBody: "Nightly backup",
		},
		{
			name:     "state from the URL",
			rawURL:   "watchgoose://" + testUUID + "?state=start",
			message:  "starting",
			wantURL:  "https://watchgoose.com/ping/" + testUUID + "/start",
			wantBody: "starting",
		},
		{
			name:     "state and run ID from params",
			rawURL:   "watchgoose://" + testUUID + "?state=start",
			message:  "exit status 3",
			params:   &types.Params{"state": "3", "rid": testRunID},
			wantURL:  "https://watchgoose.com/ping/" + testUUID + "/3?rid=" + testRunID,
			wantBody: "exit status 3",
		},
		{
			name:     "ping key and slug that creates the check",
			rawURL:   "watchgoose://" + testPingKey + "/database-backup?create=yes",
			message:  "backup ok",
			wantURL:  "https://watchgoose.com/ping/" + testPingKey + "/database-backup?create=1",
			wantBody: "backup ok",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newTestService(t, tt.rawURL)
			client, captured := newRespondingClient(t, okReply)
			service.SetHTTPClient(client)

			require.NoError(t, service.Send(tt.message, tt.params))

			assert.Equal(t, capturedRequest{
				method:      http.MethodPost,
				url:         tt.wantURL,
				contentType: "text/plain; charset=utf-8",
				userAgent:   meta.UserAgent(),
				body:        tt.wantBody,
			}, *captured)
		})
	}
}

// TestSendLevelState verifies that a message at the Error level sends a fail
// ping. A state from the URL or the params takes precedence, even the default
// one.
func TestSendLevelState(t *testing.T) {
	t.Parallel()

	// tests lists sends with the path that follows the check UUID in the ping
	// URL of each.
	tests := []struct {
		params     *types.Params
		name       string
		query      string
		wantSuffix string
	}{
		{name: "error", params: &types.Params{"level": "error"}, wantSuffix: "/fail"},
		{name: "warning", params: &types.Params{"level": "warning"}, wantSuffix: ""},
		{name: "no level", params: nil, wantSuffix: ""},
		{name: "error with a state in the URL", query: "?state=log", params: &types.Params{"level": "error"}, wantSuffix: "/log"},
		{name: "error with success in the URL", query: "?state=success", params: &types.Params{"level": "error"}, wantSuffix: ""},
		{name: "error with a state param", params: &types.Params{"level": "error", "state": "0"}, wantSuffix: "/0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newTestService(t, "watchgoose://"+testUUID+tt.query)
			client, captured := newRespondingClient(t, okReply)
			service.SetHTTPClient(client)

			require.NoError(t, service.Send("Message", tt.params))
			assert.Equal(t, "https://watchgoose.com/ping/"+testUUID+tt.wantSuffix, captured.url)
		})
	}
}

// TestSendWithoutInitialize verifies that a service built with only its config
// sends as an initialized one does, level mapping included.
func TestSendWithoutInitialize(t *testing.T) {
	t.Parallel()

	service := &Service{Config: &Config{Key: testPingKey, Slug: "db", Title: "T"}}
	client, captured := newRespondingClient(t, okReply)
	service.SetHTTPClient(client)

	require.NoError(t, service.Send("Message", &types.Params{"level": "error"}))
	assert.Equal(t, "https://watchgoose.com/ping/"+testPingKey+"/db/fail", captured.url)
	assert.Equal(t, "T\nMessage", captured.body)
}

// TestSendReplies verifies how a send reads the status of Watchgoose's reply.
// A success status is a sent ping. Any other status fails, quoting the reply
// when it gives a reason.
func TestSendReplies(t *testing.T) {
	t.Parallel()

	// tests lists replies with the error each one gives, or no error for a
	// ping that was sent.
	tests := []struct {
		name    string
		wantErr string
		answer  reply
	}{
		{name: "no content", answer: reply{statusCode: http.StatusNoContent}},
		{
			name:    "not found",
			answer:  reply{statusCode: http.StatusNotFound, contentType: "text/plain; charset=utf-8", body: "not found"},
			wantErr: "watchgoose returned unexpected status: 404 Not Found: not found",
		},
		{
			name:    "error page",
			answer:  reply{statusCode: http.StatusNotFound, contentType: "text/html; charset=utf-8", body: "<!DOCTYPE html><html>"},
			wantErr: "watchgoose returned unexpected status: 404 Not Found",
		},
		{
			name:    "informational status",
			answer:  reply{statusCode: http.StatusSwitchingProtocols, contentType: "text/plain", body: "OK"},
			wantErr: "watchgoose returned unexpected status: 101 Switching Protocols: OK",
		},
		{
			name:    "redirect",
			answer:  reply{statusCode: http.StatusTemporaryRedirect, contentType: "text/plain", body: "OK"},
			wantErr: "watchgoose returned unexpected status: 307 Temporary Redirect: OK",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newTestService(t, "watchgoose://"+testUUID)
			client, _ := newRespondingClient(t, tt.answer)
			service.SetHTTPClient(client)

			err := service.Send("Message", nil)

			if tt.wantErr == "" {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, ErrUnexpectedStatus)
			assert.EqualError(t, err, tt.wantErr)
		})
	}
}

// TestSendUnreadableReply verifies that the status alone decides a ping's
// outcome when the reply's body cannot be read.
func TestSendUnreadableReply(t *testing.T) {
	t.Parallel()

	// tests lists statuses with whether a ping answered so counts as sent.
	tests := []struct {
		name       string
		statusCode int
		wantSent   bool
	}{
		{name: "ok", statusCode: http.StatusOK, wantSent: true},
		{name: "not found", statusCode: http.StatusNotFound, wantSent: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			response := reply{statusCode: tt.statusCode, contentType: "text/plain", body: ""}.response()
			response.Body = failingBody{}

			client := mocks.NewMockHTTPClient(t)
			client.EXPECT().Do(mock.Anything).Return(response, nil).Once()

			service := newTestService(t, "watchgoose://"+testUUID)
			service.SetHTTPClient(client)

			err := service.Send("Message", nil)

			if tt.wantSent {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, ErrUnexpectedStatus)
			assert.NotErrorIs(t, err, errBodyRead)
		})
	}
}

// TestSendLogsCreatedCheck verifies that a ping that creates its check logs
// that at the Debug level. Another accepted ping logs nothing.
func TestSendLogsCreatedCheck(t *testing.T) {
	t.Parallel()

	// tests lists replies with the log output each one gives.
	tests := []struct {
		name    string
		wantLog string
		answer  reply
	}{
		{name: "created", answer: reply{statusCode: http.StatusCreated, body: "Created"}, wantLog: "DEBUG check created\n"},
		{name: "ok", answer: okReply, wantLog: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var logs bytes.Buffer

			service := &Service{}
			require.NoError(t, service.Initialize(parseTestURL(t, "watchgoose://"+testPingKey+"/db?create=yes"), log.New(&logs, "", 0)))

			client, _ := newRespondingClient(t, tt.answer)
			service.SetHTTPClient(client)

			require.NoError(t, service.Send("Message", nil))
			assert.Equal(t, tt.wantLog, logs.String())
		})
	}
}

// TestSendChecksConfig verifies that a send checks its config as reading a
// service URL does, after its params apply. A config that fails the checks
// makes no request.
func TestSendChecksConfig(t *testing.T) {
	t.Parallel()

	// tests lists sends with the error each one's check returns.
	tests := []struct {
		wantErr error
		params  *types.Params
		name    string
		config  Config
	}{
		{name: "zero config", config: Config{}, wantErr: ErrKeyMissing},
		{name: "slug that walks the path", config: Config{Key: testPingKey, Slug: "../x"}, wantErr: ErrInvalidSlug},
		{name: "state param", config: Config{Key: testUUID}, params: &types.Params{"state": "done"}, wantErr: ErrInvalidState},
		{name: "unknown param", config: Config{Key: testUUID}, params: &types.Params{"status": "fail"}, wantErr: format.ErrInvalidConfigKey},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := &Service{Config: &tt.config}
			// The mock has no expectations. A request fails the test.
			service.SetHTTPClient(mocks.NewMockHTTPClient(t))

			require.ErrorIs(t, service.Send("Message", tt.params), tt.wantErr)
		})
	}
}

// TestSendParamsLeaveConfigUnchanged verifies that params and the level apply
// to one send and never to the stored config.
func TestSendParamsLeaveConfigUnchanged(t *testing.T) {
	t.Parallel()

	service := newTestService(t, "watchgoose://"+testPingKey+"/db")
	stored := *service.Config

	client, captured := newRespondingClient(t, okReply)
	service.SetHTTPClient(client)

	require.NoError(t, service.Send("Message", &types.Params{"level": "error", "title": "T", "rid": testRunID, "create": "yes"}))
	assert.Equal(t, "https://watchgoose.com/ping/"+testPingKey+"/db/fail?create=1&rid="+testRunID, captured.url)
	assert.Equal(t, stored, *service.Config)
}

// TestSendTransportError verifies that a send wraps a transport error without
// the ping URL, which holds the check's secret.
func TestSendTransportError(t *testing.T) {
	t.Parallel()

	service := newTestService(t, "watchgoose://"+testPingKey+"/db")
	client := mocks.NewMockHTTPClient(t)
	client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
		return nil, &url.Error{Op: "Post", URL: req.URL.String(), Err: errTransport}
	}).Once()
	service.SetHTTPClient(client)

	err := service.Send("Message", nil)

	require.ErrorIs(t, err, errTransport)
	assert.NotContains(t, err.Error(), testPingKey)
}

// TestSendDefaultClient verifies that a send with a nil *http.Client uses a
// default client that honors the caller's context. The context is canceled
// before the send. The transport then returns before it dials Watchgoose.
func TestSendDefaultClient(t *testing.T) {
	t.Parallel()

	service := newTestService(t, "watchgoose://"+testUUID)
	service.SetHTTPClient((*http.Client)(nil))

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := service.SendContext(ctx, "Message", nil)

	require.ErrorIs(t, err, context.Canceled)
	assert.NotContains(t, err.Error(), testUUID)
}

// TestDefaultHTTPClient verifies that the default client has no request
// timeout, because the send budget bounds each send. It sends through
// http.DefaultTransport, which honors the proxy environment variables.
func TestDefaultHTTPClient(t *testing.T) {
	t.Parallel()

	service := newTestService(t, "watchgoose://"+testUUID)

	httpClient, ok := service.client.Client().(*http.Client)
	require.True(t, ok)
	assert.Zero(t, httpClient.Timeout)
	assert.Nil(t, httpClient.Transport)
}

// TestSetHTTPClient verifies that SetHTTPClient makes sends use a custom
// client. A nil *http.Client restores the default client.
func TestSetHTTPClient(t *testing.T) {
	t.Parallel()

	t.Run("custom client", func(t *testing.T) {
		t.Parallel()

		client := mocks.NewMockHTTPClient(t)
		service := &Service{}
		service.SetHTTPClient(client)

		assert.Same(t, client, service.client.Client())
	})

	t.Run("nil *http.Client", func(t *testing.T) {
		t.Parallel()

		service := &Service{}
		service.SetHTTPClient(mocks.NewMockHTTPClient(t))
		service.SetHTTPClient((*http.Client)(nil))

		assert.IsType(t, &http.Client{}, service.client.Client())
	})
}

// TestReplyReason verifies which replies an error quotes.
func TestReplyReason(t *testing.T) {
	t.Parallel()

	// tests lists replies with the reason each one gives.
	tests := []struct {
		name        string
		contentType string
		body        string
		want        string
	}{
		{name: "plain text", contentType: "text/plain; charset=utf-8", body: "not found", want: "not found"},
		{name: "plain text in upper case", contentType: "TEXT/PLAIN", body: " ambiguous slug\r\n", want: "ambiguous slug"},
		{name: "non-ASCII text", contentType: "text/plain", body: "nicht gefunden: prüfen", want: "nicht gefunden: prüfen"},
		{name: "at the length limit", contentType: "text/plain", body: strings.Repeat("a", maxReasonLength), want: strings.Repeat("a", maxReasonLength)},
		{name: "past the length limit", contentType: "text/plain", body: strings.Repeat("a", maxReasonLength+1), want: ""},
		{name: "only whitespace", contentType: "text/plain", body: " \n", want: ""},
		{name: "several lines", contentType: "text/plain", body: "invalid\nurl format", want: ""},
		{name: "invalid UTF-8", contentType: "text/plain", body: "invalid \xff", want: ""},
		{name: "no content type", contentType: "", body: "forbidden", want: ""},
		{name: "HTML", contentType: "text/html", body: "not found", want: ""},
		{name: "malformed content type", contentType: "text/plain; charset", body: "not found", want: ""},
		{name: "tab in the text", contentType: "text/plain", body: "not\tfound", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			header := http.Header{"Content-Type": {tt.contentType}}

			assert.Equal(t, tt.want, replyReason(header, []byte(tt.body)))
		})
	}
}

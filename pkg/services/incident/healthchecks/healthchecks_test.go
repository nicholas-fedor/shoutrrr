package healthchecks

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/internal/meta"
	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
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
	// chunked leaves the body's length out of the reply, as a reply sent in
	// chunks does.
	chunked bool
}

// readRecorder records whether a reply body was read.
type readRecorder struct {
	// reader is the reader the bytes come from.
	reader io.Reader
	// read is whether a read was made.
	read bool
}

// plainUTF8 is the content type of the replies Healthchecks gives.
const plainUTF8 = "text/plain; charset=utf-8"

// okReply is the answer Healthchecks gives to a ping it accepts.
var okReply = reply{statusCode: http.StatusOK, contentType: plainUTF8, body: "OK"}

// errTransport is the transport failure returned by the failing HTTP client.
var errTransport = errors.New("transport failure")

// errBodyRead is the error a failing reply body returns.
var errBodyRead = errors.New("reply body failed")

// Read reads from the wrapped reader and records the read.
//
// Parameters:
//   - buffer: the buffer to read into.
//
// Returns:
//   - int: the number of bytes read.
//   - error: the wrapped reader's error.
func (r *readRecorder) Read(buffer []byte) (int, error) {
	r.read = true

	return r.reader.Read(buffer)
}

// response builds the HTTP response of a reply.
//
// Returns:
//   - *http.Response: the response, with the status line of the status code,
//     such as "404 Not Found".
func (r reply) response() *http.Response {
	length := int64(len(r.body))
	if r.chunked {
		length = -1
	}

	return &http.Response{
		Status:        strconv.Itoa(r.statusCode) + " " + http.StatusText(r.statusCode),
		StatusCode:    r.statusCode,
		Header:        http.Header{"Content-Type": {r.contentType}},
		Body:          io.NopCloser(strings.NewReader(r.body)),
		ContentLength: length,
	}
}

// newRespondingClient returns a mock HTTP client that expects one request. It
// records the request and answers with a reply.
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

	assert.Equal(t, "healthchecks", (&Service{}).GetID())
}

// TestInitialize verifies that Initialize keeps the config of a URL it reads.
// A URL it rejects leaves the service without a config. A later send then
// cannot use the config of an earlier URL.
func TestInitialize(t *testing.T) {
	t.Parallel()

	service := &Service{}

	require.NoError(t, service.Initialize(parseTestURL(t, "healthchecks://hc-ping.com/"+testUUID+"?state=start"), nil))
	assert.Equal(t, Config{Host: hostedHost, Path: "/" + testUUID, State: "start"}, withoutURLKeys(service.Config))

	require.ErrorIs(t, service.Initialize(parseTestURL(t, "healthchecks://hc-ping.com/"+testPingKey), nil), ErrInvalidUUID)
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
			name:     "check UUID on Healthchecks.io",
			rawURL:   "healthchecks://hc-ping.com/" + testUUID,
			message:  "backup ok",
			wantURL:  "https://hc-ping.com/" + testUUID,
			wantBody: "backup ok",
		},
		{
			name:     "no message",
			rawURL:   "healthchecks://hc-ping.com/" + testUUID,
			message:  "",
			wantURL:  "https://hc-ping.com/" + testUUID,
			wantBody: "",
		},
		{
			name:     "title from the URL",
			rawURL:   "healthchecks://hc-ping.com/" + testUUID + "?title=Nightly+backup",
			message:  "12 GB copied",
			wantURL:  "https://hc-ping.com/" + testUUID,
			wantBody: "Nightly backup\n12 GB copied",
		},
		{
			name:     "title alone",
			rawURL:   "healthchecks://hc-ping.com/" + testUUID,
			message:  "",
			params:   &types.Params{"title": "Nightly backup"},
			wantURL:  "https://hc-ping.com/" + testUUID,
			wantBody: "Nightly backup",
		},
		{
			name:     "state from the URL",
			rawURL:   "healthchecks://hc-ping.com/" + testUUID + "?state=start",
			message:  "starting",
			wantURL:  "https://hc-ping.com/" + testUUID + "/start",
			wantBody: "starting",
		},
		{
			name:     "state and run ID from params",
			rawURL:   "healthchecks://hc-ping.com/" + testUUID + "?state=start",
			message:  "exit status 3",
			params:   &types.Params{"state": "3", "rid": testRunID},
			wantURL:  "https://hc-ping.com/" + testUUID + "/3?rid=" + testRunID,
			wantBody: "exit status 3",
		},
		{
			name:     "ping key and slug that creates the check",
			rawURL:   "healthchecks://hc-ping.com/" + testPingKey + "/database-backup?create=yes",
			message:  "backup ok",
			wantURL:  "https://hc-ping.com/" + testPingKey + "/database-backup?create=1",
			wantBody: "backup ok",
		},
		{
			name:     "self-hosted server without TLS",
			rawURL:   "healthchecks://hc.example.com:8000/ping/" + testUUID + "?disabletls=yes",
			message:  "backup ok",
			wantURL:  "http://hc.example.com:8000/ping/" + testUUID,
			wantBody: "backup ok",
		},
		{
			name:     "TLS turned off by a param",
			rawURL:   "healthchecks://hc.example.com/ping/" + testUUID,
			message:  "backup ok",
			params:   &types.Params{"disabletls": "yes"},
			wantURL:  "http://hc.example.com/ping/" + testUUID,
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
				contentType: plainUTF8,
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

			service := newTestService(t, "healthchecks://hc-ping.com/"+testUUID+tt.query)
			client, captured := newRespondingClient(t, okReply)
			service.SetHTTPClient(client)

			require.NoError(t, service.Send("Message", tt.params))
			assert.Equal(t, "https://hc-ping.com/"+testUUID+tt.wantSuffix, captured.url)
		})
	}
}

// TestSendWithoutInitialize verifies that a service built with only its config
// sends as an initialized one does, level mapping included.
func TestSendWithoutInitialize(t *testing.T) {
	t.Parallel()

	service := &Service{Config: &Config{Host: hostedHost, Path: testPingKey + "/db", Title: "T"}}
	client, captured := newRespondingClient(t, okReply)
	service.SetHTTPClient(client)

	require.NoError(t, service.Send("Message", &types.Params{"level": "error"}))
	assert.Equal(t, "https://hc-ping.com/"+testPingKey+"/db/fail", captured.url)
	assert.Equal(t, "T\nMessage", captured.body)
}

// TestSendReplies verifies how a send reads Healthchecks' reply. A success
// status is a sent ping, unless the reply says Healthchecks ignored it. Any
// other status fails, quoting the reply when it gives a reason.
func TestSendReplies(t *testing.T) {
	t.Parallel()

	// tests lists replies with the error each one gives, or no error for a
	// ping that was sent.
	tests := []struct {
		wantIs  error
		name    string
		wantErr string
		answer  reply
	}{
		{name: "ok", answer: okReply},
		{name: "ok in a reply sent in chunks", answer: reply{statusCode: http.StatusOK, contentType: plainUTF8, body: "OK", chunked: true}},
		{name: "created", answer: reply{statusCode: http.StatusCreated, contentType: plainUTF8, body: "Created"}},
		{name: "no content", answer: reply{statusCode: http.StatusNoContent}},
		{name: "ok that is no text", answer: reply{statusCode: http.StatusOK, contentType: "application/json", body: "OK (not found)"}},
		{
			name:    "unknown check UUID on Healthchecks.io",
			answer:  reply{statusCode: http.StatusOK, contentType: plainUTF8, body: "OK (not found)"},
			wantIs:  ErrPingIgnored,
			wantErr: "healthchecks ignored the ping: not found",
		},
		{
			name:    "unknown check UUID in a reply sent in chunks",
			answer:  reply{statusCode: http.StatusOK, contentType: plainUTF8, body: "OK (not found)", chunked: true},
			wantIs:  ErrPingIgnored,
			wantErr: "healthchecks ignored the ping: not found",
		},
		{
			name:    "not found",
			answer:  reply{statusCode: http.StatusNotFound, contentType: plainUTF8, body: "not found"},
			wantIs:  ErrUnexpectedStatus,
			wantErr: "server returned unexpected status: 404 Not Found: not found",
		},
		{
			name:    "error status with the text of an ignored ping",
			answer:  reply{statusCode: http.StatusTemporaryRedirect, contentType: plainUTF8, body: "OK (not found)"},
			wantIs:  ErrUnexpectedStatus,
			wantErr: "server returned unexpected status: 307 Temporary Redirect: OK (not found)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newTestService(t, "healthchecks://hc-ping.com/"+testUUID)
			client, _ := newRespondingClient(t, tt.answer)
			service.SetHTTPClient(client)

			err := service.Send("Message", nil)

			if tt.wantIs == nil {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, tt.wantIs)
			assert.EqualError(t, err, tt.wantErr)
		})
	}
}

// TestSendUnreadableReply verifies what a send returns when the reply's body
// cannot be read. A success reply that could report an ignored ping fails the
// send with the read error, since it cannot say whether Healthchecks recorded
// the ping. A success reply too short to report one is not read. An error
// status decides the outcome by itself.
func TestSendUnreadableReply(t *testing.T) {
	t.Parallel()

	// tests lists replies whose body fails with the error of each send.
	tests := []struct {
		name       string
		readErr    error
		wantErr    error
		answer     reply
		wantStatus bool
	}{
		{
			name:    "success of unknown length",
			answer:  reply{statusCode: http.StatusOK, chunked: true},
			readErr: errBodyRead, wantErr: errBodyRead,
		},
		{
			name:    "success with the length of an ignored ping",
			answer:  reply{statusCode: http.StatusOK, body: "OK (not found)"},
			readErr: io.ErrUnexpectedEOF, wantErr: io.ErrUnexpectedEOF,
		},
		{
			name:    "success whose read the context ended",
			answer:  reply{statusCode: http.StatusOK, body: "OK (not found)"},
			readErr: context.DeadlineExceeded, wantErr: context.DeadlineExceeded,
		},
		{
			name:    "created",
			answer:  reply{statusCode: http.StatusCreated, body: "Created"},
			readErr: errBodyRead, wantErr: errBodyRead,
		},
		{
			name:    "success with the length of an accepted ping",
			answer:  reply{statusCode: http.StatusOK, body: "OK"},
			readErr: errBodyRead, wantErr: nil,
		},
		{
			name:    "not found",
			answer:  reply{statusCode: http.StatusNotFound, chunked: true},
			readErr: errBodyRead, wantStatus: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tt.answer.contentType = plainUTF8
			response := tt.answer.response()
			response.Body = io.NopCloser(iotest.ErrReader(tt.readErr))

			client := mocks.NewMockHTTPClient(t)
			client.EXPECT().Do(mock.Anything).Return(response, nil).Once()

			service := newTestService(t, "healthchecks://hc-ping.com/"+testUUID)
			service.SetHTTPClient(client)

			err := service.Send("Message", nil)

			switch {
			case tt.wantStatus:
				require.ErrorIs(t, err, ErrUnexpectedStatus)
				require.NotErrorIs(t, err, tt.readErr)
			case tt.wantErr != nil:
				require.ErrorIs(t, err, tt.wantErr)
				require.NotErrorIs(t, err, ErrPingIgnored)
				require.NotErrorIs(t, err, ErrUnexpectedStatus)
			default:
				require.NoError(t, err)
			}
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
		{name: "created", answer: reply{statusCode: http.StatusCreated, contentType: plainUTF8, body: "Created"}, wantLog: "DEBUG check created\n"},
		{name: "ok", answer: okReply, wantLog: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var logs bytes.Buffer

			service := &Service{}
			serviceURL := parseTestURL(t, "healthchecks://hc-ping.com/"+testPingKey+"/db?create=yes")
			require.NoError(t, service.Initialize(serviceURL, log.New(&logs, "", 0)))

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
		{name: "zero config", config: Config{}, wantErr: ErrHostMissing},
		{name: "no path", config: Config{Host: hostedHost}, wantErr: ErrKeyMissing},
		{name: "host that no URL holds", config: Config{Host: "hc ping.com", Path: testUUID}, wantErr: serviceurl.ErrInvalidHost},
		{name: "slug that walks the path", config: Config{Host: hostedHost, Path: testPingKey + "/.."}, wantErr: ErrInvalidSlug},
		{name: "base path that walks up", config: Config{Host: hostedHost, Path: "../" + testUUID}, wantErr: serviceurl.ErrInvalidPathSegment},
		{name: "state param", config: Config{Host: hostedHost, Path: testUUID}, params: &types.Params{"state": "done"}, wantErr: ErrInvalidState},
		{name: "create param for a check UUID", config: Config{Host: hostedHost, Path: testUUID}, params: &types.Params{"create": "yes"}, wantErr: ErrCreateWithoutSlug},
		{name: "unknown param", config: Config{Host: hostedHost, Path: testUUID}, params: &types.Params{"status": "fail"}, wantErr: format.ErrInvalidConfigKey},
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

	service := newTestService(t, "healthchecks://hc-ping.com/"+testPingKey+"/db")
	stored := *service.Config

	client, captured := newRespondingClient(t, okReply)
	service.SetHTTPClient(client)

	require.NoError(t, service.Send("Message", &types.Params{"level": "error", "title": "T", "rid": testRunID, "create": "yes"}))
	assert.Equal(t, "https://hc-ping.com/"+testPingKey+"/db/fail?create=1&rid="+testRunID, captured.url)
	assert.Equal(t, stored, *service.Config)
}

// TestSendTransportError verifies that a send wraps a transport error without
// the ping URL, which holds the check's secret.
func TestSendTransportError(t *testing.T) {
	t.Parallel()

	service := newTestService(t, "healthchecks://hc-ping.com/"+testPingKey+"/db")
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
// before the send. The transport then returns before it dials Healthchecks.
func TestSendDefaultClient(t *testing.T) {
	t.Parallel()

	service := newTestService(t, "healthchecks://hc-ping.com/"+testUUID)
	service.SetHTTPClient((*http.Client)(nil))

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := service.SendContext(ctx, "Message", nil)

	require.ErrorIs(t, err, context.Canceled)
	assert.NotContains(t, err.Error(), testUUID)
}

// TestSendWarnsPlaintext verifies that sends without TLS log the plaintext
// warning once. They log it once more after the service is initialized again.
func TestSendWarnsPlaintext(t *testing.T) {
	t.Parallel()

	const plaintextWarning = "WARN sending without TLS"

	var logs bytes.Buffer

	rawURL := "healthchecks://hc.example.com/ping/" + testUUID + "?disabletls=yes"

	client := mocks.NewMockHTTPClient(t)
	client.EXPECT().Do(mock.Anything).RunAndReturn(func(*http.Request) (*http.Response, error) {
		return okReply.response(), nil
	}).Times(3)

	service := &Service{}
	service.SetHTTPClient(client)
	require.NoError(t, service.Initialize(parseTestURL(t, rawURL), log.New(&logs, "", 0)))

	require.NoError(t, service.Send("first", nil))
	require.NoError(t, service.Send("second", nil))
	assert.Equal(t, 1, strings.Count(logs.String(), plaintextWarning))

	require.NoError(t, service.Initialize(parseTestURL(t, rawURL), log.New(&logs, "", 0)))
	require.NoError(t, service.Send("third", nil))
	assert.Equal(t, 2, strings.Count(logs.String(), plaintextWarning))
}

// TestSendSkipTLSVerify verifies sends to a server whose certificate cannot be
// verified. Without skiptlsverify the send fails. With it in the URL or the
// params, the send goes through the insecure default client and warns once
// over two sends. An injected client is used unchanged and never warned about.
func TestSendSkipTLSVerify(t *testing.T) {
	t.Parallel()

	const insecureWarning = "WARN skipping TLS certificate verification"

	// tests lists the URL query, the send params, and whether a client is
	// injected, with the expected outcome.
	tests := []struct {
		params       *types.Params
		name         string
		query        string
		injected     bool
		wantErr      bool
		wantWarnings int
	}{
		{name: "verified by default", wantErr: true},
		{name: "URL", query: "?skiptlsverify=yes", wantWarnings: 1},
		{name: "params", params: &types.Params{"skiptlsverify": "yes"}, wantWarnings: 1},
		{name: "injected client", query: "?skiptlsverify=yes", injected: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", plainUTF8)
				_, _ = io.WriteString(w, "OK")
			}))
			t.Cleanup(server.Close)

			var logs strings.Builder

			service := &Service{}
			rawURL := "healthchecks://" + server.Listener.Addr().String() + "/ping/" + testUUID + tt.query
			require.NoError(t, service.Initialize(parseTestURL(t, rawURL), log.New(&logs, "", 0)))

			if tt.injected {
				service.SetHTTPClient(server.Client())
			}

			for range 2 {
				err := service.Send("Message", tt.params)
				require.Equal(t, tt.wantErr, err != nil, "send error: %v", err)
			}

			assert.Equal(t, tt.wantWarnings, strings.Count(logs.String(), insecureWarning))
		})
	}
}

// TestDefaultHTTPClient verifies that the default client has no request
// timeout, because the send budget bounds each send. It sends through
// http.DefaultTransport, which honors the proxy environment variables.
func TestDefaultHTTPClient(t *testing.T) {
	t.Parallel()

	service := newTestService(t, "healthchecks://hc-ping.com/"+testUUID)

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

// TestCheckRecorded verifies which success replies report a ping that
// Healthchecks did not record. A reply too short to report one is not read.
func TestCheckRecorded(t *testing.T) {
	t.Parallel()

	// tests lists replies with the error each one gives, or none, and whether
	// the reply's body is read.
	tests := []struct {
		name     string
		answer   reply
		wantErr  string
		wantRead bool
	}{
		{name: "not found", answer: reply{body: "OK (not found)"}, wantErr: "healthchecks ignored the ping: not found", wantRead: true},
		{name: "rate limited", answer: reply{body: "OK (rate limited)\n"}, wantErr: "healthchecks ignored the ping: rate limited", wantRead: true},
		{name: "ok", answer: reply{body: "OK"}},
		{name: "ok of unknown length", answer: reply{body: "OK", chunked: true}, wantRead: true},
		{name: "empty", answer: reply{body: ""}},
		{name: "three bytes", answer: reply{body: "OK "}},
		{name: "the prefix alone", answer: reply{body: "OK ("}, wantRead: true},
		{name: "created", answer: reply{body: "Created"}, wantRead: true},
		{name: "open parenthesis", answer: reply{body: "OK (not found"}, wantRead: true},
		{name: "lower case", answer: reply{body: "ok (not found)"}, wantRead: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tt.answer.statusCode, tt.answer.contentType = http.StatusOK, plainUTF8
			response := tt.answer.response()
			body := &readRecorder{reader: response.Body, read: false}
			response.Body = io.NopCloser(body)

			err := checkRecorded(response)

			assert.Equal(t, tt.wantRead, body.read)

			if tt.wantErr == "" {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, ErrPingIgnored)
			assert.EqualError(t, err, tt.wantErr)
		})
	}
}

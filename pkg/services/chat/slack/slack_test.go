package slack

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	"github.com/nicholas-fedor/shoutrrr/pkg/types/mocks"
	"github.com/nicholas-fedor/shoutrrr/pkg/util/jsonclient"
)

// recordedRequest is a request a recording client received.
type recordedRequest struct {
	// header is the request's header.
	header http.Header
	// method is the request method.
	method string
	// url is the request URL.
	url string
	// body is the request body.
	body []byte
}

// Service URLs and endpoints shared by the service tests.
const (
	// testWebhookServiceURL is a webhook service URL in the current format.
	testWebhookServiceURL = "slack://hook:AAAAAAAAA-BBBBBBBBB-123456789123456789123456@webhook"
	// testAPIServiceURL is a bot API service URL in the current format.
	testAPIServiceURL = "slack://xoxb:123456789012-1234567890123-4mt0t4l1YL3g1T5L4cK70k3N@C0123456789"
	// testWebhookURL is the webhook URL that testWebhookServiceURL posts to.
	testWebhookURL = "https://hooks.slack.com/services/AAAAAAAAA/BBBBBBBBB/123456789123456789123456"
)

// errTransport is the error a failing client returns.
var errTransport = errors.New("connection refused")

// newRecordingClient returns a client that records each request and answers
// it with status and body. The status text ends with the webhook's URL, because a
// server can put anything there.
//
// Parameters:
//   - t: the test.
//   - status: the response status code.
//   - body: the response body.
//
// Returns:
//   - *mocks.MockHTTPClient: the client.
//   - *[]recordedRequest: the requests the client received.
func newRecordingClient(t *testing.T, status int, body string) (*mocks.MockHTTPClient, *[]recordedRequest) {
	t.Helper()

	var requests []recordedRequest

	client := mocks.NewMockHTTPClient(t)
	client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
		payload, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}

		requests = append(requests, recordedRequest{header: req.Header.Clone(), method: req.Method, url: req.URL.String(), body: payload})

		return &http.Response{
			StatusCode: status,
			Status:     fmt.Sprintf("%d %s %s", status, http.StatusText(status), testWebhookURL),
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    req,
		}, nil
	}).Maybe()

	return client, &requests
}

// newCutOffClient returns a client that expects one request and answers it with
// status and a body that breaks off. The status text ends with the webhook's URL,
// because a server can put anything there.
//
// Parameters:
//   - t: the test.
//   - status: the response status code.
//   - body: what the response body holds before it breaks off.
//
// Returns:
//   - *mocks.MockHTTPClient: the client.
func newCutOffClient(t *testing.T, status int, body string) *mocks.MockHTTPClient {
	t.Helper()

	client := mocks.NewMockHTTPClient(t)
	client.EXPECT().Do(mock.Anything).Return(&http.Response{
		StatusCode: status,
		Status:     fmt.Sprintf("%d %s %s", status, http.StatusText(status), testWebhookURL),
		Body:       io.NopCloser(io.MultiReader(strings.NewReader(body), iotest.ErrReader(io.ErrUnexpectedEOF))),
	}, nil).Once()

	return client
}

// newTestService returns a service initialized from rawURL that sends
// through client and logs to logs.
//
// Parameters:
//   - tb: the test or benchmark.
//   - rawURL: the service URL.
//   - client: the HTTP client to send through.
//   - logs: where the service logs.
//
// Returns:
//   - *Service: the service.
func newTestService(tb testing.TB, rawURL string, client types.HTTPClient, logs io.Writer) *Service {
	tb.Helper()

	serviceURL, err := url.Parse(rawURL)
	require.NoError(tb, err)

	service := &Service{}
	require.NoError(tb, service.Initialize(serviceURL, log.New(logs, "", 0)))
	service.SetHTTPClient(client)

	return service
}

// TestGetID verifies the service identifier.
func TestGetID(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "slack", (&Service{}).GetID())
}

// TestInitialize verifies that Initialize parses the URL into the config and
// that the service's default client has a timeout.
func TestInitialize(t *testing.T) {
	t.Parallel()

	serviceURL, err := url.Parse(testAPIServiceURL + "?title=Alert")
	require.NoError(t, err)

	service := &Service{}
	require.NoError(t, service.Initialize(serviceURL, nil))

	assert.Equal(t, "C0123456789", service.Config.Channel)
	assert.Equal(t, "Alert", service.Config.Title)
	assert.Equal(t, "xoxb:123456789012-1234567890123-4mt0t4l1YL3g1T5L4cK70k3N", service.Config.Token.String())

	client, ok := service.client.Client().(*http.Client)
	require.True(t, ok, "the default client should be an *http.Client")
	assert.Zero(t, client.Timeout, "the send budget bounds each send")
}

// TestInitializeErrors verifies that a token with a part that is too short or
// missing, or an unknown query key, fails initialization.
func TestInitializeErrors(t *testing.T) {
	t.Parallel()

	// tests lists invalid service URLs with the error each should produce.
	tests := []struct {
		wantErr error
		name    string
		rawURL  string
	}{
		{name: "short part A", rawURL: "slack://lol@12345678/123456789/123456789123456789123456", wantErr: ErrInvalidToken},
		{name: "short part B", rawURL: "slack://lol@123456789/12345678/123456789123456789123456", wantErr: ErrInvalidToken},
		{name: "short part C", rawURL: "slack://123456789/123456789/12345678912345678912345", wantErr: ErrInvalidToken},
		{name: "missing part A", rawURL: "slack://lol@/123456789/123456789123456789123456", wantErr: ErrInvalidToken},
		{name: "missing part B", rawURL: "slack://lol@123456789//123456789", wantErr: ErrInvalidToken},
		{name: "missing part C", rawURL: "slack://lol@123456789/123456789/", wantErr: ErrInvalidToken},
		{name: "unknown key", rawURL: testWebhookServiceURL + "?bass=dirty", wantErr: format.ErrInvalidConfigKey},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			serviceURL, err := url.Parse(tt.rawURL)
			require.NoError(t, err)

			require.ErrorIs(t, (&Service{}).Initialize(serviceURL, nil), tt.wantErr)
		})
	}
}

// TestSendWebhook verifies that a webhook send posts the JSON payload to the
// webhook URL and succeeds on an "ok" or empty 200 response.
func TestSendWebhook(t *testing.T) {
	t.Parallel()

	for _, body := range []string{"ok", ""} {
		t.Run(body, func(t *testing.T) {
			t.Parallel()

			client, requests := newRecordingClient(t, http.StatusOK, body)
			service := newTestService(t, testWebhookServiceURL+"?botname=testbot&color=3f00fe&title=Alert", client, io.Discard)

			require.NoError(t, service.Send("Line 1\nLine 2", nil))

			require.Len(t, *requests, 1)

			request := (*requests)[0]
			assert.Equal(t, http.MethodPost, request.method)
			assert.Equal(t, testWebhookURL, request.url)
			assert.Equal(t, "application/json", request.header.Get("Content-Type"))
			assert.Empty(t, request.header.Get("Authorization"))
			assert.JSONEq(t,
				`{"text":"Alert","username":"testbot","attachments":[{"text":"Line 1","color":"3f00fe"},{"text":"Line 2","color":"3f00fe"}]}`,
				string(request.body))
		})
	}
}

// TestSendWebhookErrors verifies how a webhook send fails:
//   - It reports the error code the webhook returns, even in a body over
//     [httpbody.MaxSize].
//   - It reports the status of a response other than 200 without one. The text
//     of such a response stays out of the error.
//   - It fails any other text with a 200 status, without quoting it.
//   - It fails a reply of "ok" with any status but 200.
//   - It reports the status of a redirect, whatever its body.
//   - It reports the transport error without the webhook secret.
func TestSendWebhookErrors(t *testing.T) {
	t.Parallel()

	// tests lists webhook responses with the error each send should produce.
	tests := []struct {
		wantErr  error
		name     string
		body     string
		wantText string
		status   int
	}{
		{name: "error code", status: http.StatusBadRequest, body: "invalid_payload", wantErr: ErrWebhookResponseFailure, wantText: "invalid_payload"},
		{name: "error code with OK status", status: http.StatusOK, body: "no_text", wantErr: ErrWebhookResponseFailure, wantText: "no_text"},
		{
			name:     "page with an error status",
			status:   http.StatusBadGateway,
			body:     "<html>" + testWebhookURL + "</html>",
			wantErr:  ErrWebhookStatusFailure,
			wantText: "502 Bad Gateway",
		},
		{
			name:     "page with OK status",
			status:   http.StatusOK,
			body:     "<html>" + testWebhookURL + "</html>",
			wantErr:  ErrWebhookResponseFailure,
			wantText: "the reply is not an error code",
		},
		{name: "short page", status: http.StatusBadGateway, body: "<p>T0</p>", wantErr: ErrWebhookStatusFailure, wantText: "502 Bad Gateway"},
		{name: "token", status: http.StatusBadRequest, body: "a1b2c3", wantErr: ErrWebhookStatusFailure, wantText: "400 Bad Request"},
		{
			name:     "code of 64 characters",
			status:   http.StatusBadRequest,
			body:     strings.Repeat("a", 64),
			wantErr:  ErrWebhookResponseFailure,
			wantText: strings.Repeat("a", 64),
		},
		{
			name:     "word of 65 characters",
			status:   http.StatusBadRequest,
			body:     strings.Repeat("a", 65),
			wantErr:  ErrWebhookStatusFailure,
			wantText: "400 Bad Request",
		},
		{name: "spaces with an error status", status: http.StatusBadRequest, body: "  ", wantErr: ErrWebhookStatusFailure, wantText: "400 Bad Request"},
		{name: "empty error response", status: http.StatusInternalServerError, body: "", wantErr: ErrWebhookStatusFailure, wantText: "500 Internal Server Error"},
		{name: "ok with an error status", status: http.StatusInternalServerError, body: "ok", wantErr: ErrWebhookStatusFailure, wantText: "500 Internal Server Error"},
		{name: "ok with a redirect status", status: http.StatusTemporaryRedirect, body: "ok", wantErr: ErrWebhookStatusFailure, wantText: "307 Temporary Redirect"},
		{name: "empty redirect response", status: http.StatusFound, body: "", wantErr: ErrWebhookStatusFailure, wantText: "302 Found"},
		{
			name:     "redirect with an HTML page",
			status:   http.StatusMovedPermanently,
			body:     "<html><title>301 Moved Permanently</title></html>",
			wantErr:  ErrWebhookStatusFailure,
			wantText: "301 Moved Permanently",
		},
		{
			name:     "oversized error code",
			status:   http.StatusBadRequest,
			body:     "invalid_payload" + strings.Repeat(" ", httpbody.MaxSize),
			wantErr:  ErrWebhookResponseFailure,
			wantText: "invalid_payload",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client, _ := newRecordingClient(t, tt.status, tt.body)

			err := newTestService(t, testWebhookServiceURL, client, io.Discard).Send("Message", nil)

			require.ErrorIs(t, err, tt.wantErr)
			assert.True(t, strings.HasSuffix(err.Error(), ": "+tt.wantText), err.Error())
		})
	}

	t.Run("transport error", func(t *testing.T) {
		t.Parallel()

		client := mocks.NewMockHTTPClient(t)
		client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
			return nil, &url.Error{Op: "Post", URL: req.URL.String(), Err: errTransport}
		}).Once()

		err := newTestService(t, testWebhookServiceURL, client, io.Discard).Send("Message", nil)

		require.ErrorIs(t, err, errTransport)
		assert.NotContains(t, err.Error(), "123456789123456789123456")
	})
}

// TestSendWebhookTimeout verifies that a webhook request that never answers
// ends when the send budget runs out.
func TestSendWebhookTimeout(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		client := mocks.NewMockHTTPClient(t)
		client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
			<-req.Context().Done()

			return nil, req.Context().Err()
		}).Once()

		service := newTestService(t, testWebhookServiceURL, client, io.Discard)
		start := time.Now()

		err := service.Send("Message", nil)

		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, service.ServiceTimeout(nil), time.Since(start))
	})
}

// TestSendAPI verifies that an API send posts the JSON payload with the
// channel to chat.postMessage, authorized with the bot token, and logs a
// warning the API returns with a successful response.
func TestSendAPI(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	client, requests := newRecordingClient(t, http.StatusOK, `{"ok":true,"warning":"missing_charset"}`)
	service := newTestService(t, testAPIServiceURL+"?icon=:robot_face:&thread_ts=1503435956.000247", client, &logs)

	require.NoError(t, service.Send("Message", nil))

	require.Len(t, *requests, 1)

	request := (*requests)[0]
	assert.Equal(t, http.MethodPost, request.method)
	assert.Equal(t, apiPostMessage, request.url)
	assert.Equal(t, "Bearer xoxb-123456789012-1234567890123-4mt0t4l1YL3g1T5L4cK70k3N", request.header.Get("Authorization"))
	assert.Equal(t, "application/json", request.header.Get("Content-Type"))
	assert.JSONEq(t,
		`{"text":"","channel":"C0123456789","thread_ts":"1503435956.000247","icon_emoji":":robot_face:","attachments":[{"text":"Message"}]}`,
		string(request.body))
	assert.Equal(t, "WARN API returned a warning warning=missing_charset\n", logs.String())
}

// TestSendAPIWarningWithToken verifies that the bot token is removed from the warning
// that the API returns.
func TestSendAPIWarningWithToken(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	client, _ := newRecordingClient(t, http.StatusOK, `{"ok":true,"warning":"old xoxb-123456789012-1234567890123-4mt0t4l1YL3g1T5L4cK70k3N"}`)

	require.NoError(t, newTestService(t, testAPIServiceURL, client, &logs).Send("Message", nil))
	assert.Contains(t, logs.String(), "old [redacted]")
	assert.NotContains(t, logs.String(), "4mt0t4l1YL3g1T5L4cK70k3N")
}

// TestSendAPIErrors verifies that an API send fails with the error code the
// API returns, an unknown error when it returns none, the HTTP status of a
// failed request, and the transport error.
func TestSendAPIErrors(t *testing.T) {
	t.Parallel()

	// tests lists API responses with the error each send should produce.
	tests := []struct {
		wantErr  error
		name     string
		body     string
		wantText string
		status   int
	}{
		{name: "error code", status: http.StatusOK, body: `{"ok":false,"error":"channel_not_found"}`, wantErr: ErrAPIResponseFailure, wantText: "channel_not_found"},
		{
			name: "error with the token", status: http.StatusOK,
			body:    `{"ok":false,"error":"unknown xoxb-123456789012-1234567890123-4mt0t4l1YL3g1T5L4cK70k3N"}`,
			wantErr: ErrAPIResponseFailure, wantText: "unknown [redacted]",
		},
		{name: "no error code", status: http.StatusOK, body: `{"ok":false}`, wantErr: ErrUnknownAPIError},
		{
			name: "HTTP error", status: http.StatusTooManyRequests, body: `{"ok":false,"error":"ratelimited"}`,
			wantErr: jsonclient.ErrUnexpectedStatus, wantText: "Too Many Requests",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client, _ := newRecordingClient(t, tt.status, tt.body)

			err := newTestService(t, testAPIServiceURL, client, io.Discard).Send("Message", nil)

			require.Error(t, err)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			}

			require.ErrorContains(t, err, tt.wantText)
		})
	}

	t.Run("transport error", func(t *testing.T) {
		t.Parallel()

		client := mocks.NewMockHTTPClient(t)
		client.EXPECT().Do(mock.Anything).Return(nil, errTransport).Once()

		err := newTestService(t, testAPIServiceURL, client, io.Discard).Send("Message", nil)

		require.ErrorIs(t, err, errTransport)
		assert.NotContains(t, err.Error(), "4mt0t4l1YL3g1T5L4cK70k3N")
	})
}

// TestSendCutOffReply verifies how a send treats a reply whose body breaks off.
//
//   - A webhook reply with a 200 status counts as sent, because Slack answers a
//     failure with an error status. It fails once it has started to say
//     something other than "ok".
//   - An API reply counts as sent only once it has said that the request
//     succeeded, because Slack reports a failure with a 200 status there. An
//     error status fails.
func TestSendCutOffReply(t *testing.T) {
	t.Parallel()

	// tests lists what each reply holds before its body breaks off.
	tests := []struct {
		name       string
		serviceURL string
		body       string
		status     int
		wantErr    bool
	}{
		{name: "webhook before any byte", serviceURL: testWebhookServiceURL, status: http.StatusOK, body: ""},
		{name: "webhook inside ok", serviceURL: testWebhookServiceURL, status: http.StatusOK, body: "o"},
		{name: "webhook after ok", serviceURL: testWebhookServiceURL, status: http.StatusOK, body: "ok"},
		{name: "webhook inside an error code", serviceURL: testWebhookServiceURL, status: http.StatusOK, body: "no_te", wantErr: true},
		{name: "API after ok", serviceURL: testAPIServiceURL, status: http.StatusOK, body: `{"ok":true,"channel":`},
		{name: "API before any byte", serviceURL: testAPIServiceURL, status: http.StatusOK, body: "", wantErr: true},
		{name: "API after a failure", serviceURL: testAPIServiceURL, status: http.StatusOK, body: `{"ok":false,"error":`, wantErr: true},
		{name: "API with invalid JSON after ok", serviceURL: testAPIServiceURL, status: http.StatusOK, body: `{"ok":true,<`, wantErr: true},
		{name: "API with an error status", serviceURL: testAPIServiceURL, status: http.StatusInternalServerError, body: `{"ok":true,`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newCutOffClient(t, tt.status, tt.body)

			err := newTestService(t, tt.serviceURL, client, io.Discard).Send("Message", nil)
			if tt.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
		})
	}
}

// TestSendAPIOversizedReply verifies how an API send treats a reply over
// [httpbody.MaxSize]. It counts as sent only when it says within the limit that
// the request succeeded, because Slack reports a failure with a 200 status.
func TestSendAPIOversizedReply(t *testing.T) {
	t.Parallel()

	filler := strings.Repeat("a", httpbody.MaxSize)

	tests := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{name: "ok before the limit", body: `{"ok":true,"channel":"` + filler + `"}`},
		{name: "failure before the limit", body: `{"ok":false,"error":"not_in_channel","channel":"` + filler + `"}`, wantErr: true},
		{name: "ok past the limit", body: `{"channel":"` + filler + `","ok":true}`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client, _ := newRecordingClient(t, http.StatusOK, tt.body)

			err := newTestService(t, testAPIServiceURL, client, io.Discard).Send("Message", nil)
			if tt.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
		})
	}
}

// TestSendWebhookCutOffErrorReply verifies that a webhook reply that breaks off
// with a status other than 200 fails with that status and the read error,
// whatever the part read before the break says.
func TestSendWebhookCutOffErrorReply(t *testing.T) {
	t.Parallel()

	// tests lists what each reply holds before its body breaks off.
	tests := []struct {
		name   string
		body   string
		status int
	}{
		{name: "error status before any byte", status: http.StatusInternalServerError, body: ""},
		{name: "error status inside an error code", status: http.StatusBadRequest, body: "invalid_pay"},
		{name: "error status after ok", status: http.StatusInternalServerError, body: "ok"},
		{name: "redirect", status: http.StatusTemporaryRedirect, body: "<html>"},
		{name: "another success status", status: http.StatusAccepted, body: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := newCutOffClient(t, tt.status, tt.body)

			err := newTestService(t, testWebhookServiceURL, client, io.Discard).Send("Message", nil)

			require.ErrorIs(t, err, ErrWebhookStatusFailure)
			require.ErrorIs(t, err, io.ErrUnexpectedEOF)
			require.ErrorContains(t, err, fmt.Sprintf(": %d %s: ", tt.status, http.StatusText(tt.status)))
		})
	}
}

// TestSendParams verifies that params apply to a single send without changing
// the service config, and that an unknown param fails the send.
func TestSendParams(t *testing.T) {
	t.Parallel()

	client, requests := newRecordingClient(t, http.StatusOK, "ok")
	service := newTestService(t, testWebhookServiceURL+"?title=Alert", client, io.Discard)
	before := *service.Config

	require.NoError(t, service.Send("Message", &types.Params{"title": "Override", "color": "good"}))

	require.Len(t, *requests, 1)

	var payload MessagePayload

	require.NoError(t, json.Unmarshal((*requests)[0].body, &payload))
	assert.Equal(t, "Override", payload.Text)
	assert.Equal(t, "good", payload.Attachments[0].Color)
	assert.Equal(t, before, *service.Config)

	err := service.Send("Message", &types.Params{"bass": "dirty"})

	require.ErrorContains(t, err, "updating config from params")
	assert.Len(t, *requests, 1)
}

// TestSendChecksConfig verifies that a send with a config built in code
// without a token fails before any request, as reading a URL without one does.
func TestSendChecksConfig(t *testing.T) {
	t.Parallel()

	service := newTestService(t, testWebhookServiceURL, mocks.NewMockHTTPClient(t), io.Discard)
	service.Config = &Config{}

	require.ErrorIs(t, service.Send("Message", nil), ErrInvalidToken)
}

// TestSendRejectsEmptyMessage verifies that a send with no title and no line
// of message text fails before any request, and that a title alone is sent.
func TestSendRejectsEmptyMessage(t *testing.T) {
	t.Parallel()

	service := newTestService(t, testWebhookServiceURL, mocks.NewMockHTTPClient(t), io.Discard)

	for _, message := range []string{"", " \r\n\n"} {
		require.ErrorIs(t, service.Send(message, nil), ErrMessageMissing, "%q", message)
	}

	client, requests := newRecordingClient(t, http.StatusOK, "ok")
	service = newTestService(t, testWebhookServiceURL, client, io.Discard)

	require.NoError(t, service.Send(" \n", &types.Params{"title": "Backup"}))
	assert.Len(t, *requests, 1)
}

// TestSendContextCanceled verifies that a canceled context stops the request
// through either path.
func TestSendContextCanceled(t *testing.T) {
	t.Parallel()

	for _, rawURL := range []string{testAPIServiceURL, testWebhookServiceURL} {
		t.Run(rawURL, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithCancel(t.Context())
			cancel()

			client := mocks.NewMockHTTPClient(t)
			client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
				return nil, req.Context().Err()
			}).Once()

			err := newTestService(t, rawURL, client, io.Discard).SendContext(ctx, "Message", nil)

			require.ErrorIs(t, err, context.Canceled)
		})
	}
}

// TestSetHTTPClient verifies that the injected client is used, and that a nil
// client, including a nil *http.Client, selects the default client.
func TestSetHTTPClient(t *testing.T) {
	t.Parallel()

	client := mocks.NewMockHTTPClient(t)
	service := newTestService(t, testWebhookServiceURL, client, io.Discard)
	assert.Same(t, client, service.client.Client())

	service.SetHTTPClient(nil)

	defaultClient := service.client.Client()
	assert.IsType(t, &http.Client{}, defaultClient)

	service.SetHTTPClient(client)
	service.SetHTTPClient((*http.Client)(nil))
	assert.Same(t, defaultClient, service.client.Client())
}

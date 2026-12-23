package fluxer

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"unicode/utf16"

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

// reply is the answer a test client gives to a request.
type reply struct {
	// body is the reply's body.
	body string
	// statusCode is the reply's status code.
	statusCode int
}

// testServiceURL is the service URL of a webhook on the instance Fluxer runs.
const testServiceURL = "fluxer://fluxer.com/api" + testWebhookPath

// testPostURL is the URL that messages for [testServiceURL] are posted to.
const testPostURL = "https://fluxer.com/api/v1" + testWebhookPath

// created is the answer Fluxer gives to a message it created.
var created = reply{statusCode: http.StatusNoContent, body: ""}

// errTransport is the transport failure returned by the failing HTTP client.
var errTransport = errors.New("transport failure")

// response builds the HTTP response of a reply.
//
// Returns:
//   - *http.Response: the response, with the status line of the status code,
//     such as "404 Not Found".
func (r reply) response() *http.Response {
	recorder := httptest.NewRecorder()
	recorder.WriteHeader(r.statusCode)
	_, _ = recorder.WriteString(r.body)

	return recorder.Result()
}

// newRespondingClient returns a mock HTTP client that records each request it
// receives and answers with the next reply. The test fails when the client
// receives more requests than there are replies, or fewer.
//
// Parameters:
//   - t: the test that owns the mock.
//   - answers: the replies, in the order of the requests.
//
// Returns:
//   - *mocks.MockHTTPClient: the client.
//   - *[]capturedRequest: the requests, added to as the client receives them.
func newRespondingClient(t *testing.T, answers ...reply) (*mocks.MockHTTPClient, *[]capturedRequest) {
	t.Helper()

	captured := &[]capturedRequest{}
	client := mocks.NewMockHTTPClient(t)

	if len(answers) == 0 {
		return client, captured
	}

	client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
		requestBody, err := io.ReadAll(req.Body)
		require.NoError(t, err)

		*captured = append(*captured, capturedRequest{
			method:      req.Method,
			url:         req.URL.String(),
			contentType: req.Header.Get("Content-Type"),
			userAgent:   req.Header.Get("User-Agent"),
			body:        string(requestBody),
		})

		return answers[len(*captured)-1].response(), nil
	}).Times(len(answers))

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

// unitsOf returns the number of UTF-16 code units in a text, which is how
// Fluxer counts a message's length.
//
// Parameters:
//   - text: the text to measure.
//
// Returns:
//   - int: the number of UTF-16 code units.
func unitsOf(text string) int {
	return len(utf16.Encode([]rune(text)))
}

// contentOf returns the content of a request body.
//
// Parameters:
//   - t: the test.
//   - body: the JSON body of a request.
//
// Returns:
//   - string: the message content.
func contentOf(t *testing.T, body string) string {
	t.Helper()

	var payload webhookPayload
	require.NoError(t, json.Unmarshal([]byte(body), &payload))

	return payload.Content
}

// TestGetID verifies that the service identifies itself by its scheme.
func TestGetID(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "fluxer", (&Service{}).GetID())
}

// TestInitialize verifies that Initialize keeps the config of a URL it reads.
// A URL it rejects leaves the service without a config, even after an earlier
// URL was read.
func TestInitialize(t *testing.T) {
	t.Parallel()

	service := newTestService(t, testServiceURL+"?title=Backup")
	assert.Equal(t, "Backup", service.Config.Title)

	err := service.Initialize(parseTestURL(t, "fluxer://fluxer.com/api/webhooks/backups/"+testToken), nil)

	require.ErrorIs(t, err, ErrInvalidWebhookID)
	assert.Nil(t, service.Config)
	require.ErrorIs(t, service.Send("Message", nil), types.ErrServiceNotInitialized)
}

// TestSend verifies the request a send makes. It is a POST of JSON to the
// webhook, with the title as the first line of the content.
func TestSend(t *testing.T) {
	t.Parallel()

	// tests lists sends with the URL and body of the request each one makes.
	tests := []struct {
		params   *types.Params
		name     string
		rawURL   string
		message  string
		wantURL  string
		wantBody string
	}{
		{
			name:     "message alone",
			rawURL:   testServiceURL,
			message:  "backup ok",
			wantURL:  testPostURL,
			wantBody: `{"content":"backup ok"}`,
		},
		{
			name:     "title from the URL",
			rawURL:   testServiceURL + "?title=Nightly+backup",
			message:  "12 GB copied",
			wantURL:  testPostURL,
			wantBody: `{"content":"Nightly backup\n12 GB copied"}`,
		},
		{
			name:     "title alone",
			rawURL:   testServiceURL,
			message:  "",
			params:   &types.Params{"title": "Nightly backup"},
			wantURL:  testPostURL,
			wantBody: `{"content":"Nightly backup"}`,
		},
		{
			name:     "name and avatar from the URL",
			rawURL:   testServiceURL + "?username=Backup+Bot&avatar=https%3A%2F%2Fimg.example.com%2Fa.png",
			message:  "backup ok",
			wantURL:  testPostURL,
			wantBody: `{"content":"backup ok","username":"Backup Bot","avatar_url":"https://img.example.com/a.png"}`,
		},
		{
			name:     "name and thread from params",
			rawURL:   testServiceURL + "?username=Backup+Bot",
			message:  "backup ok",
			params:   &types.Params{"username": "Restore Bot", "thread_id": testThreadID},
			wantURL:  testPostURL + "?thread_id=" + testThreadID,
			wantBody: `{"content":"backup ok","username":"Restore Bot"}`,
		},
		{
			name:     "level, which Fluxer has no place for",
			rawURL:   testServiceURL,
			message:  "disk full",
			params:   &types.Params{"level": "error"},
			wantURL:  testPostURL,
			wantBody: `{"content":"disk full"}`,
		},
		{
			name:     "self-hosted instance without TLS",
			rawURL:   "fluxer://chat.example.com:8080/api" + testWebhookPath + "?disabletls=yes",
			message:  "backup ok",
			wantURL:  "http://chat.example.com:8080/api/v1" + testWebhookPath,
			wantBody: `{"content":"backup ok"}`,
		},
		{
			name:     "TLS turned off by a param",
			rawURL:   "fluxer://chat.example.com/api/v1" + testWebhookPath,
			message:  "backup ok",
			params:   &types.Params{"disabletls": "yes"},
			wantURL:  "http://chat.example.com/api/v1" + testWebhookPath,
			wantBody: `{"content":"backup ok"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newTestService(t, tt.rawURL)
			client, captured := newRespondingClient(t, created)
			service.SetHTTPClient(client)

			require.NoError(t, service.Send(tt.message, tt.params))

			assert.Equal(t, []capturedRequest{{
				method:      http.MethodPost,
				url:         tt.wantURL,
				contentType: "application/json",
				userAgent:   meta.UserAgent(),
				body:        tt.wantBody,
			}}, *captured)
		})
	}
}

// TestSendLongMessage verifies that a text over Fluxer's limit of 4000 UTF-16
// code units is posted as several messages. Each part is within the limit, and
// the parts hold the whole text in order.
func TestSendLongMessage(t *testing.T) {
	t.Parallel()

	// tests lists messages with the number of requests each one takes.
	tests := []struct {
		name      string
		title     string
		message   string
		wantParts int
	}{
		{name: "at the limit", message: strings.Repeat("a", maxContentUnits), wantParts: 1},
		{name: "one character over the limit", message: strings.Repeat("a", maxContentUnits+1), wantParts: 2},
		{
			name:      "title that takes the message over the limit",
			title:     "Report",
			message:   strings.Repeat("a", maxContentUnits-len("Report")),
			wantParts: 2,
		},
		{name: "words", message: strings.Repeat("word ", 2000), wantParts: 3},
		{name: "characters of two units over the limit", message: strings.Repeat("😀", maxContentUnits/2+1), wantParts: 2},
		{
			name:      "long text with one character of two units",
			message:   strings.Repeat("a", maxContentUnits) + "😀",
			wantParts: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			answers := make([]reply, tt.wantParts)
			for i := range answers {
				answers[i] = created
			}

			service := newTestService(t, testServiceURL)
			client, captured := newRespondingClient(t, answers...)
			service.SetHTTPClient(client)

			require.NoError(t, service.Send(tt.message, &types.Params{"title": tt.title}))

			var joined strings.Builder

			for _, request := range *captured {
				content := contentOf(t, request.body)

				assert.LessOrEqual(t, unitsOf(content), maxContentUnits)
				joined.WriteString(content)
			}

			want := tt.message
			if tt.title != "" {
				want = tt.title + "\n" + tt.message
			}

			// A split at a space leaves the space out.
			assert.Equal(t, strings.ReplaceAll(want, " ", ""), strings.ReplaceAll(joined.String(), " ", ""))
		})
	}
}

// TestPartSize verifies how many characters a part of a split message holds.
func TestPartSize(t *testing.T) {
	t.Parallel()

	// tests lists texts with the part size each one gives.
	tests := []struct {
		name string
		text string
		want int
	}{
		{name: "empty", text: "", want: 4000},
		{name: "short", text: "backup ok", want: 4000},
		{name: "short with a character of two units", text: "backup ok 😀", want: 4000},
		{name: "long with characters of one unit", text: strings.Repeat("é", 9000), want: 4000},
		{name: "long with one character of two units", text: strings.Repeat("a", 4000) + "😀", want: 3999},
		{name: "long with 600 characters of two units", text: strings.Repeat("a", 3000) + strings.Repeat("😀", 600), want: 3400},
		{
			name: "long with a character from each range of two units",
			text: strings.Repeat("a", 4000) + "\U00010000\U00040000\U00080000\U000C0000\U00100000",
			want: 3995,
		},
		{name: "2000 characters of two units", text: strings.Repeat("😀", 2000), want: 2000},
		{name: "only characters of two units", text: strings.Repeat("😀", 5000), want: 2000},
		{name: "long with the last character of one unit", text: strings.Repeat("a", 4000) + "\uffff", want: 4000},
		{name: "long with an invalid byte", text: strings.Repeat("a", 4000) + "\xff", want: 4000},
		{name: "long with a byte that starts no whole character", text: strings.Repeat("a", 4000) + "\xf0", want: 3999},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, partSize(tt.text))
		})
	}
}

// TestSendPartFailures verifies that a part that fails does not stop the
// parts after it. The send returns the errors of the parts that failed. Each
// error names its part.
func TestSendPartFailures(t *testing.T) {
	t.Parallel()

	service := newTestService(t, testServiceURL)
	client, captured := newRespondingClient(t,
		created,
		reply{statusCode: http.StatusTooManyRequests, body: `{"code":"RATE_LIMITED","retry_after":0.5}`},
		created,
	)
	service.SetHTTPClient(client)

	err := service.Send(strings.Repeat("word ", 2000), nil)

	require.ErrorIs(t, err, ErrUnexpectedStatus)
	require.EqualError(t, err, "part 2 of 3: server returned unexpected status: 429 Too Many Requests: RATE_LIMITED")
	assert.Len(t, *captured, 3)
}

// TestSendRejectsEmptyMessage verifies that a send with neither a title nor a
// line of text fails before a request. Fluxer refuses such a message.
func TestSendRejectsEmptyMessage(t *testing.T) {
	t.Parallel()

	for _, message := range []string{"", " ", "\n\t \r\n"} {
		service := newTestService(t, testServiceURL)
		client, _ := newRespondingClient(t)
		service.SetHTTPClient(client)

		require.ErrorIs(t, service.Send(message, nil), ErrMessageMissing, "message %q", message)
	}
}

// TestSendWithoutInitialize verifies that a service built with only its config
// sends as an initialized one does. A service without a config does not send.
func TestSendWithoutInitialize(t *testing.T) {
	t.Parallel()

	require.ErrorIs(t, (&Service{}).Send("Message", nil), types.ErrServiceNotInitialized)

	service := &Service{Config: &Config{Host: "fluxer.com", BasePath: "api", WebhookID: testWebhookID, Token: testToken}}
	client, captured := newRespondingClient(t, created)
	service.SetHTTPClient(client)

	require.NoError(t, service.Send("backup ok", &types.Params{"title": "Backup"}))

	require.Len(t, *captured, 1)
	assert.Equal(t, testPostURL, (*captured)[0].url)
	assert.JSONEq(t, `{"content":"Backup\nbackup ok"}`, (*captured)[0].body)
}

// TestSendChecksConfig verifies that a send checks its config as reading a
// service URL does. A config changed in code or by a param fails before a
// request.
func TestSendChecksConfig(t *testing.T) {
	t.Parallel()

	// tests lists changes with the error the send returns.
	tests := []struct {
		wantErr error
		change  func(*Config)
		params  *types.Params
		name    string
	}{
		{name: "host removed in code", change: func(c *Config) { c.Host = "" }, wantErr: ErrHostMissing},
		{name: "thread ID from a param", params: &types.Params{"thread_id": "general"}, wantErr: ErrInvalidThreadID},
		{name: "unknown param", params: &types.Params{"color": "red"}, wantErr: format.ErrInvalidConfigKey},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newTestService(t, testServiceURL)
			client, _ := newRespondingClient(t)
			service.SetHTTPClient(client)

			if tt.change != nil {
				tt.change(service.Config)
			}

			require.ErrorIs(t, service.Send("Message", tt.params), tt.wantErr)
		})
	}
}

// TestSendParamsLeaveConfigUnchanged verifies that params apply to one send
// only.
func TestSendParamsLeaveConfigUnchanged(t *testing.T) {
	t.Parallel()

	service := newTestService(t, testServiceURL+"?title=Backup")
	before := *service.Config

	client, _ := newRespondingClient(t, created)
	service.SetHTTPClient(client)

	require.NoError(t, service.Send("Message", &types.Params{
		"title": "Restore", "username": "Bot", "thread_id": testThreadID, "disabletls": "yes",
	}))

	assert.Equal(t, before, *service.Config)
}

// TestSendReplies verifies how a send reads Fluxer's reply. Any success
// status is a sent message. Any other status fails with the status and the
// reason Fluxer gives.
func TestSendReplies(t *testing.T) {
	t.Parallel()

	// tests lists replies with the error each one gives, or none.
	tests := []struct {
		name    string
		wantErr string
		answer  reply
	}{
		{name: "created", answer: created},
		{name: "created with the message returned", answer: reply{statusCode: http.StatusOK, body: `{"id":"1"}`}},
		{
			name:    "redirect the client did not follow",
			answer:  reply{statusCode: http.StatusTemporaryRedirect, body: ""},
			wantErr: "server returned unexpected status: 307 Temporary Redirect",
		},
		{
			name:    "informational status",
			answer:  reply{statusCode: http.StatusEarlyHints, body: ""},
			wantErr: "server returned unexpected status: 103 Early Hints",
		},
		{
			name: "webhook token as a code and as a field",
			answer: reply{
				statusCode: http.StatusBadRequest,
				body:       `{"code":"` + testToken + `","errors":[{"path":"` + testToken + `","code":"content.` + testToken + `"}]}`,
			},
			wantErr: "server returned unexpected status: 400 Bad Request: [redacted] ([redacted]: content.[redacted])",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newTestService(t, testServiceURL)
			client, _ := newRespondingClient(t, tt.answer)
			service.SetHTTPClient(client)

			err := service.Send("Message", nil)

			if tt.wantErr == "" {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, ErrUnexpectedStatus)
			require.EqualError(t, err, tt.wantErr)
			assert.NotContains(t, err.Error(), testToken)
		})
	}
}

// TestSendTransportError verifies that a send wraps a transport error without
// the request URL, which holds the webhook's token.
func TestSendTransportError(t *testing.T) {
	t.Parallel()

	service := newTestService(t, testServiceURL)

	client := mocks.NewMockHTTPClient(t)
	client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
		return nil, &url.Error{Op: "Post", URL: req.URL.String(), Err: errTransport}
	}).Once()
	service.SetHTTPClient(client)

	err := service.Send("Message", nil)

	require.ErrorIs(t, err, errTransport)
	assert.NotContains(t, err.Error(), testToken)
	assert.NotContains(t, err.Error(), testWebhookID)
}

// TestSendContextCanceled verifies that a send whose context has ended makes
// no request and returns the context's error.
func TestSendContextCanceled(t *testing.T) {
	t.Parallel()

	service := newTestService(t, testServiceURL)
	client, _ := newRespondingClient(t)
	service.SetHTTPClient(client)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	require.ErrorIs(t, service.SendContext(ctx, "Message", nil), context.Canceled)
}

// TestSendWarnsPlaintext verifies that sends without TLS log the plaintext
// warning once. Sends with TLS log none.
func TestSendWarnsPlaintext(t *testing.T) {
	t.Parallel()

	// tests lists service URLs with the number of warnings two sends log.
	tests := []struct {
		name   string
		rawURL string
		want   int
	}{
		{name: "with TLS", rawURL: testServiceURL, want: 0},
		{name: "without TLS", rawURL: testServiceURL + "?disabletls=yes", want: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var logs bytes.Buffer

			service := newTestService(t, tt.rawURL)
			service.SetLogger(log.New(&logs, "", 0))

			client, _ := newRespondingClient(t, created, created)
			service.SetHTTPClient(client)

			require.NoError(t, service.Send("first", nil))
			require.NoError(t, service.Send("second", nil))

			assert.Equal(t, tt.want, strings.Count(logs.String(), "without TLS"))
		})
	}
}

// TestSendSkipTLSVerify verifies sends to a server whose certificate cannot be
// verified. The send fails by default. With skiptlsverify it succeeds through
// the insecure default client and logs the warning once.
func TestSendSkipTLSVerify(t *testing.T) {
	t.Parallel()

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(server.Close)

	rawURL := "fluxer://" + server.Listener.Addr().String() + "/api" + testWebhookPath

	t.Run("certificate verified by default", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, rawURL)

		err := service.Send("Message", nil)

		require.Error(t, err)
		assert.NotContains(t, err.Error(), testToken)
	})

	t.Run("verification skipped", func(t *testing.T) {
		t.Parallel()

		var logs bytes.Buffer

		service := newTestService(t, rawURL+"?skiptlsverify=yes")
		service.SetLogger(log.New(&logs, "", 0))

		require.NoError(t, service.Send("first", nil))
		require.NoError(t, service.Send("second", nil))

		assert.Equal(t, 1, strings.Count(logs.String(), "certificate verification"))
	})

	t.Run("injected client used unchanged", func(t *testing.T) {
		t.Parallel()

		var logs bytes.Buffer

		service := newTestService(t, rawURL+"?skiptlsverify=yes")
		service.SetLogger(log.New(&logs, "", 0))
		service.SetHTTPClient(server.Client())

		require.NoError(t, service.Send("Message", nil))

		assert.Empty(t, logs.String())
	})
}

// TestSetHTTPClient verifies that SetHTTPClient makes sends use a custom
// client. A nil client restores the default one.
func TestSetHTTPClient(t *testing.T) {
	t.Parallel()

	service := newTestService(t, testServiceURL)

	client, captured := newRespondingClient(t, created)
	service.SetHTTPClient(client)
	require.NoError(t, service.Send("Message", nil))
	assert.Len(t, *captured, 1)

	service.SetHTTPClient(nil)
	assert.NotSame(t, client, service.sendClient(t.Context(), service.Config))
}

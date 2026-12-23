package telegram

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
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
	typesmocks "github.com/nicholas-fedor/shoutrrr/pkg/types/mocks"
	"github.com/nicholas-fedor/shoutrrr/pkg/util/jsonclient"
)

// roundTripFunc adapts a function to [http.RoundTripper], so a test can answer
// requests without a network.
type roundTripFunc func(*http.Request) (*http.Response, error)

// Test fixtures shared by the service tests.
const (
	// sendSuccessBody is the sendMessage response the Telegram API returns on success.
	sendSuccessBody = `{"ok":true,"result":{"message_id":1}}`
	// testServiceURL configures one chat with a token whose secret part is mock-token.
	testServiceURL = "telegram://12345:mock-token@telegram/?chats=channel-1"
	// sendMessagePath is the request path of sendMessage for the test token.
	sendMessagePath = "/bot12345:mock-token/sendMessage"
)

// RoundTrip calls f with the request.
//
// Parameters:
//   - req: the outgoing request.
//
// Returns:
//   - *http.Response: the response f returns.
//   - error: the transport error f returns.
func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// respondWith returns a transport that answers every request with code and body.
//
// Parameters:
//   - code: the HTTP status code.
//   - body: the response body.
//
// Returns:
//   - roundTripFunc: the transport.
func respondWith(code int, body string) roundTripFunc {
	return func(req *http.Request) (*http.Response, error) {
		return newResponse(req, code, body), nil
	}
}

// newResponse builds a response to req with code and body.
//
// Parameters:
//   - req: the request being answered.
//   - code: the HTTP status code.
//   - body: the response body.
//
// Returns:
//   - *http.Response: the response, with Status set as a real client would.
func newResponse(req *http.Request, code int, body string) *http.Response {
	return &http.Response{
		StatusCode: code,
		Status:     fmt.Sprintf("%d %s", code, http.StatusText(code)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}
}

// parseURL parses rawURL and fails the test if it is invalid.
//
// Parameters:
//   - tb: the test or benchmark.
//   - rawURL: the URL to parse.
//
// Returns:
//   - *url.URL: the parsed URL.
func parseURL(tb testing.TB, rawURL string) *url.URL {
	tb.Helper()

	serviceURL, err := url.Parse(rawURL)
	require.NoError(tb, err)

	return serviceURL
}

// newTestService initializes a service from rawURL that logs to the test output.
//
// Parameters:
//   - tb: the test or benchmark.
//   - rawURL: the service URL.
//
// Returns:
//   - *Service: the initialized service.
func newTestService(tb testing.TB, rawURL string) *Service {
	tb.Helper()

	service := &Service{}
	require.NoError(tb, service.Initialize(parseURL(tb, rawURL), log.New(tb.Output(), "", 0)))

	return service
}

// newSendingService initializes a service from testServiceURL that sends its
// requests through transport.
//
// Parameters:
//   - t: the test.
//   - transport: the transport that answers the service's requests.
//
// Returns:
//   - *Service: the initialized service.
func newSendingService(t *testing.T, transport http.RoundTripper) *Service {
	t.Helper()

	service := newTestService(t, testServiceURL)
	service.SetHTTPClient(&http.Client{Transport: transport})

	return service
}

// TestInitializeRejectsInvalidURLs verifies that Initialize fails for URLs
// without a valid token or chats, and leaves the config empty.
func TestInitializeRejectsInvalidURLs(t *testing.T) {
	t.Parallel()

	// tests lists URLs that Initialize must reject.
	tests := []struct {
		name   string
		rawURL string
	}{
		{name: "no arguments", rawURL: "telegram://"},
		{name: "invalid token format", rawURL: "telegram://invalid-token"},
		{name: "invalid token with chats", rawURL: "telegram://invalid-token@telegram/?chats=1"},
		{name: "token without chats", rawURL: "telegram://12345:mock-token@telegram"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := &Service{}
			require.Error(t, service.Initialize(parseURL(t, tt.rawURL), log.New(t.Output(), "", 0)))

			config := service.GetConfig()
			assert.Empty(t, config.Token)
			assert.Empty(t, config.Chats)
		})
	}
}

// TestInitializeRejectsInvalidThreadID verifies that a URL whose chat has a
// thread ID that is not a positive integer fails with [ErrInvalidThreadID]
// and keeps no token, instead of posting to the chat's main thread.
func TestInitializeRejectsInvalidThreadID(t *testing.T) {
	t.Parallel()

	service := &Service{}
	err := service.Initialize(parseURL(t, "telegram://12345:mock-token@telegram/?chats=-1001234:general"), log.New(t.Output(), "", 0))

	require.ErrorIs(t, err, ErrInvalidThreadID)
	assert.Empty(t, service.GetConfig().Token)
}

// TestInitializeHidesInvalidToken verifies that an invalid token is rejected
// without echoing it in the error.
func TestInitializeHidesInvalidToken(t *testing.T) {
	t.Parallel()

	err := (&Service{}).Initialize(parseURL(t, "telegram://bot:SECRETtoken@telegram/?chats=1"), log.New(t.Output(), "", 0))

	require.ErrorIs(t, err, ErrInvalidToken)
	assert.NotContains(t, err.Error(), "SECRETtoken")
}

// TestInitializeReadsConfig verifies that a valid URL sets the token and every
// chat listed in the chats query.
func TestInitializeReadsConfig(t *testing.T) {
	t.Parallel()

	config := newTestService(t, "telegram://12345:mock-token@telegram/?chats=channel-1,channel-2,channel-3").GetConfig()

	require.NotNil(t, config)
	assert.Equal(t, "12345:mock-token", config.Token)
	assert.Equal(t, []string{"channel-1", "channel-2", "channel-3"}, config.Chats)
}

// TestGetID verifies the service identifier.
func TestGetID(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "telegram", (&Service{}).GetID())
}

// TestSendSucceeds verifies that a send to every chat succeeds when Telegram
// accepts the payload, and that it posts to the token's sendMessage endpoint.
func TestSendSucceeds(t *testing.T) {
	t.Parallel()

	var paths []string

	service := newTestService(t, "telegram://12345:mock-token@telegram/?chats=channel-1,channel-2,channel-3")
	service.SetHTTPClient(&http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		paths = append(paths, req.URL.Path)

		return newResponse(req, http.StatusOK, sendSuccessBody), nil
	})})

	require.NoError(t, service.Send("Message", nil))
	assert.Equal(t, []string{sendMessagePath, sendMessagePath, sendMessagePath}, paths)
}

// TestSendReportsFailures verifies that a send reports transport errors, error
// statuses, and Telegram API failures, including those returned with HTTP 200.
// The body of a status below 400, such as a redirect the client did not
// follow, is not read as a Telegram API error.
func TestSendReportsFailures(t *testing.T) {
	t.Parallel()

	errTransport := errors.New("connection reset")

	// tests lists Telegram responses with the error each should produce, and
	// the API error code and description when Telegram sends them.
	tests := []struct {
		name            string
		transport       roundTripFunc
		wantErr         error
		wantText        string
		wantCode        int
		wantDescription string
	}{
		{
			name: "transport error",
			transport: func(*http.Request) (*http.Response, error) {
				return nil, errTransport
			},
			wantErr: errTransport,
		},
		{
			name:      "error status without a Telegram error",
			transport: respondWith(http.StatusBadGateway, "<html>Bad Gateway</html>"),
			wantErr:   jsonclient.ErrUnexpectedStatus,
			wantText:  "502",
		},
		{
			name:            "Telegram error with an error status",
			transport:       respondWith(http.StatusBadRequest, `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`),
			wantErr:         jsonclient.ErrUnexpectedStatus,
			wantText:        "400",
			wantCode:        400,
			wantDescription: "Bad Request: chat not found",
		},
		{
			name:      "Telegram error with a redirect status",
			transport: respondWith(http.StatusTemporaryRedirect, `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`),
			wantErr:   jsonclient.ErrUnexpectedStatus,
			wantText:  "307",
		},
		{
			name:      "failure without a description",
			transport: respondWith(http.StatusOK, `{"ok":false}`),
			wantErr:   ErrUnexpectedResponse,
		},
		{
			name:      "Telegram error code without a description",
			transport: respondWith(http.StatusOK, `{"ok":false,"error_code":429}`),
			wantText:  "429",
			wantCode:  429,
		},
		{
			name:            "Telegram error with HTTP 200",
			transport:       respondWith(http.StatusOK, `{"ok":false,"error_code":403,"description":"Forbidden: bot was blocked by the user"}`),
			wantCode:        403,
			wantDescription: "Forbidden: bot was blocked by the user",
		},
		{
			name:            "Telegram error in an oversized reply",
			transport:       respondWith(http.StatusOK, `{"ok":false,"error_code":403,"description":"Forbidden"}`+strings.Repeat(" ", httpbody.MaxSize)),
			wantCode:        403,
			wantDescription: "Forbidden",
		},
		{
			name:      "failure without a description in an oversized reply",
			transport: respondWith(http.StatusOK, `{"ok":false}`+strings.Repeat(" ", httpbody.MaxSize)),
			wantErr:   httpbody.ErrTooLarge,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := newSendingService(t, tt.transport).Send("Message", nil)

			require.Error(t, err)
			assert.NotContains(t, err.Error(), "mock-token", "the error must not reveal the token")

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			}

			if tt.wantText != "" {
				assert.Contains(t, err.Error(), tt.wantText)
			}

			apiErr, ok := errors.AsType[*responseError](err)
			if tt.wantCode == 0 && tt.wantDescription == "" {
				assert.False(t, ok, "the error should carry no Telegram API error")

				return
			}

			require.True(t, ok, "the error should carry the Telegram API error")
			assert.Equal(t, tt.wantCode, apiErr.ErrorCode)
			assert.Equal(t, tt.wantDescription, apiErr.Description)
		})
	}
}

// TestSendCutOffReply verifies how a send treats a reply whose body breaks off.
// A success status counts as sent, because Telegram reports every failure with an
// error status. An error status and a page that is not JSON fail.
// A reply that reports a failure before the break fails too.
func TestSendCutOffReply(t *testing.T) {
	t.Parallel()

	// tests lists what each reply holds before its body breaks off.
	tests := []struct {
		name       string
		body       string
		statusCode int
		wantErr    bool
	}{
		{name: "success before any byte", statusCode: http.StatusOK, body: ""},
		{name: "success inside the reply", statusCode: http.StatusOK, body: `{"ok":true,"result":{"message_id":`},
		{name: "failure inside the reply", statusCode: http.StatusOK, body: `{"ok":false,`, wantErr: true},
		{name: "error code inside the reply", statusCode: http.StatusOK, body: `{"ok":false,"error_code":403,`, wantErr: true},
		{name: "description inside the reply", statusCode: http.StatusOK, body: `{"ok":false,"description":"Forbidden",`, wantErr: true},
		{name: "success status with an HTML page", statusCode: http.StatusOK, body: "<html>", wantErr: true},
		{name: "error status", statusCode: http.StatusInternalServerError, body: `{"ok":true,"result":{"message_id":`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newSendingService(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
				res := newResponse(req, tt.statusCode, "")
				res.Body = io.NopCloser(io.MultiReader(strings.NewReader(tt.body), iotest.ErrReader(io.ErrUnexpectedEOF)))

				return res, nil
			}))

			err := service.Send("Message", nil)
			if tt.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
		})
	}
}

// TestSendUsesChatsFromParams verifies that the chats send param replaces the
// configured chats for that send.
func TestSendUsesChatsFromParams(t *testing.T) {
	t.Parallel()

	var chats []string

	service := newSendingService(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		var payload struct {
			ChatID string `json:"chat_id"`
		}

		if err := json.UnmarshalRead(req.Body, &payload); err != nil {
			return nil, err
		}

		chats = append(chats, payload.ChatID)

		return newResponse(req, http.StatusOK, sendSuccessBody), nil
	}))

	require.NoError(t, service.Send("Message", &types.Params{"chats": "channel-9"}))
	assert.Equal(t, []string{"channel-9"}, chats)
}

// TestSendRequestBodies verifies the sendMessage body each chat gets, in the
// Bot API 7.0 form. Link previews stay on unless the preview setting is off,
// which sends link_preview_options with is_disabled. A send replies to no
// message, so it carries no reply field. A thread ID after a chat sets
// message_thread_id for that chat only.
func TestSendRequestBodies(t *testing.T) {
	t.Parallel()

	// tests lists URL query strings with the JSON body each request should
	// carry, in order.
	tests := []struct {
		name  string
		query string
		want  []string
	}{
		{name: "defaults", query: "chats=channel-1", want: []string{`{"text":"Message","chat_id":"channel-1","disable_notification":false}`}},
		{
			name:  "preview off",
			query: "chats=channel-1&preview=no",
			want:  []string{`{"link_preview_options":{"is_disabled":true},"text":"Message","chat_id":"channel-1","disable_notification":false}`},
		},
		{name: "notification off", query: "chats=channel-1&notification=no", want: []string{`{"text":"Message","chat_id":"channel-1","disable_notification":true}`}},
		{
			name:  "thread ID for one chat only",
			query: "chats=channel-1,channel-2:10,channel-3",
			want: []string{
				`{"text":"Message","chat_id":"channel-1","disable_notification":false}`,
				`{"message_thread_id":10,"text":"Message","chat_id":"channel-2","disable_notification":false}`,
				`{"text":"Message","chat_id":"channel-3","disable_notification":false}`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var bodies []string

			service := newTestService(t, "telegram://12345:mock-token@telegram/?"+tt.query)
			service.SetHTTPClient(&http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				body, err := io.ReadAll(req.Body)
				if err != nil {
					return nil, err
				}

				bodies = append(bodies, string(body))

				return newResponse(req, http.StatusOK, sendSuccessBody), nil
			})})

			require.NoError(t, service.Send("Message", nil))
			require.Len(t, bodies, len(tt.want))

			for i, want := range tt.want {
				assert.JSONEq(t, want, bodies[i])
			}
		})
	}
}

// TestSendChecksConfig verifies that a send checks its config after applying
// its params, as reading a service URL does.
//
// An invalid config then fails before any request, an undefined parse mode
// included.
func TestSendChecksConfig(t *testing.T) {
	t.Parallel()

	// tests lists config changes and params with the error the send must
	// return.
	tests := []struct {
		params  *types.Params
		change  func(config *Config)
		wantErr error
		name    string
	}{
		{name: "invalid token", change: func(config *Config) { config.Token = "invalid" }, wantErr: ErrInvalidToken},
		{name: "no chats", change: func(config *Config) { config.Chats = nil }, wantErr: ErrNoChannelsDefined},
		{name: "chats cleared by a param", params: &types.Params{"chats": ""}, wantErr: ErrNoChannelsDefined},
		{name: "thread ID that is not a number", change: func(config *Config) { config.Chats = []string{"-1001234:general"} }, wantErr: ErrInvalidThreadID},
		{name: "thread ID from a param", params: &types.Params{"chats": "-1001234:0"}, wantErr: ErrInvalidThreadID},
		{name: "invalid API URL", change: func(config *Config) { config.APIURL = "ftp://bot.example" }, wantErr: ErrInvalidAPIURL},
		{name: "undefined parse mode", change: func(config *Config) { config.ParseMode = 99 }, wantErr: format.ErrInvalidEnumValue},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newSendingService(t, roundTripFunc(func(req *http.Request) (*http.Response, error) {
				t.Errorf("unexpected request to %s", req.URL.Path)

				return newResponse(req, http.StatusOK, sendSuccessBody), nil
			}))

			if tt.change != nil {
				config := *service.Config
				tt.change(&config)
				service.Config = &config
			}

			require.ErrorIs(t, service.Send("Message", tt.params), tt.wantErr)
		})
	}
}

// TestSendMessageLength verifies that the length limit counts UTF-16 code
// units, so a message of multibyte characters within the limit is sent, and a
// message over it fails before any request is made. A character outside the
// Basic Multilingual Plane, such as an emoji, counts as two units.
func TestSendMessageLength(t *testing.T) {
	t.Parallel()

	// tests lists messages with whether they fit the limit.
	tests := []struct {
		name    string
		message string
		fits    bool
	}{
		{name: "ASCII at the limit", message: strings.Repeat("a", maxlength), fits: true},
		{name: "ASCII over the limit", message: strings.Repeat("a", maxlength+1)},
		{name: "Cyrillic within the limit", message: strings.Repeat("ж", 3000), fits: true},
		{name: "emoji at the limit", message: strings.Repeat("😀", maxlength/2), fits: true},
		{name: "emoji over the limit", message: strings.Repeat("😀", maxlength/2+1)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if !tt.fits {
				service := newTestService(t, testServiceURL)
				// The mock has no expectations, so any request fails the test.
				service.SetHTTPClient(typesmocks.NewMockHTTPClient(t))

				require.ErrorIs(t, service.Send(tt.message, nil), ErrMessageTooLong)

				return
			}

			require.NoError(t, newSendingService(t, respondWith(http.StatusOK, sendSuccessBody)).Send(tt.message, nil))
		})
	}
}

// TestSendMessageLengthWithTitle verifies which sends the length limit
// checks. Without a parse mode, the title line counts, whether the title comes
// from the service URL or the send params. A message written for a parse mode
// goes to Telegram, which counts its text after parsing, so markup around a
// message at the limit does not fail the send.
func TestSendMessageLengthWithTitle(t *testing.T) {
	t.Parallel()

	// tests lists service URLs, params, and messages with whether the send
	// fits the limit. The title "Alert" and its line break take 6 units.
	tests := []struct {
		params  *types.Params
		name    string
		rawURL  string
		message string
		fits    bool
	}{
		{name: "no title", rawURL: testServiceURL, message: strings.Repeat("a", maxlength-4), fits: true},
		{name: "title param", rawURL: testServiceURL, params: &types.Params{"title": "Alert"}, message: strings.Repeat("a", maxlength-4)},
		{name: "title in the URL", rawURL: testServiceURL + "&title=Alert", message: strings.Repeat("a", maxlength-4)},
		{name: "title at the limit", rawURL: testServiceURL + "&title=Alert", message: strings.Repeat("a", maxlength-6), fits: true},
		{
			name:    "Markdown bold message",
			rawURL:  testServiceURL + "&title=Alert&parsemode=Markdown",
			message: "*" + strings.Repeat("a", maxlength-6) + "*",
			fits:    true,
		},
		{name: "HTML bold message", rawURL: testServiceURL + "&parsemode=HTML", message: "<b>" + strings.Repeat("a", maxlength) + "</b>", fits: true},
		{name: "MarkdownV2 escaped message", rawURL: testServiceURL + "&parsemode=MarkdownV2", message: strings.Repeat(`\.`, maxlength), fits: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newTestService(t, tt.rawURL)

			if !tt.fits {
				// The mock has no expectations, so any request fails the test.
				service.SetHTTPClient(typesmocks.NewMockHTTPClient(t))

				require.ErrorIs(t, service.Send(tt.message, tt.params), ErrMessageTooLong)

				return
			}

			service.SetHTTPClient(&http.Client{Transport: respondWith(http.StatusOK, sendSuccessBody)})

			require.NoError(t, service.Send(tt.message, tt.params))
		})
	}
}

// TestSendContinuesAfterFailedChat verifies that a chat Telegram rejects does
// not stop the send to the chats after it, and that the error names each
// chat that failed as configured, with its thread ID.
func TestSendContinuesAfterFailedChat(t *testing.T) {
	t.Parallel()

	var chats []string

	service := newTestService(t, "telegram://12345:mock-token@telegram/?chats=channel-1,channel-2:7,channel-3")
	service.SetHTTPClient(&http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		var payload struct {
			ChatID string `json:"chat_id"`
		}

		if err := json.UnmarshalRead(req.Body, &payload); err != nil {
			return nil, err
		}

		chats = append(chats, payload.ChatID)

		if payload.ChatID == "channel-2" {
			return newResponse(req, http.StatusBadRequest, `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`), nil
		}

		return newResponse(req, http.StatusOK, sendSuccessBody), nil
	})})

	err := service.Send("Message", nil)

	require.Error(t, err)
	assert.Equal(t, []string{"channel-1", "channel-2", "channel-3"}, chats)
	assert.Contains(t, err.Error(), `"channel-2:7"`)
	assert.NotContains(t, err.Error(), `"channel-1"`)

	apiErr, ok := errors.AsType[*responseError](err)
	require.True(t, ok, "the error should carry the Telegram API error")
	assert.Equal(t, "Bad Request: chat not found", apiErr.Description)
}

// TestSendChecksEachReply verifies that each chat's reply is checked on its
// own. A reply without ok fails its chat even after an earlier chat succeeded.
func TestSendChecksEachReply(t *testing.T) {
	t.Parallel()

	replies := []string{sendSuccessBody, `{}`}
	requests := 0

	service := newTestService(t, "telegram://12345:mock-token@telegram/?chats=channel-1,channel-2")
	service.SetHTTPClient(&http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if requests == len(replies) {
			return nil, errUnexpectedRequest
		}

		reply := replies[requests]
		requests++

		return newResponse(req, http.StatusOK, reply), nil
	})})

	err := service.Send("Message", nil)

	require.ErrorIs(t, err, ErrUnexpectedResponse)
	assert.Equal(t, len(replies), requests)
	assert.Contains(t, err.Error(), `"channel-2"`)
	assert.NotContains(t, err.Error(), `"channel-1"`)
}

// TestSendStopsWhenContextEnds verifies that once the caller's context ends,
// the chats not yet sent are skipped and the error matches the context's
// error.
func TestSendStopsWhenContextEnds(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var requests int

	service := newTestService(t, "telegram://12345:mock-token@telegram/?chats=channel-1,channel-2,channel-3")
	service.SetHTTPClient(&http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		requests++

		cancel()

		return newResponse(req, http.StatusOK, sendSuccessBody), nil
	})})

	err := service.SendContext(ctx, "Message", nil)

	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, 1, requests)
}

// TestSendBudget verifies that each request of a send may use an equal share
// of the time left, so a chat that does not answer cannot use up the
// others' time. Without a caller deadline, the time is the budget that
// ServiceTimeout reports for all chats. Chats that params set count too. A
// caller's deadline is shared the same way, and the last request keeps it as
// it is.
func TestSendBudget(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var deadlines []time.Time

		client := typesmocks.NewMockHTTPClient(t)
		client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
			deadline, _ := req.Context().Deadline()
			deadlines = append(deadlines, deadline)

			return newResponse(req, http.StatusOK, sendSuccessBody), nil
		})

		service := newTestService(t, "telegram://12345:mock-token@telegram/?chats=channel-1,channel-2")
		service.SetHTTPClient(client)

		start := time.Now()
		budget := service.ServiceTimeout(nil)

		require.NoError(t, service.Send("Message", nil))
		assert.Equal(t, []time.Time{start.Add(budget / 2), start.Add(budget)}, deadlines,
			"the first chat gets half of the budget and the last gets the rest")

		deadlines = nil

		ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
		defer cancel()

		require.NoError(t, service.SendContext(ctx, "Message", nil))
		assert.Equal(t, []time.Time{start.Add(30 * time.Minute), start.Add(time.Hour)}, deadlines,
			"the caller's deadline is shared, and the last request keeps it")

		deadlines = nil

		params := types.Params{"chats": "channel-1,channel-2,channel-3"}
		budget = service.ServiceTimeout(&params)

		require.NoError(t, service.Send("Message", &params))
		assert.Equal(t, []time.Time{start.Add(budget / 3), start.Add(budget / 2), start.Add(budget)}, deadlines,
			"the chats from params set the budget, and each chat shares the time left")
	})
}

// TestSendContextCanceled verifies that a context canceled before the send
// skips every chat and reports the context's error.
func TestSendContextCanceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	service := newTestService(t, testServiceURL)
	// The mock has no expectations, so any request fails the test.
	service.SetHTTPClient(typesmocks.NewMockHTTPClient(t))

	require.ErrorIs(t, service.SendContext(ctx, "message", nil), context.Canceled)
}

// TestSetHTTPClient verifies that the service uses an injected client, and
// otherwise a default client without a request timeout, since the send
// budget bounds each send.
func TestSetHTTPClient(t *testing.T) {
	t.Parallel()

	t.Run("default", func(t *testing.T) {
		t.Parallel()

		client, ok := newTestService(t, testServiceURL).client.Client().(*http.Client)
		require.True(t, ok, "the default client should be an *http.Client")
		assert.Zero(t, client.Timeout)
	})

	t.Run("injected", func(t *testing.T) {
		t.Parallel()

		injected := typesmocks.NewMockHTTPClient(t)
		service := newTestService(t, testServiceURL)
		service.SetHTTPClient(injected)

		assert.Same(t, injected, service.client.Client())
	})
}

// TestServiceTimeout verifies that the send budget is 10 seconds for each chat,
// using the chats from params when they are valid.
//
// Empty chats in a config built in code do not count, since the send drops
// them.
func TestServiceTimeout(t *testing.T) {
	t.Parallel()

	// tests lists send params with the budget they should produce for a service
	// configured with three chats.
	tests := []struct {
		name   string
		params *types.Params
		want   time.Duration
	}{
		{name: "configured chats", params: nil, want: 30 * time.Second},
		{name: "chats set by params", params: &types.Params{"chats": "a,b"}, want: 20 * time.Second},
		{name: "configured chats when a param is invalid", params: &types.Params{"preview": "maybe"}, want: 30 * time.Second},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newTestService(t, "telegram://12345:mock-token@telegram/?chats=a,b,c")

			assert.Equal(t, tt.want, service.ServiceTimeout(tt.params))
		})
	}

	t.Run("empty chats", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, "telegram://12345:mock-token@telegram/?chats=a")
		service.Config.Chats = []string{"", "a", ""}

		assert.Equal(t, 10*time.Second, service.ServiceTimeout(nil))
	})
}

// TestSendUsesAPIURL verifies that a send posts to the configured Bot API
// server, such as a self-hosted server on plain HTTP or a proxy under a path,
// and to api.telegram.org when none is set. A trailing slash is ignored.
func TestSendUsesAPIURL(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		query   string
		params  *types.Params
		wantURL string
	}{
		"default":          {wantURL: "https://api.telegram.org" + sendMessagePath},
		"self-hosted":      {query: "&apiurl=http://localhost:8081", wantURL: "http://localhost:8081" + sendMessagePath},
		"proxy under path": {query: "&apiurl=https://proxy.example.com/telegram/", wantURL: "https://proxy.example.com/telegram" + sendMessagePath},
		"IPv6 host":        {query: "&apiurl=http://[::1]:8081", wantURL: "http://[::1]:8081" + sendMessagePath},
		"API URL as param": {
			params:  &types.Params{"apiurl": "https://tg.example.com"},
			wantURL: "https://tg.example.com" + sendMessagePath,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var urls []string

			service := newTestService(t, testServiceURL+tc.query)
			service.SetHTTPClient(&http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				urls = append(urls, req.URL.String())

				return newResponse(req, http.StatusOK, sendSuccessBody), nil
			})})

			require.NoError(t, service.Send("Message", tc.params))
			assert.Equal(t, []string{tc.wantURL}, urls)
		})
	}
}

// TestSendSkipTLSVerify verifies sends to a Bot API server whose certificate
// cannot be verified, such as a self-hosted server behind a proxy with its own
// certificate. Without skiptlsverify the send fails. With it in the URL or the
// params, every chat's request goes through the insecure default client, and
// the warning is logged once over two sends. An injected client is used
// unchanged and never warned about.
func TestSendSkipTLSVerify(t *testing.T) {
	t.Parallel()

	const insecureWarning = "WARN skipping TLS certificate verification"

	// tests lists the URL query, the send params, and whether a client is
	// injected, with the expected outcome of both sends.
	tests := []struct {
		params       *types.Params
		name         string
		query        string
		injected     bool
		wantErr      bool
		wantWarnings int
	}{
		{name: "verified by default", wantErr: true},
		{name: "URL", query: "&skiptlsverify=yes", wantWarnings: 1},
		{name: "params", params: &types.Params{"skiptlsverify": "yes"}, wantWarnings: 1},
		{name: "injected client", query: "&skiptlsverify=yes", injected: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var requests atomic.Int32

			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				requests.Add(1)

				_, _ = io.WriteString(w, sendSuccessBody)
			}))
			t.Cleanup(server.Close)

			var logs strings.Builder

			service := &Service{}
			rawURL := testServiceURL + ",channel-2&apiurl=" + url.QueryEscape(server.URL) + tt.query
			require.NoError(t, service.Initialize(parseURL(t, rawURL), log.New(&logs, "", 0)))

			if tt.injected {
				service.SetHTTPClient(server.Client())
			}

			for range 2 {
				err := service.Send("Message", tt.params)
				require.Equal(t, tt.wantErr, err != nil, "send error: %v", err)
			}

			wantRequests := int32(4)
			if tt.wantErr {
				wantRequests = 0
			}

			assert.Equal(t, wantRequests, requests.Load(), "two chats over two sends")
			assert.Equal(t, tt.wantWarnings, strings.Count(logs.String(), insecureWarning))
		})
	}
}

// TestSendWarnsPlaintext verifies that sends to an http Bot API server, which
// carry the bot token in their path, log the plaintext warning once, and again
// after the service is initialized again. An https or default API URL logs
// nothing.
func TestSendWarnsPlaintext(t *testing.T) {
	t.Parallel()

	const plaintextWarning = "WARN sending without TLS"

	// tests lists the URL query and the send params with the number of
	// warnings over two sends.
	tests := []struct {
		params       *types.Params
		name         string
		query        string
		wantWarnings int
	}{
		{name: "default API URL"},
		{name: "https API URL", query: "&apiurl=https://tg.example.com"},
		{name: "http API URL", query: "&apiurl=http://localhost:8081", wantWarnings: 1},
		{name: "http API URL as param", params: &types.Params{"apiurl": "http://localhost:8081"}, wantWarnings: 1},
		{name: "uppercase http scheme", query: "&apiurl=HTTP://localhost:8081", wantWarnings: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var logs strings.Builder

			service := &Service{}
			require.NoError(t, service.Initialize(parseURL(t, testServiceURL+tt.query), log.New(&logs, "", 0)))
			service.SetHTTPClient(&http.Client{Transport: respondWith(http.StatusOK, sendSuccessBody)})

			require.NoError(t, service.Send("first", tt.params))
			require.NoError(t, service.Send("second", tt.params))
			assert.Equal(t, tt.wantWarnings, strings.Count(logs.String(), plaintextWarning))
		})
	}

	t.Run("again after Initialize", func(t *testing.T) {
		t.Parallel()

		var logs strings.Builder

		rawURL := testServiceURL + "&apiurl=http://localhost:8081"
		service := &Service{}
		service.SetHTTPClient(&http.Client{Transport: respondWith(http.StatusOK, sendSuccessBody)})

		require.NoError(t, service.Initialize(parseURL(t, rawURL), log.New(&logs, "", 0)))
		require.NoError(t, service.Send("first", nil))
		require.NoError(t, service.Initialize(parseURL(t, rawURL), log.New(&logs, "", 0)))
		require.NoError(t, service.Send("second", nil))

		assert.Equal(t, 2, strings.Count(logs.String(), plaintextWarning))
	})
}

// TestAPIURLValidation verifies that an API URL must be an http or https URL
// with a host and a port from 1 to 65535 if any.
//
// It cannot hold userinfo, a query, or a fragment. Both the service URL and the
// send params are checked, and a rejected URL makes no request.
func TestAPIURLValidation(t *testing.T) {
	t.Parallel()

	invalid := map[string]string{
		"other scheme":   "ftp://tg.example.com",
		"no host":        "https://",
		"port only":      "http://:8081",
		"no scheme":      "tg.example.com",
		"userinfo":       "https://user:pass@tg.example.com",
		"query":          "https://tg.example.com/?a=1",
		"empty query":    "https://tg.example.com/?",
		"fragment":       "https://tg.example.com/#top",
		"empty fragment": "https://tg.example.com/#",
		"does not parse": "https://tg.example.com:port",
		"port 0":         "http://localhost:0",
		"port too high":  "http://localhost:65536",
	}

	for name, apiURL := range invalid {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := (&Service{}).Initialize(
				parseURL(t, testServiceURL+"&apiurl="+url.QueryEscape(apiURL)),
				log.New(t.Output(), "", 0),
			)
			require.ErrorIs(t, err, ErrInvalidAPIURL)

			service := newTestService(t, testServiceURL)
			service.SetHTTPClient(&http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				t.Error("a send with an invalid API URL made a request")

				return nil, errors.New("unexpected request")
			})})

			require.ErrorIs(t, service.Send("Message", &types.Params{"apiurl": apiURL}), ErrInvalidAPIURL)
		})
	}
}

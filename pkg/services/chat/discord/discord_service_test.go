package discord

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"io"
	"log"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/chat/discord/mocks"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// sentRequest records a request the mock HTTP client received.
type sentRequest struct {
	// deadline is the deadline of the request's context.
	deadline time.Time
	// contentType is the request's Content-Type header.
	contentType string
	// body is the request body.
	body string
}

// requestRecorder collects the requests a mock HTTP client receives.
type requestRecorder struct {
	// mu guards requests.
	mu sync.Mutex
	// requests holds the requests in the order received.
	requests []sentRequest
}

// sent returns the requests received so far.
//
// Returns:
//   - []sentRequest: the requests, in order.
func (r *requestRecorder) sent() []sentRequest {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]sentRequest(nil), r.requests...)
}

// newAcceptingClient returns a mock HTTP client that expects exactly calls
// requests, answers each with 204 No Content, and records them.
//
// Parameters:
//   - t: the test that owns the mock.
//   - calls: the number of requests to expect.
//
// Returns:
//   - *mocks.MockHTTPClient: the client.
//   - *requestRecorder: the recorded requests.
func newAcceptingClient(t *testing.T, calls int) (*mocks.MockHTTPClient, *requestRecorder) {
	t.Helper()

	recorder := &requestRecorder{}
	client := mocks.NewMockHTTPClient(t)
	client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
		var body []byte
		if req.Body != nil {
			body, _ = io.ReadAll(req.Body)
		}

		recorder.mu.Lock()
		deadline, _ := req.Context().Deadline()
		recorder.requests = append(recorder.requests, sentRequest{
			deadline:    deadline,
			contentType: req.Header.Get("Content-Type"),
			body:        string(body),
		})
		recorder.mu.Unlock()

		return &http.Response{StatusCode: http.StatusNoContent, Body: io.NopCloser(strings.NewReader(""))}, nil
	}).Times(calls)

	return client, recorder
}

// newFailingClient returns a mock HTTP client whose single expected request
// fails with err.
//
// Parameters:
//   - t: the test that owns the mock.
//   - err: the transport error.
//
// Returns:
//   - *mocks.MockHTTPClient: the client.
func newFailingClient(t *testing.T, err error) *mocks.MockHTTPClient {
	t.Helper()

	client := mocks.NewMockHTTPClient(t)
	client.EXPECT().Do(mock.Anything).Return(nil, err).Once()

	return client
}

// newTestService returns a service for webhook 123456789 that sends through
// client and logs to the test output.
//
// Parameters:
//   - tb: the test or benchmark.
//   - client: the HTTP client, or nil for a service that must not send.
//
// Returns:
//   - *Service: the service.
func newTestService(tb testing.TB, client types.HTTPClient) *Service {
	tb.Helper()

	config := &Config{WebhookID: "123456789", Token: "test-token"}
	service := &Service{Config: config, HTTPClient: client, pkr: format.NewPropKeyResolver(config)}
	service.SetLogger(log.New(tb.Output(), "", 0))

	return service
}

// TestSendBudget verifies that every send entry bounds a send without a
// caller deadline by the 5-minute budget that ServiceTimeout reports.
//
// A caller's deadline is kept as it is.
func TestSendBudget(t *testing.T) {
	t.Parallel()

	items := []types.MessageItem{{Text: "Hello"}}

	// sends lists the send entries, with whether they take the caller's
	// context.
	sends := []struct {
		name     string
		send     func(ctx context.Context, service *Service) error
		takesCtx bool
	}{
		{name: "Send", send: func(_ context.Context, service *Service) error {
			return service.Send("Hello", nil) //nolint:contextcheck // The test covers the entry point that takes no context.
		}},
		{name: "SendContext", takesCtx: true, send: func(ctx context.Context, service *Service) error {
			return service.SendContext(ctx, "Hello", nil)
		}},
		{name: "SendItems", send: func(_ context.Context, service *Service) error {
			return service.SendItems(items, nil) //nolint:contextcheck // The test covers the entry point that takes no context.
		}},
		{name: "SendItemsContext", takesCtx: true, send: func(ctx context.Context, service *Service) error {
			return service.SendItemsContext(ctx, items, nil)
		}},
	}

	for _, tt := range sends {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				var deadline time.Time

				client := mocks.NewMockHTTPClient(t)
				client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
					deadline, _ = req.Context().Deadline()

					return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody, Request: req}, nil
				})

				start := time.Now()

				require.NoError(t, tt.send(t.Context(), newTestService(t, client)))
				assert.Equal(t, start.Add(maxRetryTimeout), deadline, "a send without a deadline gets the budget")

				if !tt.takesCtx {
					return
				}

				ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
				defer cancel()

				require.NoError(t, tt.send(ctx, newTestService(t, client)))
				assert.Equal(t, start.Add(time.Hour), deadline, "the caller's deadline applies")
			})
		})
	}
}

// TestSendRequestCount verifies how many requests a send makes for plain,
// JSON, chunked, and line-split messages.
func TestSendRequestCount(t *testing.T) {
	t.Parallel()

	// tests lists messages and config changes with the number of requests the
	// send should make.
	tests := []struct {
		name      string
		message   string
		configure func(*Config)
		wantCalls int
	}{
		{name: "plain text", message: "Hello, Discord!", wantCalls: 1},
		{name: "JSON mode", message: `{"content":"JSON message"}`, configure: func(c *Config) { c.JSON = true }, wantCalls: 1},
		{name: "longer than one batch", message: strings.Repeat("a", TotalChunkSize+100), wantCalls: 2},
		{name: "whitespace after a full batch", message: strings.Repeat("a", TotalChunkSize) + "\n\n\n", wantCalls: 1},
		{name: "split lines", message: "Line 1\nLine 2\nLine 3", configure: func(c *Config) { c.SplitLines = true }, wantCalls: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client, _ := newAcceptingClient(t, tt.wantCalls)
			service := newTestService(t, client)

			if tt.configure != nil {
				tt.configure(service.Config)
			}

			require.NoError(t, service.Send(tt.message, &types.Params{}))
		})
	}
}

// TestSendLevelColor verifies that the level param colors the embed of a plain
// message with the color configured for that level, and that a plain color
// from the service URL or the send params, or an unknown level, keeps the
// plain color. Each send has a title, so it goes out as an embed. A short
// message without a title goes out as plain content and has no embed to color.
func TestSendLevelColor(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		query     string
		params    types.Params
		wantColor uint
	}{
		"debug":                    {params: types.Params{"level": "Debug"}, wantColor: 0x7b00ab},
		"info":                     {params: types.Params{"level": "Info"}, wantColor: 0x2488ff},
		"warning":                  {params: types.Params{"level": "Warning"}, wantColor: 0xffc441},
		"error":                    {params: types.Params{"level": "Error"}, wantColor: 0xd60510},
		"configured level color":   {query: "?colorError=0x00ff00", params: types.Params{"level": "Error"}, wantColor: 0x00ff00},
		"color in the URL":         {query: "?color=0x123456", params: types.Params{"level": "Error"}, wantColor: 0x123456},
		"default color in the URL": {query: "?color=0x50d9ff", params: types.Params{"level": "Error"}, wantColor: 0x50d9ff},
		"color param":              {params: types.Params{"level": "Error", "color": "0x50d9ff"}, wantColor: 0x50d9ff},
		"unknown level":            {params: types.Params{"level": "critical"}, wantColor: 0x50d9ff},
		"no level":                 {params: types.Params{}, wantColor: 0x50d9ff},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			params := types.Params{"title": "Alert"}
			maps.Copy(params, tc.params)

			payload := sendPlainForTest(t, tc.query, params)

			require.Len(t, payload.Embeds, 1)
			assert.Equal(t, tc.wantColor, payload.Embeds[0].Color)
		})
	}

	t.Run("plain content keeps its form", func(t *testing.T) {
		t.Parallel()

		payload := sendPlainForTest(t, "", types.Params{"level": "Error"})

		assert.Equal(t, "Message", payload.Content)
		assert.Empty(t, payload.Embeds)
	})
}

// sendPlainForTest sends the plain message "Message" through a service built
// from a webhook URL with the given query, and returns the payload it sent.
//
// Parameters:
//   - t: the test.
//   - query: the service URL query, such as "?color=0x123456", or empty.
//   - params: the send params.
//
// Returns:
//   - webhookPayload: the decoded payload of the single request.
func sendPlainForTest(t *testing.T, query string, params types.Params) webhookPayload {
	t.Helper()

	client, recorder := newAcceptingClient(t, 1)

	serviceURL, err := url.Parse("discord://test-token@123456789" + query)
	require.NoError(t, err)

	service := &Service{}
	require.NoError(t, service.Initialize(serviceURL, log.New(t.Output(), "", 0)))
	service.SetHTTPClient(client)

	require.NoError(t, service.Send("Message", &params))

	var payload webhookPayload
	require.NoError(t, json.Unmarshal([]byte(recorder.requests[0].body), &payload))

	return payload
}

// TestSendFailures verifies that an empty message is rejected without a
// request. So is a message of only whitespace, with or without split lines. A
// failed first batch fails the send.
func TestSendFailures(t *testing.T) {
	t.Parallel()

	t.Run("empty message", func(t *testing.T) {
		t.Parallel()

		require.ErrorIs(t, newTestService(t, mocks.NewMockHTTPClient(t)).Send("", &types.Params{}), ErrEmptyMessage)
	})

	t.Run("only whitespace", func(t *testing.T) {
		t.Parallel()

		// The mock has no expectations, so a request fails the test.
		service := newTestService(t, mocks.NewMockHTTPClient(t))

		for _, message := range []string{"\n\n", "\r\n\r\n", " \n\t"} {
			require.ErrorIs(t, service.Send(message, &types.Params{"splitlines": "yes"}), ErrEmptyMessage, "split %q", message)
			require.ErrorIs(t, service.Send(message, &types.Params{}), ErrEmptyMessage, "unsplit %q", message)
		}
	})

	t.Run("first batch fails", func(t *testing.T) {
		t.Parallel()

		err := newTestService(t, newFailingClient(t, ErrMaxRetries)).Send("Test message", &types.Params{})

		require.ErrorIs(t, err, ErrMaxRetries)
		assert.Contains(t, err.Error(), "failed to send discord notification")
	})
}

// TestServiceTimeout verifies that the send budget is the sender's retry limit.
func TestServiceTimeout(t *testing.T) {
	t.Parallel()

	assert.Equal(t, maxRetryTimeout, (&Service{}).ServiceTimeout(nil))
}

// TestSendItems verifies that the deprecated pointer-params SendItems sends the
// items with its params applied, and sends them without params when the
// pointer is nil.
func TestSendItems(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		params *types.Params
		want   string
	}{
		{name: "nil params", params: nil, want: `"content":"Test message"`},
		{name: "username from params", params: &types.Params{"username": "CustomBot"}, want: `"username":"CustomBot"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client, recorder := newAcceptingClient(t, 1)
			require.NoError(t, newTestService(t, client).SendItems([]types.MessageItem{{Text: "Test message"}}, tt.params))

			assert.Contains(t, recorder.sent()[0].body, tt.want)
		})
	}
}

// TestSendItemsContext verifies that items are sent as JSON, or as multipart
// with a file, and that params set the username for the send.
func TestSendItemsContext(t *testing.T) {
	t.Parallel()

	t.Run("plain item", func(t *testing.T) {
		t.Parallel()

		client, recorder := newAcceptingClient(t, 1)
		require.NoError(t, newTestService(t, client).SendItemsContext(t.Context(), []types.MessageItem{{Text: "Simple message"}}, types.Params{}))

		assert.Equal(t, "application/json", recorder.sent()[0].contentType)
	})

	t.Run("item with a file", func(t *testing.T) {
		t.Parallel()

		client, recorder := newAcceptingClient(t, 1)
		items := []types.MessageItem{{Text: "Message with file", File: &types.File{Name: "test.txt", Data: []byte("file content")}}}

		require.NoError(t, newTestService(t, client).SendItemsContext(t.Context(), items, types.Params{}))

		sent := recorder.sent()[0]
		assert.True(t, strings.HasPrefix(sent.contentType, "multipart/form-data"), "content type %q", sent.contentType)
		assert.Contains(t, sent.body, "file content")
	})

	t.Run("username from params", func(t *testing.T) {
		t.Parallel()

		client, recorder := newAcceptingClient(t, 1)
		require.NoError(t, newTestService(t, client).SendItemsContext(t.Context(), []types.MessageItem{{Text: "Test message"}}, types.Params{"username": "CustomBot"}))

		assert.Contains(t, recorder.sent()[0].body, `"username":"CustomBot"`)
	})
}

// TestSendItemsContextFailures verifies that empty items and unknown params are
// rejected without a request.
func TestSendItemsContextFailures(t *testing.T) {
	t.Parallel()

	t.Run("no items", func(t *testing.T) {
		t.Parallel()

		err := newTestService(t, mocks.NewMockHTTPClient(t)).SendItemsContext(t.Context(), []types.MessageItem{}, types.Params{})
		require.ErrorIs(t, err, ErrEmptyMessage)
	})

	t.Run("unknown param", func(t *testing.T) {
		t.Parallel()

		err := newTestService(t, mocks.NewMockHTTPClient(t)).SendItemsContext(t.Context(), []types.MessageItem{{Text: "Test message"}}, types.Params{"invalid_key": "value"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "updating config from params")
	})
}

// TestSendItemsContextBatchesShareDeadline verifies that the batches of one
// message share the send's deadline.
//
// A batch may wait out a rate limit, so giving each batch only a share of the
// time would drop parts from the middle of the message.
func TestSendItemsContextBatchesShareDeadline(t *testing.T) {
	t.Parallel()

	client, recorder := newAcceptingClient(t, 2)

	items := make([]types.MessageItem, MaxEmbeds+1)
	for i := range items {
		items[i] = types.MessageItem{Text: "Item " + strconv.Itoa(i)}
	}

	service := newTestService(t, client)
	require.NoError(t, service.SendItemsContext(t.Context(), items, types.Params{}))

	sent := recorder.sent()
	require.Len(t, sent, 2)
	assert.Equal(t, sent[0].deadline, sent[1].deadline)
}

// TestSendItemsContextBatchesFail verifies that every batch is still sent when
// several batches fail.
//
// Every failure is returned, and nothing is logged.
func TestSendItemsContextBatchesFail(t *testing.T) {
	t.Parallel()

	client := mocks.NewMockHTTPClient(t)
	client.EXPECT().Do(mock.Anything).RunAndReturn(func(*http.Request) (*http.Response, error) {
		return statusResponse(http.StatusBadRequest, nil), nil
	}).Times(2)

	var logs bytes.Buffer

	service := newTestService(t, client)
	service.SetLogger(log.New(&logs, "", 0))

	items := make([]types.MessageItem, MaxEmbeds+1)
	for i := range items {
		items[i] = types.MessageItem{Text: "Item " + strconv.Itoa(i)}
	}

	err := service.SendItemsContext(t.Context(), items, types.Params{})

	require.ErrorIs(t, err, ErrUnexpectedStatus)

	var joined interface{ Unwrap() []error }

	require.ErrorAs(t, err, &joined)
	assert.Len(t, joined.Unwrap(), 2)
	assert.Empty(t, logs.String())
}

// TestSendItemsContextBatchesCanceled verifies that a canceled context stops
// the batches that have not been sent yet.
//
// The context's error is returned with any batch failure. The mock client
// fails the test on any request past those expected.
func TestSendItemsContextBatchesCanceled(t *testing.T) {
	t.Parallel()

	items := make([]types.MessageItem, 2*MaxEmbeds+1)
	for i := range items {
		items[i] = types.MessageItem{Text: "Item " + strconv.Itoa(i)}
	}

	t.Run("canceled before the first batch", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		err := newTestService(t, mocks.NewMockHTTPClient(t)).SendItemsContext(ctx, items, types.Params{})

		require.ErrorIs(t, err, context.Canceled)
	})

	t.Run("canceled after a sent batch", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(t.Context())
		t.Cleanup(cancel)

		client := mocks.NewMockHTTPClient(t)
		client.EXPECT().Do(mock.Anything).RunAndReturn(func(*http.Request) (*http.Response, error) {
			cancel()

			return statusResponse(http.StatusNoContent, nil), nil
		}).Once()

		err := newTestService(t, client).SendItemsContext(ctx, items, types.Params{})

		require.ErrorIs(t, err, context.Canceled)
	})

	t.Run("canceled after a failed batch", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(t.Context())
		t.Cleanup(cancel)

		client := mocks.NewMockHTTPClient(t)
		client.EXPECT().Do(mock.Anything).RunAndReturn(func(*http.Request) (*http.Response, error) {
			cancel()

			return statusResponse(http.StatusBadRequest, nil), nil
		}).Once()

		err := newTestService(t, client).SendItemsContext(ctx, items, types.Params{})

		require.ErrorIs(t, err, ErrUnexpectedStatus)
		require.ErrorIs(t, err, context.Canceled)
	})
}

// TestPlainItems verifies that plain text is split into Discord's chunks or
// lines and kept whole and in order, and that whitespace makes no item.
func TestPlainItems(t *testing.T) {
	t.Parallel()

	t.Run("short message", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, []types.MessageItem{{Text: "Short message"}}, plainItems("Short message", false))
	})

	t.Run("split lines", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t,
			[]types.MessageItem{{Text: "Line 1"}, {Text: "Line 2"}, {Text: "Line 3"}},
			plainItems("Line 1\nLine 2\nLine 3", true),
		)
	})

	t.Run("longer than one chunk", func(t *testing.T) {
		t.Parallel()

		message := strings.Repeat("a", ChunkSize+100)
		items := plainItems(message, false)

		require.Len(t, items, 2)
		assert.Equal(t, message, items[0].Text+items[1].Text)
	})

	t.Run("exactly one chunk", func(t *testing.T) {
		t.Parallel()

		message := strings.Repeat("a", ChunkSize)

		assert.Equal(t, []types.MessageItem{{Text: message}}, plainItems(message, false))
	})

	t.Run("only whitespace", func(t *testing.T) {
		t.Parallel()

		assert.Empty(t, plainItems("", false))
		assert.Empty(t, plainItems(" \n\t", false))
		assert.Empty(t, plainItems(" \n\t", true))
	})

	t.Run("trailing whitespace", func(t *testing.T) {
		t.Parallel()

		message := strings.Repeat("a", ChunkSize)

		assert.Equal(t, []types.MessageItem{{Text: message}}, plainItems(message+"      ", false),
			"a chunk of only whitespace is left out")
		assert.Equal(t, plainItems(message, false), plainItems(message+"\n\n\n", false))
	})

	t.Run("long multi-byte message", func(t *testing.T) {
		t.Parallel()

		runes := make([]rune, TotalChunkSize+1500)
		for i := range runes {
			runes[i] = rune(0x4E00 + i%1000)
		}

		plain := string(runes)

		var joined strings.Builder
		for _, item := range plainItems(plain, false) {
			joined.WriteString(item.Text)
		}

		assert.Equal(t, plain, joined.String())
	})
}

// TestBatchItemsOrder verifies that batching keeps every item exactly once and
// in order across batches. The items grow from 100 to 1650 characters, so the
// first batch ends at 10 embeds and later ones end at the total size.
func TestBatchItemsOrder(t *testing.T) {
	t.Parallel()

	items := make([]types.MessageItem, 3*MaxEmbeds+2)
	for i := range items {
		items[i] = types.MessageItem{Text: strings.Repeat("x", 100+50*i), Level: types.Info}
	}

	batches := batchItems(items, "Updates", (&Config{}).LevelColors())
	require.Greater(t, len(batches), 2)
	require.Len(t, batches[0].items, MaxEmbeds)
	require.Less(t, len(batches[1].items), MaxEmbeds)

	var got []types.MessageItem
	for _, batch := range batches {
		got = append(got, batch.items...)
	}

	assert.Equal(t, items, got)
}

// TestPlainItemsWordBoundaries verifies that a long message is cut into chunks
// only at spaces, also where it passes the total size of one request. A
// six-letter word and a space, repeated, put a word across the 6000th
// character.
func TestPlainItemsWordBoundaries(t *testing.T) {
	t.Parallel()

	message := strings.TrimSpace(strings.Repeat("abcdef ", 3*TotalChunkSize/7))

	items := plainItems(message, false)

	texts := make([]string, 0, len(items))
	for _, item := range items {
		assert.LessOrEqual(t, utf8.RuneCountInString(item.Text), ChunkSize)

		texts = append(texts, item.Text)
	}

	assert.Equal(t, message, strings.Join(texts, " "), "every chunk ends at a space, which is left out")
}

// TestPlainItemsBatchLimit verifies that the batches of a plain message fit
// Discord's total text limit once the title and each embed's level footer are
// counted, and that no text is shortened to fit.
func TestPlainItemsBatchLimit(t *testing.T) {
	t.Parallel()

	colors := (&Config{}).LevelColors()

	// tests lists messages, split modes, titles, and levels whose batches must
	// leave room for the title and the footers.
	tests := []struct {
		name       string
		plain      string
		title      string
		splitLines bool
		level      types.MessageLevel
	}{
		{name: "split lines with a title", plain: strings.TrimSuffix(strings.Repeat(strings.Repeat("a", 1000)+"\n", 12), "\n"), title: strings.Repeat("t", 100), splitLines: true},
		{name: "chunks with a title", plain: strings.Repeat("a", TotalChunkSize+1000), title: strings.Repeat("t", 100)},
		{name: "two long lines with a level", plain: strings.Repeat("a", 3000) + "\n" + strings.Repeat("b", 3000), splitLines: true, level: types.Info},
		{name: "chunks with a level", plain: strings.Repeat("a", TotalChunkSize), level: types.Info},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			items := plainItems(tt.plain, tt.splitLines)
			for i := range items {
				items[i].Level = tt.level
			}

			batches := batchItems(items, tt.title, colors)
			require.NotEmpty(t, batches)

			var sent int

			for _, batch := range batches {
				payload := createEmbedPayload(batch)

				total := 0
				for i := range payload.Embeds {
					total += embedLength(&payload.Embeds[i])
					sent += utf8.RuneCountInString(payload.Embeds[i].Content)
				}

				assert.LessOrEqual(t, total, TotalChunkSize)
			}

			var text int
			for _, item := range items {
				text += utf8.RuneCountInString(item.Text)
			}

			assert.Equal(t, text, sent, "no text is shortened to fit")
		})
	}
}

// TestInitialize verifies that Initialize reads the URL, applies the defaults,
// and sets the default sleeper without filling the deprecated client field,
// and that it rejects an incomplete URL.
func TestInitialize(t *testing.T) {
	t.Parallel()

	t.Run("valid URL", func(t *testing.T) {
		t.Parallel()

		service := &Service{}
		require.NoError(t, service.Initialize(parseTestURL(t, "discord://token@123456789?username=TestBot"), log.New(t.Output(), "", 0)))

		require.NotNil(t, service.Config)
		assert.Equal(t, "123456789", service.Config.WebhookID)
		assert.Equal(t, "token", service.Config.Token)
		assert.Equal(t, "TestBot", service.Config.Username)
		assert.Equal(t, uint(0x50d9ff), service.Config.Color, "the default color applies")
		assert.True(t, service.Config.SplitLines, "lines split by default")
		assert.Nil(t, service.HTTPClient, "Initialize leaves the deprecated client field unset")
	})

	t.Run("keeps a sleeper", func(t *testing.T) {
		t.Parallel()

		sleeper := mocks.NewMockSleeper(t)
		service := &Service{Sleeper: sleeper}
		require.NoError(t, service.Initialize(parseTestURL(t, "discord://token@123456789"), log.New(t.Output(), "", 0)))

		assert.Same(t, sleeper, service.Sleeper)
	})

	t.Run("incomplete URL", func(t *testing.T) {
		t.Parallel()

		require.Error(t, (&Service{}).Initialize(parseTestURL(t, "discord://@"), log.New(t.Output(), "", 0)))
	})
}

// TestGetID verifies the service identifier.
func TestGetID(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "discord", (&Service{}).GetID())
}

// TestSendChecksConfig verifies that both send entries check a config built
// without a service URL and fail before any request when it is invalid.
func TestSendChecksConfig(t *testing.T) {
	t.Parallel()

	// sends lists the send entries, each called on a service whose mock HTTP
	// client has no expectations, so a request fails the test.
	sends := []struct {
		name string
		send func(ctx context.Context, service *Service) error
	}{
		{name: "SendContext", send: func(ctx context.Context, service *Service) error {
			return service.SendContext(ctx, "message", nil)
		}},
		{name: "SendItemsContext", send: func(ctx context.Context, service *Service) error {
			return service.SendItemsContext(ctx, []types.MessageItem{{Text: "message"}}, types.Params{})
		}},
	}

	for _, tt := range sends {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newTestService(t, mocks.NewMockHTTPClient(t))
			service.Config.WebhookID = "webhook"

			require.ErrorIs(t, tt.send(t.Context(), service), ErrInvalidWebhookID)
		})
	}
}

// TestBatchItemsCapacity verifies that appending to a batch's items leaves
// the next batch as it is, although the batches share one array.
func TestBatchItemsCapacity(t *testing.T) {
	t.Parallel()

	lines := make([]string, MaxEmbeds+1)
	for i := range lines {
		lines[i] = "line " + strconv.Itoa(i)
	}

	batches := batchItems(plainItems(strings.Join(lines, "\n"), true), "", (&Config{}).LevelColors())
	require.Len(t, batches, 2)

	_ = append(batches[0].items, types.MessageItem{Text: "appended"})

	assert.Equal(t, lines[MaxEmbeds], batches[1].items[0].Text)
}

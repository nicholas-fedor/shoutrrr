package discord_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"slices"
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

	"github.com/nicholas-fedor/shoutrrr/internal/meta"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/chat/discord"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/chat/discord/mocks"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// recordedRequest is a request the fake webhook received.
type recordedRequest struct {
	// header holds the request headers.
	header http.Header
	// method is the HTTP method.
	method string
	// url is the full request URL.
	url string
	// body is the request body.
	body []byte
}

// reply is a scripted answer from the fake webhook.
//
// It holds a response, or a transport error when err is set.
type reply struct {
	// header holds the response headers.
	header http.Header
	// err is the transport error returned instead of a response.
	err error
	// body is the response body.
	body string
	// status is the response status code.
	status int
}

// webhook is a fake Discord webhook endpoint that records each request and
// answers it with the next scripted reply.
type webhook struct {
	// requests holds the requests in the order received.
	requests []recordedRequest
	// replies holds the scripted replies, used in order.
	replies []reply
	// mu guards requests.
	mu sync.Mutex
}

// sentFile is a file part of a multipart request.
type sentFile struct {
	// field is the form field name.
	field string
	// name is the file name from the Content-Disposition header.
	name string
	// data is the file content.
	data []byte
}

// wirePayload is the part of the webhook JSON payload the tests decode.
type wirePayload struct {
	// Content is the plain message content.
	Content string `json:"content"`
	// Username is the username override.
	Username string `json:"username"`
	// Embeds holds the embeds.
	Embeds []wireEmbed `json:"embeds"`
	// Attachments holds the attachment metadata for the uploaded files.
	Attachments []wireAttachment `json:"attachments"`
	// ThreadName is the name of the thread the message creates.
	ThreadName string `json:"thread_name"`
	// AllowedMentions is the allowed mentions object, or nil when the
	// payload has none.
	AllowedMentions *wireAllowedMentions `json:"allowed_mentions"`
}

// wireAllowedMentions is the allowed mentions object the tests decode.
type wireAllowedMentions struct {
	// Parse lists the mention types to ping.
	Parse []string `json:"parse"`
	// Users lists the user IDs to ping.
	Users []string `json:"users"`
	// Roles lists the role IDs to ping.
	Roles []string `json:"roles"`
}

// wireEmbed is the part of an embed the tests decode.
type wireEmbed struct {
	// Author is the embed author, or nil when the embed has none.
	Author *wireAuthor `json:"author"`
	// Title is the embed title.
	Title string `json:"title"`
	// Description is the embed text.
	Description string `json:"description"`
	// Fields holds the embed fields.
	Fields []wireField `json:"fields"`
	// Footer is the embed footer, or nil when the embed has none.
	Footer *wireFooter `json:"footer"`
}

// wireFooter is the part of an embed footer the tests decode.
type wireFooter struct {
	// Text is the footer text, such as a message level.
	Text string `json:"text"`
}

// wireAuthor is the part of an embed author the tests decode.
type wireAuthor struct {
	// Name is the author name.
	Name string `json:"name"`
}

// wireField is an embed field.
type wireField struct {
	// Name is the field name.
	Name string `json:"name"`
	// Value is the field value.
	Value string `json:"value"`
}

// wireAttachment is the attachment metadata for one uploaded file.
type wireAttachment struct {
	// Filename is the uploaded file's name.
	Filename string `json:"filename"`
	// ID is the index of the file part.
	ID int `json:"id"`
}

// timeoutError is a [net.Error] that reports a timeout. The service does not
// retry it, since the request may already have reached Discord.
type timeoutError struct{}

// roundTripFunc adapts a function to an [http.RoundTripper].
type roundTripFunc func(req *http.Request) (*http.Response, error)

// Service URLs and messages shared by the tests.
const (
	// testServiceURL is the service URL for webhook 123456789012345678 with
	// token test-token.
	testServiceURL = "discord://test-token@123456789012345678"
	// testHooksBaseURL is the webhook base URL the tests expect, written out
	// so that the tests pin the API version.
	testHooksBaseURL = "https://discord.com/api/v10/webhooks"
	// testPostPath is the webhook API URL for testServiceURL, without its
	// query.
	testPostPath = testHooksBaseURL + "/123456789012345678/test-token"
	// testPostURL is the URL a send for testServiceURL posts to. It asks
	// Discord to confirm the message with wait=true.
	testPostURL = testPostPath + "?wait=true"
	// testMessage is the message the tests send when its text does not matter.
	testMessage = "Test message"
	// embedDescriptionLimit is the longest embed description, 4096 characters
	// in Discord's Embed Limits table, written out so that the tests pin it.
	embedDescriptionLimit = 4096
)

// errNetwork is a transport error that is not transient.
var errNetwork = errors.New("network connection failed")

// noContent is the reply Discord gives a successful webhook execution.
var noContent = reply{status: http.StatusNoContent}

// Compile-time check that timeoutError is a net.Error.
var _ net.Error = timeoutError{}

// Do records req and answers it with the next scripted reply.
//
// Parameters:
//   - req: the request the service sent.
//
// Returns:
//   - *http.Response: the scripted response, or nil for a transport error.
//   - error: the scripted transport error, or nil.
func (w *webhook) Do(req *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, fmt.Errorf("reading request body: %w", err)
	}

	w.mu.Lock()
	index := len(w.requests)
	w.requests = append(w.requests, recordedRequest{
		header: req.Header.Clone(),
		method: req.Method,
		url:    req.URL.String(),
		body:   body,
	})
	next := w.replies[index]
	w.mu.Unlock()

	if next.err != nil {
		return nil, next.err
	}

	header := next.header.Clone()
	if header == nil {
		header = http.Header{}
	}

	return &http.Response{
		StatusCode: next.status,
		Status:     strconv.Itoa(next.status) + " " + http.StatusText(next.status),
		Header:     header,
		Body:       io.NopCloser(strings.NewReader(next.body)),
		Request:    req,
	}, nil
}

// sent returns the requests received so far.
//
// Returns:
//   - []recordedRequest: the requests, in order.
func (w *webhook) sent() []recordedRequest {
	w.mu.Lock()
	defer w.mu.Unlock()

	return append([]recordedRequest(nil), w.requests...)
}

// Error returns the error message.
//
// Returns:
//   - string: the message.
func (timeoutError) Error() string { return "i/o timeout" }

// Temporary reports that the error is not temporary.
//
// Returns:
//   - bool: false.
func (timeoutError) Temporary() bool { return false }

// Timeout reports that the error is a timeout.
//
// Returns:
//   - bool: true.
func (timeoutError) Timeout() bool { return true }

// RoundTrip calls f with the request.
//
// Parameters:
//   - req: the request to send.
//
// Returns:
//   - *http.Response: the response from f.
//   - error: the error from f.
func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// TestIntegrationSendPlainRequest verifies the request a plain Send makes for
// a service initialized from a URL.
//
// The request is a JSON POST to the webhook API URL with the Shoutrrr user
// agent. The thread, username, avatar, title, colors, and line splitting come
// from the URL and the send params. The message text is carried exactly.
func TestIntegrationSendPlainRequest(t *testing.T) {
	t.Parallel()

	// tests lists service URLs, params, and messages with the URL and JSON body
	// the request should have.
	tests := []struct {
		name     string
		rawURL   string
		params   *types.Params
		message  string
		wantURL  string
		wantBody string
	}{
		{
			name:     "plain message",
			rawURL:   testServiceURL,
			message:  testMessage,
			wantURL:  testPostURL,
			wantBody: `{"content":"Test message","allowed_mentions":{"parse":[]}}`,
		},
		{
			name:     "empty params",
			rawURL:   testServiceURL,
			params:   &types.Params{},
			message:  testMessage,
			wantURL:  testPostURL,
			wantBody: `{"content":"Test message","allowed_mentions":{"parse":[]}}`,
		},
		{
			name:     "numeric webhook ID and token",
			rawURL:   "discord://123@456",
			message:  testMessage,
			wantURL:  testHooksBaseURL + "/456/123?wait=true",
			wantBody: `{"content":"Test message","allowed_mentions":{"parse":[]}}`,
		},
		{
			name:     "token with reserved characters",
			rawURL:   "discord://a%3Fc%23d%25zz@456",
			message:  testMessage,
			wantURL:  testHooksBaseURL + "/456/a%3Fc%23d%25zz?wait=true",
			wantBody: `{"content":"Test message","allowed_mentions":{"parse":[]}}`,
		},
		{
			name:     "thread from the URL",
			rawURL:   testServiceURL + "?thread_id=123456789",
			message:  testMessage,
			wantURL:  testPostPath + "?thread_id=123456789&wait=true",
			wantBody: `{"content":"Test message","allowed_mentions":{"parse":[]}}`,
		},
		{
			name:     "thread ID with surrounding spaces",
			rawURL:   testServiceURL + "?thread_id=%20%20123456789%20%20",
			message:  testMessage,
			wantURL:  testPostPath + "?thread_id=123456789&wait=true",
			wantBody: `{"content":"Test message","allowed_mentions":{"parse":[]}}`,
		},
		{
			name:     "thread from params replaces the URL's",
			rawURL:   testServiceURL + "?thread_id=111222333",
			params:   &types.Params{"thread_id": "444555666"},
			message:  testMessage,
			wantURL:  testPostPath + "?thread_id=444555666&wait=true",
			wantBody: `{"content":"Test message","allowed_mentions":{"parse":[]}}`,
		},
		{
			name:     "username and avatar from the URL",
			rawURL:   testServiceURL + "?username=URLBot&avatar=https://example.com/url-avatar.png",
			message:  testMessage,
			wantURL:  testPostURL,
			wantBody: `{"content":"Test message","username":"URLBot","avatar_url":"https://example.com/url-avatar.png","allowed_mentions":{"parse":[]}}`,
		},
		{
			name:     "username and avatar from params",
			rawURL:   testServiceURL,
			params:   &types.Params{"username": "テストボット", "avatar": "https://example.com/avatar.png?size=128"},
			message:  testMessage,
			wantURL:  testPostURL,
			wantBody: `{"content":"Test message","username":"テストボット","avatar_url":"https://example.com/avatar.png?size=128","allowed_mentions":{"parse":[]}}`,
		},
		{
			name:     "params replace the URL's username",
			rawURL:   testServiceURL + "?username=URLBot",
			params:   &types.Params{"username": "ParamBot"},
			message:  testMessage,
			wantURL:  testPostURL,
			wantBody: `{"content":"Test message","username":"ParamBot","allowed_mentions":{"parse":[]}}`,
		},
		{
			name:     "avatarurl alias with a data URL",
			rawURL:   testServiceURL,
			params:   &types.Params{"avatarurl": "data:image/png;base64,iVBORw0KGgo="},
			message:  testMessage,
			wantURL:  testPostURL,
			wantBody: `{"content":"Test message","avatar_url":"data:image/png;base64,iVBORw0KGgo=","allowed_mentions":{"parse":[]}}`,
		},
		{
			name:     "thread with username and avatar",
			rawURL:   testServiceURL + "?thread_id=555666777",
			params:   &types.Params{"username": "ThreadBot", "avatar": "https://example.com/thread-avatar.png"},
			message:  "Thread message with custom appearance",
			wantURL:  testPostPath + "?thread_id=555666777&wait=true",
			wantBody: `{"content":"Thread message with custom appearance","username":"ThreadBot","avatar_url":"https://example.com/thread-avatar.png","allowed_mentions":{"parse":[]}}`,
		},
		{
			name:     "title from params makes an embed with the default color",
			rawURL:   testServiceURL,
			params:   &types.Params{"title": "Custom Title"},
			message:  testMessage,
			wantURL:  testPostURL,
			wantBody: `{"embeds":[{"title":"Custom Title","description":"Test message","color":5298687}],"allowed_mentions":{"parse":[]}}`,
		},
		{
			name:     "title and hex color from the URL",
			rawURL:   testServiceURL + "?title=Alert&color=ff0000",
			message:  testMessage,
			wantURL:  testPostURL,
			wantBody: `{"embeds":[{"title":"Alert","description":"Test message","color":16711680}],"allowed_mentions":{"parse":[]}}`,
		},
		{
			name:     "color with a hash prefix from params",
			rawURL:   testServiceURL,
			params:   &types.Params{"title": "Alert", "color": "#00ff00"},
			message:  testMessage,
			wantURL:  testPostURL,
			wantBody: `{"embeds":[{"title":"Alert","description":"Test message","color":65280}],"allowed_mentions":{"parse":[]}}`,
		},
		{
			name:   "every param together, with color digits read as hex",
			rawURL: testServiceURL,
			params: &types.Params{
				"username":   "ComplexBot",
				"avatar":     "https://example.com/complex-avatar.png",
				"color":      "16776960",
				"title":      "Complex Test",
				"splitLines": "false",
			},
			message:  "Complex parameter combination test",
			wantURL:  testPostURL,
			wantBody: `{"embeds":[{"title":"Complex Test","description":"Complex parameter combination test","color":376924512}],"username":"ComplexBot","avatar_url":"https://example.com/complex-avatar.png","allowed_mentions":{"parse":[]}}`,
		},
		{
			name:     "each line becomes an embed and empty lines are skipped",
			rawURL:   testServiceURL,
			message:  "Line 1\nLine 2\n\nLine 3",
			wantURL:  testPostURL,
			wantBody: `{"embeds":[{"description":"Line 1","color":5298687},{"description":"Line 2","color":5298687},{"description":"Line 3","color":5298687}],"allowed_mentions":{"parse":[]}}`,
		},
		{
			name:     "lines stay together when splitLines is off",
			rawURL:   testServiceURL,
			params:   &types.Params{"splitLines": "false"},
			message:  "Line 1\nLine 2",
			wantURL:  testPostURL,
			wantBody: `{"content":"Line 1\nLine 2","allowed_mentions":{"parse":[]}}`,
		},
		{
			name:     "unicode text",
			rawURL:   testServiceURL,
			message:  "Hello 🌍 世界 こんにちは مرحبا café naïve",
			wantURL:  testPostURL,
			wantBody: `{"content":"Hello 🌍 世界 こんにちは مرحبا café naïve","allowed_mentions":{"parse":[]}}`,
		},
		{
			name:     "zero-width spaces",
			rawURL:   testServiceURL,
			message:  "test\u200bhidden\u200btext",
			wantURL:  testPostURL,
			wantBody: `{"content":"test\u200bhidden\u200btext","allowed_mentions":{"parse":[]}}`,
		},
		{
			name:     "control characters",
			rawURL:   testServiceURL,
			message:  "Col1\tCol2\x00More\x1b[31mRed\x1b[0m\fPage\vTab\bEnd",
			wantURL:  testPostURL,
			wantBody: `{"content":"Col1\tCol2\u0000More\u001b[31mRed\u001b[0m\fPage\u000bTab\bEnd","allowed_mentions":{"parse":[]}}`,
		},
		{
			name:     "invalid UTF-8 becomes replacement characters",
			rawURL:   testServiceURL,
			message:  string([]byte{0x80, 0x81, 0x82}),
			wantURL:  testPostURL,
			wantBody: `{"content":"\ufffd\ufffd\ufffd","allowed_mentions":{"parse":[]}}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client, hook := newWebhook(t, noContent)

			require.NoError(t, newService(t, tt.rawURL, client).Send(tt.message, tt.params))

			sent := hook.sent()
			require.Len(t, sent, 1)
			assert.Equal(t, http.MethodPost, sent[0].method)
			assert.Equal(t, tt.wantURL, sent[0].url)
			assert.Equal(t, "application/json", sent[0].header.Get("Content-Type"))
			assert.Equal(t, meta.UserAgent(), sent[0].header.Get("User-Agent"))
			assert.JSONEq(t, tt.wantBody, string(sent[0].body))
		})
	}
}

// TestIntegrationSendParamsApplyToOneSend verifies that send params change
// only the send they are passed to, so the next send uses the URL's settings.
func TestIntegrationSendParamsApplyToOneSend(t *testing.T) {
	t.Parallel()

	client, hook := newWebhook(t, noContent, noContent)
	service := newService(t, testServiceURL+"?thread_id=123", client)

	require.NoError(t, service.Send("First", &types.Params{"username": "OnceBot", "thread_id": "456", "title": "Once"}))
	require.NoError(t, service.Send("Second", nil))

	sent := hook.sent()
	require.Len(t, sent, 2)
	assert.Equal(t, testPostPath+"?thread_id=456&wait=true", sent[0].url)
	assert.JSONEq(t, `{"embeds":[{"title":"Once","description":"First","color":5298687}],"username":"OnceBot","allowed_mentions":{"parse":[]}}`, string(sent[0].body))
	assert.Equal(t, testPostPath+"?thread_id=123&wait=true", sent[1].url)
	assert.JSONEq(t, `{"content":"Second","allowed_mentions":{"parse":[]}}`, string(sent[1].body))
}

// TestIntegrationSendJSONMode verifies that JSON mode posts the message
// unchanged as the request body, even when it is not valid JSON. The json
// query option, the /raw path, and a json param each turn it on. The request
// goes to the thread that the URL or the params name.
func TestIntegrationSendJSONMode(t *testing.T) {
	t.Parallel()

	// tests lists JSON mode service URLs and messages with the URL the request
	// should go to.
	tests := []struct {
		params  *types.Params
		name    string
		rawURL  string
		message string
		wantURL string
	}{
		{
			name:    "json option",
			rawURL:  testServiceURL + "?json=true",
			message: `{"content": "Raw JSON message", "tts": true, "embeds": [{"title": "JSON Embed"}]}`,
			wantURL: testPostURL,
		},
		{
			name:    "raw path",
			rawURL:  testServiceURL + "/raw",
			message: `{"content": "Raw JSON message"}`,
			wantURL: testPostURL,
		},
		{
			name:    "invalid JSON is passed through",
			rawURL:  testServiceURL + "?json=true",
			message: `{"invalid": json}`,
			wantURL: testPostURL,
		},
		{
			name:    "thread from the URL",
			rawURL:  testServiceURL + "?json=true&thread_id=987654321",
			message: `{"content": "Thread JSON message"}`,
			wantURL: testPostPath + "?thread_id=987654321&wait=true",
		},
		{
			name:    "json from params",
			rawURL:  testServiceURL,
			params:  &types.Params{"json": "yes"},
			message: `{"content": "Raw JSON message"}`,
			wantURL: testPostURL,
		},
		{
			name:    "thread from params replaces the URL's",
			rawURL:  testServiceURL + "?json=true&thread_id=987654321",
			params:  &types.Params{"thread_id": "444555666"},
			message: `{"content": "Thread JSON message"}`,
			wantURL: testPostPath + "?thread_id=444555666&wait=true",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client, hook := newWebhook(t, noContent)

			require.NoError(t, newService(t, tt.rawURL, client).Send(tt.message, tt.params))

			sent := hook.sent()
			require.Len(t, sent, 1)
			assert.Equal(t, tt.wantURL, sent[0].url)
			assert.Equal(t, "application/json", sent[0].header.Get("Content-Type"))
			assert.Equal(t, tt.message, string(sent[0].body))
		})
	}
}

// TestIntegrationSendLongMessage verifies that a long message is spread over
// as many requests as Discord's limits need.
//
// Message content stays within 2000 characters and each embed description
// within 4096. No request goes over the total size, including its title and
// each embed's level footer, or over the embed count. The text survives intact. With lines split, a line
// is sent whole up to 4096 characters and shortened past that.
func TestIntegrationSendLongMessage(t *testing.T) {
	t.Parallel()

	shortLines := make([]string, 25)
	for i := range shortLines {
		shortLines[i] = "Line " + strconv.Itoa(i+1)
	}

	longLines := make([]string, 12)
	for i := range longLines {
		longLines[i] = strings.Repeat(strconv.Itoa(i%10), 1000)
	}

	chunked := strings.Repeat("a", 2*discord.TotalChunkSize+500)

	// tests lists long messages with the number of requests they need, the
	// separator between the sent pieces, and the text the pieces join to.
	tests := []struct {
		name         string
		rawURL       string
		params       *types.Params
		message      string
		separator    string
		wantText     string
		wantRequests int
	}{
		{
			name:         "chunked when lines are not split",
			rawURL:       testServiceURL + "?splitLines=false",
			message:      chunked,
			wantText:     chunked,
			wantRequests: 3,
		},
		{
			name:         "lines batched by embed count",
			rawURL:       testServiceURL,
			message:      strings.Join(shortLines, "\n"),
			separator:    "\n",
			wantText:     strings.Join(shortLines, "\n"),
			wantRequests: 3,
		},
		{
			name:         "lines batched by total length with a title on each batch",
			rawURL:       testServiceURL,
			params:       &types.Params{"title": strings.Repeat("t", 100)},
			message:      strings.Join(longLines, "\n"),
			separator:    "\n",
			wantText:     strings.Join(longLines, "\n"),
			wantRequests: 3,
		},
		{
			name:         "lines batched by total length with a level footer on each embed",
			rawURL:       testServiceURL,
			params:       &types.Params{"level": "Info"},
			message:      strings.Repeat("0", 3000) + "\n" + strings.Repeat("1", 3000),
			separator:    "\n",
			wantText:     strings.Repeat("0", 3000) + "\n" + strings.Repeat("1", 3000),
			wantRequests: 2,
		},
		{
			name:         "chunks batched by total length with a level footer on each embed",
			rawURL:       testServiceURL + "?splitLines=false",
			params:       &types.Params{"level": "Info"},
			message:      chunked,
			wantText:     chunked,
			wantRequests: 3,
		},
		{
			name:         "line longer than message content sent whole when lines are split",
			rawURL:       testServiceURL,
			message:      strings.Repeat("a", discord.ChunkSize+1000),
			wantText:     strings.Repeat("a", discord.ChunkSize+1000),
			wantRequests: 1,
		},
		{
			name:         "line at the embed description limit sent whole when lines are split",
			rawURL:       testServiceURL,
			message:      strings.Repeat("a", embedDescriptionLimit),
			wantText:     strings.Repeat("a", embedDescriptionLimit),
			wantRequests: 1,
		},
		{
			name:         "line past the embed description limit shortened when lines are split",
			rawURL:       testServiceURL,
			message:      strings.Repeat("a", embedDescriptionLimit+1),
			wantText:     strings.Repeat("a", embedDescriptionLimit-len(" [...]")) + " [...]",
			wantRequests: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client, hook := newWebhook(t, repeatReply(noContent, tt.wantRequests)...)

			require.NoError(t, newService(t, tt.rawURL, client).Send(tt.message, tt.params))

			var title string
			if tt.params != nil {
				title = (*tt.params)["title"]
			}

			var pieces []string

			for _, req := range hook.sent() {
				payload := decodePayload(t, req.body)
				total := utf8.RuneCountInString(payload.Content)

				assert.LessOrEqual(t, total, discord.ChunkSize, "message content holds up to 2000 characters")

				if payload.Content != "" {
					pieces = append(pieces, payload.Content)
				}

				assert.LessOrEqual(t, len(payload.Embeds), discord.MaxEmbeds)

				for i, embed := range payload.Embeds {
					if i == 0 {
						assert.Equal(t, title, embed.Title)
					}

					assert.LessOrEqual(t, utf8.RuneCountInString(embed.Description), embedDescriptionLimit)
					total += utf8.RuneCountInString(embed.Title) + utf8.RuneCountInString(embed.Description)

					if embed.Footer != nil {
						total += utf8.RuneCountInString(embed.Footer.Text)
					}

					pieces = append(pieces, embed.Description)
				}

				assert.LessOrEqual(t, total, discord.TotalChunkSize)
			}

			assert.Equal(t, tt.wantText, strings.Join(pieces, tt.separator))
		})
	}
}

// TestIntegrationSendMentions verifies that the mentions key pings from the
// first request of each send, and that nothing else pings.
//
// A short message stays content with the mentions in front of it. A message
// sent as embeds gets the mentions as its content. A message that fits as
// content only without the mentions goes as an embed. Later requests of a
// long send ping no one. The allowed mentions let exactly the configured
// mentions ping. A mentions param sets them per send. A send without
// mentions lets no mention in its text ping. JSON mode sends its payload as
// it is. TestIntegrationRejectedBeforeSending covers a mention that cannot be
// read.
func TestIntegrationSendMentions(t *testing.T) {
	t.Parallel()

	const role = "123456789012345678"

	pingHereAndRole := &wireAllowedMentions{Parse: []string{"everyone"}, Users: nil, Roles: []string{role}}
	pingNone := &wireAllowedMentions{Parse: []string{}, Users: nil, Roles: nil}
	nearlyFull := strings.Repeat("a", discord.ChunkSize-5)

	// tests lists sends with the payload each request should carry.
	tests := []struct {
		name     string
		rawURL   string
		params   *types.Params
		message  string
		requests int
		want     []wirePayload
	}{
		{
			name:     "short message stays content",
			rawURL:   testServiceURL + "?mentions=here,role:" + role,
			message:  "Backup failed",
			requests: 1,
			want:     []wirePayload{{Content: "@here <@&" + role + "> Backup failed", AllowedMentions: pingHereAndRole}},
		},
		{
			name:     "embed message gets the mentions as content",
			rawURL:   testServiceURL + "?mentions=here,role:" + role + "&title=Watchtower",
			message:  "Updated 3 containers",
			requests: 1,
			want: []wirePayload{{
				Content:         "@here <@&" + role + ">",
				Embeds:          []wireEmbed{{Title: "Watchtower", Description: "Updated 3 containers"}},
				AllowedMentions: pingHereAndRole,
			}},
		},
		{
			name:     "message that fills content with the mentions stays content",
			rawURL:   testServiceURL + "?mentions=user:42",
			message:  strings.Repeat("a", discord.ChunkSize-6),
			requests: 1,
			want: []wirePayload{{
				Content:         "<@42> " + strings.Repeat("a", discord.ChunkSize-6),
				AllowedMentions: &wireAllowedMentions{Parse: []string{}, Users: []string{"42"}, Roles: nil},
			}},
		},
		{
			name:     "multi-byte message that fills content with the mentions stays content",
			rawURL:   testServiceURL + "?mentions=user:42",
			message:  strings.Repeat("\u00e9", discord.ChunkSize-6),
			requests: 1,
			want: []wirePayload{{
				Content:         "<@42> " + strings.Repeat("\u00e9", discord.ChunkSize-6),
				AllowedMentions: &wireAllowedMentions{Parse: []string{}, Users: []string{"42"}, Roles: nil},
			}},
		},
		{
			name:     "message too long for content with the mentions goes as an embed",
			rawURL:   testServiceURL + "?mentions=user:42",
			message:  nearlyFull,
			requests: 1,
			want: []wirePayload{{
				Content:         "<@42>",
				Embeds:          []wireEmbed{{Description: nearlyFull}},
				AllowedMentions: &wireAllowedMentions{Parse: []string{}, Users: []string{"42"}, Roles: nil},
			}},
		},
		{
			name:     "message moved into an embed keeps its level",
			rawURL:   testServiceURL + "?mentions=user:42",
			params:   &types.Params{"level": "Info"},
			message:  nearlyFull,
			requests: 1,
			want: []wirePayload{{
				Content:         "<@42>",
				Embeds:          []wireEmbed{{Description: nearlyFull, Footer: &wireFooter{Text: "Info"}}},
				AllowedMentions: &wireAllowedMentions{Parse: []string{}, Users: []string{"42"}, Roles: nil},
			}},
		},
		{
			name:     "later requests ping no one",
			rawURL:   testServiceURL + "?mentions=everyone&splitLines=no",
			message:  strings.Repeat("a", discord.TotalChunkSize+100),
			requests: 2,
			want: []wirePayload{
				{
					Content: "@everyone",
					Embeds: []wireEmbed{
						{Description: strings.Repeat("a", 2000)},
						{Description: strings.Repeat("a", 2000)},
						{Description: strings.Repeat("a", 2000)},
					},
					AllowedMentions: &wireAllowedMentions{Parse: []string{"everyone"}, Users: nil, Roles: nil},
				},
				{Embeds: []wireEmbed{{Description: strings.Repeat("a", 100)}}, AllowedMentions: pingNone},
			},
		},
		{
			name:     "mentions param",
			rawURL:   testServiceURL,
			params:   &types.Params{"mentions": "here"},
			message:  "Disk full",
			requests: 1,
			want:     []wirePayload{{Content: "@here Disk full", AllowedMentions: &wireAllowedMentions{Parse: []string{"everyone"}, Users: nil, Roles: nil}}},
		},
		{
			name:     "mentions in the text alone ping no one",
			rawURL:   testServiceURL,
			message:  "@everyone deployed <@42>",
			requests: 1,
			want:     []wirePayload{{Content: "@everyone deployed <@42>", AllowedMentions: pingNone}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client, hook := newWebhook(t, repeatReply(noContent, tt.requests)...)

			require.NoError(t, newService(t, tt.rawURL, client).Send(tt.message, tt.params))

			sent := hook.sent()
			require.Len(t, sent, len(tt.want))

			for i, req := range sent {
				assert.Equal(t, tt.want[i], decodePayload(t, req.body), "request %d", i)
			}
		})
	}

	t.Run("rich send with a file", func(t *testing.T) {
		t.Parallel()

		client, hook := newWebhook(t, noContent)
		service := newService(t, testServiceURL+"?mentions=here", client)
		items := []types.MessageItem{{Text: "Report", File: &types.File{Name: "report.txt", Data: []byte("body")}}}

		require.NoError(t, service.SendItemsContext(t.Context(), items, nil))

		payloadJSON, _ := readMultipart(t, hook.sent()[0])
		payload := decodePayload(t, []byte(payloadJSON))
		assert.Equal(t, "@here", payload.Content)
		assert.Equal(t, &wireAllowedMentions{Parse: []string{"everyone"}, Users: nil, Roles: nil}, payload.AllowedMentions)
	})

	t.Run("JSON mode sends its payload as it is", func(t *testing.T) {
		t.Parallel()

		client, hook := newWebhook(t, noContent)
		message := `{"content":"raw"}`

		require.NoError(t, newService(t, testServiceURL+"?json=true&mentions=here", client).Send(message, nil))
		assert.JSONEq(t, message, string(hook.sent()[0].body))
	})
}

// TestIntegrationSendThreadName verifies that thread_name creates one thread
// per send.
//
// The first request of a send carries the name and creates the thread. Later
// requests carry no name and go into the thread that the channel_id of the
// returned message names. A send without a thread name stays in the channel.
// A first request that Discord rejected leaves the name to the next. After a
// first reply that names no thread, or no answer at all, the rest of the send
// fails without a request. A retried first request keeps the name. A thread
// name param applies to one send. A rich send with a file carries the name in
// payload_json. TestIntegrationRejectedBeforeSending covers a name with a
// thread ID and a name over 100 characters.
func TestIntegrationSendThreadName(t *testing.T) {
	t.Parallel()

	const threadID = "222333444555666777"

	created := reply{status: http.StatusOK, body: `{"id":"` + threadID + `","channel_id":"` + threadID + `"}`}
	threadURL := testPostPath + "?thread_id=" + threadID + "&wait=true"
	long := strings.Repeat("a", discord.TotalChunkSize+100)

	// request is the URL, thread name, and content one request should carry.
	type request struct {
		url        string
		threadName string
		content    string
	}

	// tests lists sends with the replies they get, the requests they should
	// make, and the error to expect, if any.
	tests := []struct {
		wantErr  error
		params   *types.Params
		name     string
		rawURL   string
		message  string
		replies  []reply
		requests []request
	}{
		{
			name:     "one request creates the thread",
			rawURL:   testServiceURL + "?thread_name=Deploy",
			message:  "Deployed",
			replies:  []reply{created},
			requests: []request{{testPostURL, "Deploy", "Deployed"}},
		},
		{
			name:     "later requests go into the thread",
			rawURL:   testServiceURL + "?thread_name=Deploy&splitLines=no",
			message:  long,
			replies:  []reply{created, noContent},
			requests: []request{{testPostURL, "Deploy", ""}, {threadURL, "", ""}},
		},
		{
			name:     "retried first request keeps the name",
			rawURL:   testServiceURL + "?thread_name=Deploy&splitLines=no",
			message:  long,
			replies:  []reply{{status: http.StatusTooManyRequests, header: http.Header{"Retry-After": {"0"}}}, created, noContent},
			requests: []request{{testPostURL, "Deploy", ""}, {testPostURL, "Deploy", ""}, {threadURL, "", ""}},
		},
		{
			name:     "send without a thread name stays in the channel",
			rawURL:   testServiceURL + "?splitLines=no",
			message:  long,
			replies:  []reply{created, noContent},
			requests: []request{{testPostURL, "", ""}, {testPostURL, "", ""}},
		},
		{
			name:     "thread name param",
			rawURL:   testServiceURL,
			params:   &types.Params{"thread_name": " Incident 7 "},
			message:  "Disk full",
			replies:  []reply{created},
			requests: []request{{testPostURL, "Incident 7", "Disk full"}},
		},
		{
			name:     "rejected first request leaves the thread and mentions to the next",
			rawURL:   testServiceURL + "?thread_name=Deploy&mentions=here&splitLines=no",
			message:  long,
			replies:  []reply{{status: http.StatusBadRequest, body: `{"message": "Invalid Form Body"}`}, created},
			requests: []request{{testPostURL, "Deploy", "@here"}, {testPostURL, "Deploy", "@here"}},
			wantErr:  discord.ErrUnexpectedStatus,
		},
		{
			name:     "first request rate limited past the budget leaves the thread and mentions to the next",
			rawURL:   testServiceURL + "?thread_name=Deploy&mentions=here&splitLines=no",
			message:  long,
			replies:  []reply{{status: http.StatusTooManyRequests, header: http.Header{"Retry-After": {"600"}}}, created},
			requests: []request{{testPostURL, "Deploy", "@here"}, {testPostURL, "Deploy", "@here"}},
			wantErr:  discord.ErrRateLimited,
		},
		{
			name:     "reply without a usable channel ID leaves the thread unknown",
			rawURL:   testServiceURL + "?thread_name=Deploy&splitLines=no",
			message:  long,
			replies:  []reply{{status: http.StatusOK, body: `{"id":"1","channel_id":"not-a-snowflake"}`}},
			requests: []request{{testPostURL, "Deploy", ""}},
			wantErr:  discord.ErrThreadUnknown,
		},
		{
			name:     "reply cut off after the channel ID leaves the thread unknown",
			rawURL:   testServiceURL + "?thread_name=Deploy&splitLines=no",
			message:  long,
			replies:  []reply{{status: http.StatusOK, body: `{"channel_id":"` + threadID + `"`}},
			requests: []request{{testPostURL, "Deploy", ""}},
			wantErr:  discord.ErrThreadUnknown,
		},
		{
			name:     "first request without an answer leaves the thread unknown",
			rawURL:   testServiceURL + "?thread_name=Deploy&splitLines=no",
			message:  long,
			replies:  []reply{{err: errNetwork}},
			requests: []request{{testPostURL, "Deploy", ""}},
			wantErr:  discord.ErrThreadUnknown,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client, hook := newWebhook(t, tt.replies...)

			err := newService(t, tt.rawURL, client).Send(tt.message, tt.params)
			if tt.wantErr == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, tt.wantErr)
			}

			sent := hook.sent()
			require.Len(t, sent, len(tt.requests))

			for i, req := range sent {
				payload := decodePayload(t, req.body)
				assert.Equal(t, request{url: req.url, threadName: payload.ThreadName, content: payload.Content}, tt.requests[i], "request %d", i)
			}
		})
	}

	t.Run("rich send with a file", func(t *testing.T) {
		t.Parallel()

		client, hook := newWebhook(t, created)
		service := newService(t, testServiceURL+"?thread_name=Report", client)
		items := []types.MessageItem{{Text: "Report", File: &types.File{Name: "report.txt", Data: []byte("body")}}}

		require.NoError(t, service.SendItemsContext(t.Context(), items, nil))

		payloadJSON, _ := readMultipart(t, hook.sent()[0])
		assert.Equal(t, "Report", decodePayload(t, []byte(payloadJSON)).ThreadName)
	})

	t.Run("JSON mode sends its payload as it is", func(t *testing.T) {
		t.Parallel()

		client, hook := newWebhook(t, noContent)
		message := `{"content":"raw"}`

		require.NoError(t, newService(t, testServiceURL+"?json=true&thread_name=Deploy", client).Send(message, nil))
		assert.JSONEq(t, message, string(hook.sent()[0].body))
	})
}

// TestIntegrationSendBatchFailure verifies that when one batch of a long
// message fails, the remaining batches are still sent and the send reports the
// failure.
func TestIntegrationSendBatchFailure(t *testing.T) {
	t.Parallel()

	client, hook := newWebhook(t, reply{status: http.StatusBadRequest, body: `{"message": "Invalid Form Body"}`}, noContent)
	service := newService(t, testServiceURL+"?splitLines=false", client)

	err := service.Send(strings.Repeat("a", discord.TotalChunkSize+100), nil)

	require.ErrorIs(t, err, discord.ErrUnexpectedStatus)
	assert.Contains(t, err.Error(), "failed to send discord notification")
	assert.Len(t, hook.sent(), 2)
}

// TestIntegrationSendItemsEmbeds verifies the JSON request SendItemsContext
// makes for rich items.
//
// A single plain item becomes plain content. Other items become embeds with
// the author, image, thumbnail, fields, level colors and footers, UTC
// timestamps, title, username, and avatar. The request goes to the configured
// thread.
func TestIntegrationSendItemsEmbeds(t *testing.T) {
	t.Parallel()

	// tests lists service URLs, params, and items with the URL and JSON body the
	// request should have.
	tests := []struct {
		name     string
		rawURL   string
		params   types.Params
		items    []types.MessageItem
		wantURL  string
		wantBody string
	}{
		{
			name:     "single plain item becomes content",
			rawURL:   testServiceURL,
			items:    []types.MessageItem{{Text: "Test plain text message"}},
			wantURL:  testPostURL,
			wantBody: `{"content":"Test plain text message","allowed_mentions":{"parse":[]}}`,
		},
		{
			name:   "embed with every part",
			rawURL: testServiceURL,
			items: []types.MessageItem{{
				Text: "Deployment finished",
				Fields: []types.Field{
					{Key: "embed_author_name", Value: "Test Author"},
					{Key: "embed_author_url", Value: "https://example.com/author"},
					{Key: "embed_author_icon_url", Value: "https://example.com/icon.png"},
					{Key: "embed_image_url", Value: "https://example.com/image.png"},
					{Key: "embed_thumbnail_url", Value: "https://example.com/thumb.png"},
					{Key: "Status", Value: "Active"},
					{Key: "Priority", Value: "High"},
					{Key: "Assignee", Value: "John Doe"},
				},
				Level:     types.Info,
				Timestamp: time.Date(2023, 12, 25, 13, 0, 0, 0, time.FixedZone("CET", 3600)),
			}},
			wantURL: testPostURL,
			wantBody: `{"embeds":[{
				"description":"Deployment finished",
				"color":2394367,
				"footer":{"text":"Info"},
				"timestamp":"2023-12-25T12:00:00Z",
				"author":{"name":"Test Author","url":"https://example.com/author","icon_url":"https://example.com/icon.png"},
				"image":{"url":"https://example.com/image.png"},
				"thumbnail":{"url":"https://example.com/thumb.png"},
				"fields":[{"name":"Status","value":"Active"},{"name":"Priority","value":"High"},{"name":"Assignee","value":"John Doe"}]
			}],"allowed_mentions":{"parse":[]}}`,
		},
		{
			name:   "several items with default level colors and a title",
			rawURL: testServiceURL,
			params: types.Params{"title": "Status report"},
			items: []types.MessageItem{
				{Text: "Disk full", Level: types.Error},
				{Text: "Disk almost full", Level: types.Warning},
				{Text: "Disk check ran", Level: types.Debug},
				{Text: "Disk report"},
			},
			wantURL: testPostURL,
			wantBody: `{"embeds":[
				{"title":"Status report","description":"Disk full","color":14026000,"footer":{"text":"Error"}},
				{"description":"Disk almost full","color":16761921,"footer":{"text":"Warning"}},
				{"description":"Disk check ran","color":8061099,"footer":{"text":"Debug"}},
				{"description":"Disk report","color":5298687}
			],"allowed_mentions":{"parse":[]}}`,
		},
		{
			name:   "level colors from the URL",
			rawURL: testServiceURL + "?colorError=ff0000&colorInfo=0x00ff00",
			items: []types.MessageItem{
				{Text: "Failed", Level: types.Error},
				{Text: "Recovered", Level: types.Info},
			},
			wantURL: testPostURL,
			wantBody: `{"embeds":[
				{"description":"Failed","color":16711680,"footer":{"text":"Error"}},
				{"description":"Recovered","color":65280,"footer":{"text":"Info"}}
			],"allowed_mentions":{"parse":[]}}`,
		},
		{
			name:    "several plain items become embeds",
			rawURL:  testServiceURL,
			items:   []types.MessageItem{{Text: "First message"}, {Text: "Second message"}, {Text: "Third message"}},
			wantURL: testPostURL,
			wantBody: `{"embeds":[
				{"description":"First message","color":5298687},
				{"description":"Second message","color":5298687},
				{"description":"Third message","color":5298687}
			],"allowed_mentions":{"parse":[]}}`,
		},
		{
			name:     "username and avatar from params",
			rawURL:   testServiceURL,
			params:   types.Params{"username": "TestBot", "avatar": "https://example.com/avatar.png"},
			items:    []types.MessageItem{{Text: "Message with params"}},
			wantURL:  testPostURL,
			wantBody: `{"content":"Message with params","username":"TestBot","avatar_url":"https://example.com/avatar.png","allowed_mentions":{"parse":[]}}`,
		},
		{
			name:   "embed sent to the thread from the URL",
			rawURL: testServiceURL + "?thread_id=888999000",
			items: []types.MessageItem{{
				Text:   "Thread message with rich embed",
				Fields: []types.Field{{Key: "Thread", Value: "Yes"}, {Key: "Type", Value: "Test"}},
				Level:  types.Info,
			}},
			wantURL: testPostPath + "?thread_id=888999000&wait=true",
			wantBody: `{"embeds":[{
				"description":"Thread message with rich embed",
				"color":2394367,
				"footer":{"text":"Info"},
				"fields":[{"name":"Thread","value":"Yes"},{"name":"Type","value":"Test"}]
			}],"allowed_mentions":{"parse":[]}}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client, hook := newWebhook(t, noContent)

			require.NoError(t, newService(t, tt.rawURL, client).SendItemsContext(t.Context(), tt.items, tt.params))

			sent := hook.sent()
			require.Len(t, sent, 1)
			assert.Equal(t, http.MethodPost, sent[0].method)
			assert.Equal(t, tt.wantURL, sent[0].url)
			assert.Equal(t, "application/json", sent[0].header.Get("Content-Type"))
			assert.Equal(t, meta.UserAgent(), sent[0].header.Get("User-Agent"))
			assert.JSONEq(t, tt.wantBody, string(sent[0].body))
		})
	}
}

// TestIntegrationSendItemsFiles verifies that items with files are sent as one
// multipart request.
//
// Its payload_json part holds an embed per item and an attachment entry per
// file. Each file has a files[n] part that carries its name and exact content.
func TestIntegrationSendItemsFiles(t *testing.T) {
	t.Parallel()

	largeData := make([]byte, 5*1024*1024)
	for i := range largeData {
		largeData[i] = byte(i % 256)
	}

	specialNames := []string{
		"file with spaces*star?question.txt",
		"file(1)[2]^caret|pipe.txt",
		"file+plus%percent$dollar@at.txt",
		`file"quote.txt`,
		`file\backslash.txt`,
		"file/slash.txt",
		"file:colon;semicolon<less>greater.txt",
		"file#hash&ampersand.txt",
		"file'apostrophe`backtick.txt",
		"",
	}

	specialItems := make([]types.MessageItem, 0, len(specialNames))
	specialFiles := make([]sentFile, 0, len(specialNames))

	for i, name := range specialNames {
		specialItems = append(specialItems, types.MessageItem{Text: "Test file", File: &types.File{Name: name, Data: []byte("content")}})
		specialFiles = append(specialFiles, sentFile{field: fmt.Sprintf("files[%d]", i), name: name, data: []byte("content")})
	}

	// tests lists service URLs, params, and items with the URL, payload_json
	// part, and file parts the request should have. wantPayload is compared when
	// set.
	tests := []struct {
		name        string
		rawURL      string
		params      types.Params
		items       []types.MessageItem
		wantURL     string
		wantPayload string
		wantFiles   []sentFile
	}{
		{
			name:        "single file",
			rawURL:      testServiceURL,
			items:       []types.MessageItem{{Text: "Test message with file", File: &types.File{Name: "test.txt", Data: []byte("test file content")}}},
			wantURL:     testPostURL,
			wantPayload: `{"embeds":[{"description":"Test message with file","color":5298687}],"attachments":[{"id":0,"filename":"test.txt"}],"allowed_mentions":{"parse":[]}}`,
			wantFiles:   []sentFile{{field: "files[0]", name: "test.txt", data: []byte("test file content")}},
		},
		{
			name:   "several files of different types",
			rawURL: testServiceURL,
			items: []types.MessageItem{
				{Text: "JSON", File: &types.File{Name: "data.json", Data: []byte(`{"key": "value"}`)}},
				{Text: "Binary", File: &types.File{Name: "data.bin", Data: []byte{0x00, 0x01, 0x02, 0xFF}}},
				{Text: "Image", File: &types.File{Name: "image.png", Data: []byte("fake png content")}},
				{Text: "Unicode", File: &types.File{Name: "unicode.txt", Data: []byte("Hello 世界 🌍 éñüñ")}},
			},
			wantURL: testPostURL,
			wantPayload: `{
				"embeds":[
					{"description":"JSON","color":5298687},
					{"description":"Binary","color":5298687},
					{"description":"Image","color":5298687},
					{"description":"Unicode","color":5298687}
				],
				"attachments":[
					{"id":0,"filename":"data.json"},
					{"id":1,"filename":"data.bin"},
					{"id":2,"filename":"image.png"},
					{"id":3,"filename":"unicode.txt"}
				],
				"allowed_mentions":{"parse":[]}
			}`,
			wantFiles: []sentFile{
				{field: "files[0]", name: "data.json", data: []byte(`{"key": "value"}`)},
				{field: "files[1]", name: "data.bin", data: []byte{0x00, 0x01, 0x02, 0xFF}},
				{field: "files[2]", name: "image.png", data: []byte("fake png content")},
				{field: "files[3]", name: "unicode.txt", data: []byte("Hello 世界 🌍 éñüñ")},
			},
		},
		{
			name:        "large file",
			rawURL:      testServiceURL,
			items:       []types.MessageItem{{Text: "Large file test", File: &types.File{Name: "large.bin", Data: largeData}}},
			wantURL:     testPostURL,
			wantPayload: `{"embeds":[{"description":"Large file test","color":5298687}],"attachments":[{"id":0,"filename":"large.bin"}],"allowed_mentions":{"parse":[]}}`,
			wantFiles:   []sentFile{{field: "files[0]", name: "large.bin", data: largeData}},
		},
		{
			name:        "empty file",
			rawURL:      testServiceURL,
			items:       []types.MessageItem{{Text: "Empty file", File: &types.File{Name: "empty.txt", Data: []byte{}}}},
			wantURL:     testPostURL,
			wantPayload: `{"embeds":[{"description":"Empty file","color":5298687}],"attachments":[{"id":0,"filename":"empty.txt"}],"allowed_mentions":{"parse":[]}}`,
			wantFiles:   []sentFile{{field: "files[0]", name: "empty.txt", data: []byte{}}},
		},
		{
			name:      "special characters in file names",
			rawURL:    testServiceURL,
			items:     specialItems,
			wantURL:   testPostURL,
			wantFiles: specialFiles,
		},
		{
			name:   "files with an embed, username, and thread",
			rawURL: testServiceURL + "?thread_id=111000222",
			params: types.Params{"username": "FileBot"},
			items: []types.MessageItem{
				{
					Text:   "First file in thread",
					Fields: []types.Field{{Key: "Build", Value: "42"}},
					Level:  types.Warning,
					File:   &types.File{Name: "file1.txt", Data: []byte("content 1")},
				},
				{Text: "Second file in thread", File: &types.File{Name: "file2.txt", Data: []byte("content 2")}},
			},
			wantURL: testPostPath + "?thread_id=111000222&wait=true",
			wantPayload: `{
				"embeds":[
					{"description":"First file in thread","color":16761921,"footer":{"text":"Warning"},"fields":[{"name":"Build","value":"42"}]},
					{"description":"Second file in thread","color":5298687}
				],
				"attachments":[{"id":0,"filename":"file1.txt"},{"id":1,"filename":"file2.txt"}],
				"username":"FileBot",
				"allowed_mentions":{"parse":[]}
			}`,
			wantFiles: []sentFile{
				{field: "files[0]", name: "file1.txt", data: []byte("content 1")},
				{field: "files[1]", name: "file2.txt", data: []byte("content 2")},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client, hook := newWebhook(t, noContent)

			require.NoError(t, newService(t, tt.rawURL, client).SendItemsContext(t.Context(), tt.items, tt.params))

			sent := hook.sent()
			require.Len(t, sent, 1)
			assert.Equal(t, http.MethodPost, sent[0].method)
			assert.Equal(t, tt.wantURL, sent[0].url)
			assert.Equal(t, meta.UserAgent(), sent[0].header.Get("User-Agent"))

			payloadJSON, files := readMultipart(t, sent[0])

			if tt.wantPayload != "" {
				assert.JSONEq(t, tt.wantPayload, payloadJSON)
			}

			payload := decodePayload(t, []byte(payloadJSON))
			assert.Len(t, payload.Embeds, len(tt.items))

			wantAttachments := make([]wireAttachment, 0, len(tt.wantFiles))
			for i, file := range tt.wantFiles {
				wantAttachments = append(wantAttachments, wireAttachment{Filename: file.name, ID: i})
			}

			assert.Equal(t, wantAttachments, payload.Attachments)
			assert.Equal(t, tt.wantFiles, files)
		})
	}
}

// TestIntegrationSendItemsBatches verifies that rich items past Discord's
// limit of 10 embeds per message are sent in further requests.
//
// Each request has the title on its first embed. It carries only its own
// items' files, numbered from zero. Every batch is sent as embeds, even a
// batch of one plain item.
func TestIntegrationSendItemsBatches(t *testing.T) {
	t.Parallel()

	const itemCount = discord.MaxEmbeds + 2

	plainItems := make([]types.MessageItem, itemCount)
	fileItems := make([]types.MessageItem, itemCount)

	for i := range itemCount {
		text := "Item " + strconv.Itoa(i)
		plainItems[i] = types.MessageItem{Text: text}
		fileItems[i] = types.MessageItem{Text: text, File: &types.File{Name: "file" + strconv.Itoa(i) + ".txt", Data: []byte(text)}}
	}

	t.Run("embeds", func(t *testing.T) {
		t.Parallel()

		client, hook := newWebhook(t, noContent, noContent)

		require.NoError(t, newService(t, testServiceURL, client).SendItemsContext(t.Context(), plainItems, types.Params{"title": "Report"}))

		sent := hook.sent()
		require.Len(t, sent, 2)

		for i, wantTexts := range [][]string{textsOf(plainItems[:discord.MaxEmbeds]), textsOf(plainItems[discord.MaxEmbeds:])} {
			payload := decodePayload(t, sent[i].body)
			require.Len(t, payload.Embeds, len(wantTexts))
			assert.Equal(t, "Report", payload.Embeds[0].Title)

			for j, embed := range payload.Embeds {
				assert.Equal(t, wantTexts[j], embed.Description)
			}
		}
	})

	t.Run("files", func(t *testing.T) {
		t.Parallel()

		client, hook := newWebhook(t, noContent, noContent)

		require.NoError(t, newService(t, testServiceURL, client).SendItemsContext(t.Context(), fileItems, nil))

		sent := hook.sent()
		require.Len(t, sent, 2)

		for i, batch := range [][]types.MessageItem{fileItems[:discord.MaxEmbeds], fileItems[discord.MaxEmbeds:]} {
			payloadJSON, files := readMultipart(t, sent[i])
			payload := decodePayload(t, []byte(payloadJSON))

			wantAttachments := make([]wireAttachment, 0, len(batch))
			wantFiles := make([]sentFile, 0, len(batch))

			for j, item := range batch {
				wantAttachments = append(wantAttachments, wireAttachment{Filename: item.File.Name, ID: j})
				wantFiles = append(wantFiles, sentFile{field: fmt.Sprintf("files[%d]", j), name: item.File.Name, data: item.File.Data})
			}

			assert.Len(t, payload.Embeds, len(batch))
			assert.Equal(t, wantAttachments, payload.Attachments)
			assert.Equal(t, wantFiles, files)
		}
	})

	t.Run("single plain item in the last batch", func(t *testing.T) {
		t.Parallel()

		long := strings.Repeat("a", discord.ChunkSize+1)
		items := append(slices.Clone(plainItems[:discord.MaxEmbeds]), types.MessageItem{Text: long})

		client, hook := newWebhook(t, noContent, noContent)

		require.NoError(t, newService(t, testServiceURL, client).SendItemsContext(t.Context(), items, nil))

		sent := hook.sent()
		require.Len(t, sent, 2)

		payload := decodePayload(t, sent[1].body)
		assert.Empty(t, payload.Content)
		require.Len(t, payload.Embeds, 1)
		assert.Equal(t, long, payload.Embeds[0].Description)
	})

	t.Run("failed batch", func(t *testing.T) {
		t.Parallel()

		client, hook := newWebhook(t, reply{status: http.StatusBadRequest, body: `{"message": "Invalid Form Body"}`}, noContent)

		err := newService(t, testServiceURL, client).SendItemsContext(t.Context(), plainItems, nil)

		require.ErrorIs(t, err, discord.ErrUnexpectedStatus)
		assert.Len(t, hook.sent(), 2)
	})
}

// TestIntegrationSendItemsEmbedLimits verifies that rich sends stay within
// Discord's embed limits.
//
// Text past a field's limit is shortened with " [...]", and fields past the
// 25th are left out. A long single plain item is sent as an embed instead of
// content. Items are batched so that a message's embeds, with the title, stay
// within 6000 characters. A single item over that total drops fields from the
// end.
func TestIntegrationSendItemsEmbedLimits(t *testing.T) {
	t.Parallel()

	shortened := func(r string, limit int) string {
		return strings.Repeat(r, limit-len(" [...]")) + " [...]"
	}

	manyFields := make([]types.Field, 30)
	for i := range manyFields {
		manyFields[i] = types.Field{Key: "f" + strconv.Itoa(i), Value: "v"}
	}

	bigFields := make([]types.Field, 25)
	for i := range bigFields {
		bigFields[i] = types.Field{Key: fmt.Sprintf("%0100d", i), Value: strings.Repeat("v", 1000)}
	}

	// infoFooter is the footer of an embed at the Info level.
	infoFooter := &wireFooter{Text: "Info"}

	itemsOf := func(count, length int, level types.MessageLevel) []types.MessageItem {
		items := make([]types.MessageItem, count)
		for i := range items {
			items[i] = types.MessageItem{Text: strings.Repeat(strconv.Itoa(i), length), Level: level}
		}

		return items
	}

	// tests lists items and params with the embeds each request should carry.
	tests := []struct {
		params types.Params
		name   string
		items  []types.MessageItem
		want   [][]wireEmbed
	}{
		{
			name:  "long description",
			items: []types.MessageItem{{Text: strings.Repeat("a", 5000), Level: types.Info}},
			want:  [][]wireEmbed{{{Description: shortened("a", 4096), Footer: infoFooter}}},
		},
		{
			name:  "long single plain item",
			items: []types.MessageItem{{Text: strings.Repeat("a", discord.ChunkSize+1)}},
			want:  [][]wireEmbed{{{Description: strings.Repeat("a", discord.ChunkSize+1)}}},
		},
		{
			name:   "long title",
			params: types.Params{"title": strings.Repeat("t", 300)},
			items:  []types.MessageItem{{Text: "body"}},
			want:   [][]wireEmbed{{{Title: shortened("t", 256), Description: "body"}}},
		},
		{
			name:  "fields past the 25th",
			items: []types.MessageItem{{Text: "body", Fields: manyFields}},
			want: [][]wireEmbed{{{Description: "body", Fields: func() []wireField {
				fields := make([]wireField, 25)
				for i := range fields {
					fields[i] = wireField{Name: "f" + strconv.Itoa(i), Value: "v"}
				}

				return fields
			}()}}},
		},
		{
			name: "long field name, field value, and author name",
			items: []types.MessageItem{{Text: "body", Fields: []types.Field{
				{Key: strings.Repeat("n", 300), Value: strings.Repeat("v", 1500)},
				{Key: "embed_author_name", Value: strings.Repeat("a", 300)},
			}}},
			want: [][]wireEmbed{{{
				Author:      &wireAuthor{Name: shortened("a", 256)},
				Description: "body",
				Fields:      []wireField{{Name: shortened("n", 256), Value: shortened("v", 1024)}},
			}}},
		},
		{
			name:  "batched by combined length",
			items: itemsOf(4, 2000, types.Info),
			want: [][]wireEmbed{
				{{Description: strings.Repeat("0", 2000), Footer: infoFooter}, {Description: strings.Repeat("1", 2000), Footer: infoFooter}},
				{{Description: strings.Repeat("2", 2000), Footer: infoFooter}, {Description: strings.Repeat("3", 2000), Footer: infoFooter}},
			},
		},
		{
			name:   "title counted in each batch",
			params: types.Params{"title": strings.Repeat("t", 100)},
			items:  itemsOf(3, 1990, types.Unknown),
			want: [][]wireEmbed{
				{{Title: strings.Repeat("t", 100), Description: strings.Repeat("0", 1990)}, {Description: strings.Repeat("1", 1990)}},
				{{Title: strings.Repeat("t", 100), Description: strings.Repeat("2", 1990)}},
			},
		},
		{
			name:  "single item over the combined length",
			items: []types.MessageItem{{Text: strings.Repeat("d", 4000), Fields: bigFields}},
			want: [][]wireEmbed{{{
				Description: strings.Repeat("d", 4000),
				Fields:      []wireField{{Name: fmt.Sprintf("%0100d", 0), Value: strings.Repeat("v", 1000)}},
			}}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client, hook := newWebhook(t, repeatReply(noContent, len(tt.want))...)

			require.NoError(t, newService(t, testServiceURL, client).SendItemsContext(t.Context(), tt.items, tt.params))

			sent := hook.sent()
			require.Len(t, sent, len(tt.want))

			for i, want := range tt.want {
				payload := decodePayload(t, sent[i].body)
				assert.Empty(t, payload.Content, "request %d", i)
				assert.Equal(t, want, payload.Embeds, "request %d", i)
			}
		})
	}
}

// TestIntegrationSendRetries verifies how a send started with SendContext
// retries with the service's default sleeper. A rate limit waits for
// Retry-After first and the body's retry_after second. Without either it
// backs off exponentially, as a server error does. A failed dial is retried,
// and each retry resends the same payload. A transport timeout is not
// retried. The send fails when the retries run out, when a wait cannot fit the
// deadline, or when the context is canceled. The error names the last reply's
// status, with Discord's message when its body was read. The fake clock checks
// the total wait.
func TestIntegrationSendRetries(t *testing.T) {
	t.Parallel()

	rateLimited := reply{status: http.StatusTooManyRequests, body: `{"message": "You are being rate limited.", "retry_after": 2.5}`}
	rateLimitedNoHint := reply{status: http.StatusTooManyRequests, body: `{"message": "You are being rate limited."}`}
	serverError := reply{status: http.StatusInternalServerError, body: `{"message": "Server error"}`}
	refusedErr := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connect: connection refused")}
	refused := reply{err: refusedErr}

	// tests lists scripted replies and contexts with the number of requests,
	// the total wait, and the error to expect. An empty wantText leaves the
	// error's text unchecked.
	tests := []struct {
		name         string
		replies      []reply
		context      func(ctx context.Context) (context.Context, context.CancelFunc)
		wantErr      error
		wantText     string
		wantElapsed  time.Duration
		wantRequests int
	}{
		{
			name:         "Retry-After then success",
			replies:      []reply{{status: http.StatusTooManyRequests, header: http.Header{"Retry-After": {"2"}}}, noContent},
			wantElapsed:  2 * time.Second,
			wantRequests: 2,
		},
		{
			name:         "retry_after in the body then success",
			replies:      []reply{rateLimited, noContent},
			wantElapsed:  2500 * time.Millisecond,
			wantRequests: 2,
		},
		{
			name:         "rate limit without a wait backs off then succeeds",
			replies:      []reply{rateLimitedNoHint, noContent},
			wantElapsed:  time.Second,
			wantRequests: 2,
		},
		{
			name:         "server error then success",
			replies:      []reply{{status: http.StatusServiceUnavailable}, noContent},
			wantElapsed:  time.Second,
			wantRequests: 2,
		},
		{
			name:         "refused dial then success",
			replies:      []reply{refused, noContent},
			wantElapsed:  time.Second,
			wantRequests: 2,
		},
		{
			name:         "transport timeout not retried",
			replies:      []reply{{err: timeoutError{}}},
			wantErr:      timeoutError{},
			wantRequests: 1,
		},
		{
			name:         "zero Retry-After until retries run out",
			replies:      repeatReply(reply{status: http.StatusTooManyRequests, header: http.Header{"Retry-After": {"0"}}}, 6),
			wantErr:      discord.ErrMaxRetries,
			wantText:     "max retries exceeded: rate limited by Discord: 429 Too Many Requests",
			wantRequests: 6,
		},
		{
			name:         "rate limit backoff until retries run out",
			replies:      repeatReply(rateLimitedNoHint, 6),
			wantErr:      discord.ErrMaxRetries,
			wantText:     "max retries exceeded: rate limited by Discord: 429 Too Many Requests: You are being rate limited.",
			wantElapsed:  31 * time.Second,
			wantRequests: 6,
		},
		{
			name:         "server errors until retries run out",
			replies:      repeatReply(serverError, 6),
			wantErr:      discord.ErrMaxRetries,
			wantText:     "max retries exceeded: unexpected response status code: 500 Internal Server Error: Server error",
			wantElapsed:  31 * time.Second,
			wantRequests: 6,
		},
		{
			name:         "last of several statuses is named",
			replies:      append(repeatReply(serverError, 5), reply{status: http.StatusBadGateway, body: "<html>Bad gateway</html>"}),
			wantErr:      discord.ErrMaxRetries,
			wantText:     "max retries exceeded: unexpected response status code: 502 Bad Gateway",
			wantElapsed:  31 * time.Second,
			wantRequests: 6,
		},
		{
			name:         "refused dials until retries run out",
			replies:      repeatReply(refused, 4),
			wantErr:      refusedErr,
			wantElapsed:  7 * time.Second,
			wantRequests: 4,
		},
		{
			name:         "other transport errors are not retried",
			replies:      []reply{{err: errNetwork}},
			wantErr:      errNetwork,
			wantRequests: 1,
		},
		{
			name:    "Retry-After beyond the send deadline",
			replies: []reply{{status: http.StatusTooManyRequests, header: http.Header{"Retry-After": {"10"}}}},
			context: func(ctx context.Context) (context.Context, context.CancelFunc) {
				return context.WithTimeout(ctx, 5*time.Second)
			},
			wantErr:      discord.ErrRateLimited,
			wantText:     "wait time 10s would exceed the send deadline: rate limited by Discord: 429 Too Many Requests",
			wantRequests: 1,
		},
		{
			name:    "server error backoff beyond the send deadline",
			replies: repeatReply(serverError, 2),
			context: func(ctx context.Context) (context.Context, context.CancelFunc) {
				return context.WithTimeout(ctx, 2*time.Second)
			},
			wantErr:      discord.ErrUnexpectedStatus,
			wantText:     "wait time 2s would exceed the send deadline: unexpected response status code: 500 Internal Server Error: Server error",
			wantElapsed:  time.Second,
			wantRequests: 2,
		},
		{
			name:    "cancel during the backoff",
			replies: []reply{serverError},
			context: func(ctx context.Context) (context.Context, context.CancelFunc) {
				ctx, cancel := context.WithCancel(ctx)
				time.AfterFunc(500*time.Millisecond, cancel)

				return ctx, cancel
			},
			wantErr:      context.Canceled,
			wantText:     "context canceled: unexpected response status code: 500 Internal Server Error",
			wantElapsed:  500 * time.Millisecond,
			wantRequests: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				ctx := t.Context()

				if tt.context != nil {
					var cancel context.CancelFunc

					ctx, cancel = tt.context(ctx)
					defer cancel()
				}

				client, hook := newWebhook(t, tt.replies...)
				service := newService(t, testServiceURL, client)
				start := time.Now()

				err := service.SendContext(ctx, testMessage, nil)

				assert.Equal(t, tt.wantElapsed, time.Since(start))

				if tt.wantErr == nil {
					require.NoError(t, err)
				} else {
					require.ErrorIs(t, err, tt.wantErr)
					assert.Contains(t, err.Error(), "failed to send discord notification")
					assert.True(t, strings.HasSuffix(err.Error(), tt.wantText), "error %q does not end with %q", err, tt.wantText)
				}

				sent := hook.sent()
				require.Len(t, sent, tt.wantRequests)

				for _, req := range sent {
					assert.Equal(t, testPostURL, req.url)
					assert.Equal(t, "application/json", req.header.Get("Content-Type"))
					assert.NotEmpty(t, req.header.Get("User-Agent"))
					assert.JSONEq(t, `{"content":"Test message","allowed_mentions":{"parse":[]}}`, string(req.body))
				}
			})
		})
	}
}

// TestIntegrationSendWithoutInitializeWaitsForRateLimit verifies that a
// service built with only a config and no sleeper waits out a rate limit and
// sends again. An initialized service does the same.
func TestIntegrationSendWithoutInitializeWaitsForRateLimit(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		client, hook := newWebhook(t,
			reply{status: http.StatusTooManyRequests, header: http.Header{"Retry-After": {"2"}}},
			noContent,
		)
		service := &discord.Service{Config: newService(t, testServiceURL, nil).Config}
		service.SetHTTPClient(client)

		start := time.Now()

		require.NoError(t, service.SendContext(t.Context(), testMessage, nil))

		assert.Equal(t, 2*time.Second, time.Since(start))
		assert.Len(t, hook.sent(), 2)
	})
}

// TestIntegrationSendRetriesFiles verifies that every attempt of a multipart
// send carries the whole request. The send fails once on a refused dial and
// once on a rate limit, and each of its three requests holds the payload_json
// part and the file.
func TestIntegrationSendRetriesFiles(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		client, hook := newWebhook(t,
			reply{err: &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connect: connection refused")}},
			reply{status: http.StatusTooManyRequests, header: http.Header{"Retry-After": {"0"}}},
			noContent,
		)
		service := newService(t, testServiceURL, client)
		items := []types.MessageItem{{Text: "With file", File: &types.File{Name: "report.txt", Data: []byte("report body")}}}

		require.NoError(t, service.SendItemsContext(t.Context(), items, nil))

		sent := hook.sent()
		require.Len(t, sent, 3)

		for _, req := range sent {
			assert.Equal(t, testPostURL, req.url)

			payloadJSON, files := readMultipart(t, req)
			assert.Contains(t, payloadJSON, "With file")
			assert.Equal(t, []sentFile{{field: "files[0]", name: "report.txt", data: []byte("report body")}}, files)
		}
	})
}

// TestIntegrationSendStatusErrors verifies that error statuses other than
// rate limits and server errors fail at once.
//
// The error wraps ErrUnexpectedStatus and names the status. When the body is
// Discord's JSON error, the message and code follow. The cases cover plain,
// JSON mode, and rich sends. Any 2xx status Discord uses counts as success,
// whatever the body.
func TestIntegrationSendStatusErrors(t *testing.T) {
	t.Parallel()

	fileItems := []types.MessageItem{{Text: "Test", File: &types.File{Name: "large.txt", Data: make([]byte, 1024)}}}

	// tests lists service URLs, sends, and statuses with the end of the error
	// text to expect, or none for success.
	tests := []struct {
		name     string
		rawURL   string
		send     func(t *testing.T, service *discord.Service) error
		body     string
		wantText string
		status   int
	}{
		{
			name:     "bad request",
			status:   http.StatusBadRequest,
			body:     `{"message": "Invalid webhook"}`,
			wantText: "failed to send discord notification: unexpected response status code: 400 Bad Request: Invalid webhook",
		},
		{name: "unauthorized", status: http.StatusUnauthorized, body: `{"message": "Invalid token"}`, wantText: "401 Unauthorized: Invalid token"},
		{name: "forbidden", status: http.StatusForbidden, body: `{"message": "Missing permissions"}`, wantText: "403 Forbidden: Missing permissions"},
		{
			name:     "unknown webhook",
			status:   http.StatusNotFound,
			body:     `{"message": "Unknown Webhook", "code": 10015}`,
			wantText: "404 Not Found: Unknown Webhook (code 10015)",
		},
		{
			name:     "invalid form body",
			status:   http.StatusBadRequest,
			body:     `{"code": 50035, "errors": {"embeds": {"0": {"description": {"_errors": [{"code": "BASE_TYPE_MAX_LENGTH", "message": "Must be 4096 or fewer in length."}]}}}}, "message": "Invalid Form Body"}`,
			wantText: "400 Bad Request: Invalid Form Body (code 50035): embeds.0.description: BASE_TYPE_MAX_LENGTH",
		},
		{
			name:     "message on several lines",
			status:   http.StatusForbidden,
			body:     `{"message": "Missing\nPermissions\t", "code": 50013}`,
			wantText: "403 Forbidden: Missing Permissions (code 50013)",
		},
		{
			name:     "message that is blank",
			status:   http.StatusBadRequest,
			body:     `{"message": " \n", "code": 50006}`,
			wantText: "unexpected response status code: 400 Bad Request",
		},
		{
			name:     "error body that is not JSON",
			status:   http.StatusMethodNotAllowed,
			body:     "<html>Method Not Allowed</html>",
			wantText: "unexpected response status code: 405 Method Not Allowed",
		},
		{
			name:     "JSON mode",
			rawURL:   testServiceURL + "?json=true",
			status:   http.StatusBadRequest,
			body:     `{"message": "Cannot send an empty message"}`,
			wantText: "sending JSON message: unexpected response status code: 400 Bad Request: Cannot send an empty message",
		},
		{
			name: "rich send with a file",
			send: func(t *testing.T, service *discord.Service) error {
				t.Helper()

				return service.SendItemsContext(t.Context(), fileItems, nil)
			},
			status:   http.StatusRequestEntityTooLarge,
			body:     `{"message": "Request entity too large"}`,
			wantText: "unexpected response status code: 413 Request Entity Too Large: Request entity too large",
		},
		{name: "OK with a body that is not JSON", status: http.StatusOK, body: "invalid json"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rawURL := tt.rawURL
			if rawURL == "" {
				rawURL = testServiceURL
			}

			client, hook := newWebhook(t, reply{status: tt.status, body: tt.body})
			service := newService(t, rawURL, client)

			var err error
			if tt.send != nil {
				err = tt.send(t, service)
			} else {
				err = service.Send(testMessage, nil)
			}

			assert.Len(t, hook.sent(), 1)

			if tt.wantText == "" {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, discord.ErrUnexpectedStatus)
			assert.True(t, strings.HasSuffix(err.Error(), tt.wantText), "error %q ends with %q", err, tt.wantText)
			assert.NotContains(t, err.Error(), tt.body, "the error never quotes the body")
		})
	}
}

// TestIntegrationRejectedBeforeSending verifies that plain and rich sends fail
// without a request when their input is invalid. An unknown param fails, and
// so does a thread ID param that is not a number. A rich send without items
// fails too. The mock client has no
// expectations, so a request fails the test.
func TestIntegrationRejectedBeforeSending(t *testing.T) {
	t.Parallel()

	// tests lists sends that must fail before any request, with the error text
	// and, when set, the error to expect.
	tests := []struct {
		name     string
		send     func(t *testing.T, service *discord.Service) error
		wantErr  error
		wantText string
	}{
		{
			name: "unknown param",
			send: func(_ *testing.T, service *discord.Service) error {
				return service.Send(testMessage, &types.Params{"invalid_key": "value"})
			},
			wantText: "updating config from params",
		},
		{
			name: "unknown param with more items than one message holds",
			send: func(t *testing.T, service *discord.Service) error {
				t.Helper()

				items := make([]types.MessageItem, discord.MaxEmbeds+1)
				for i := range items {
					items[i] = types.MessageItem{Text: "Item " + strconv.Itoa(i)}
				}

				return service.SendItemsContext(t.Context(), items, types.Params{"invalid_key": "value"})
			},
			wantText: "updating config from params",
		},
		{
			name: "thread ID param not a number",
			send: func(_ *testing.T, service *discord.Service) error {
				return service.Send(testMessage, &types.Params{"thread_id": "thread-1"})
			},
			wantErr:  discord.ErrInvalidThreadID,
			wantText: "invalid thread ID",
		},
		{
			name: "thread ID param not a number in a rich send",
			send: func(t *testing.T, service *discord.Service) error {
				t.Helper()

				return service.SendItemsContext(t.Context(), []types.MessageItem{{Text: "Item"}}, types.Params{"thread_id": "thread-1"})
			},
			wantErr:  discord.ErrInvalidThreadID,
			wantText: "invalid thread ID",
		},
		{
			name: "mention param that cannot be read",
			send: func(_ *testing.T, service *discord.Service) error {
				return service.Send(testMessage, &types.Params{"mentions": "role:admins"})
			},
			wantErr:  discord.ErrInvalidMention,
			wantText: "invalid mention",
		},
		{
			name: "thread name param with a thread ID param",
			send: func(_ *testing.T, service *discord.Service) error {
				return service.Send(testMessage, &types.Params{"thread_id": "123", "thread_name": "Deploy"})
			},
			wantErr:  discord.ErrThreadIDAndName,
			wantText: "thread ID and thread name both set",
		},
		{
			name: "thread name param over 100 characters",
			send: func(_ *testing.T, service *discord.Service) error {
				return service.Send(testMessage, &types.Params{"thread_name": strings.Repeat("n", 101)})
			},
			wantErr:  discord.ErrInvalidThreadName,
			wantText: "invalid thread name",
		},
		{
			name: "single item without text",
			send: func(t *testing.T, service *discord.Service) error {
				t.Helper()

				return service.SendItemsContext(t.Context(), []types.MessageItem{{Text: ""}}, nil)
			},
			wantErr:  discord.ErrEmptyMessage,
			wantText: "creating payload",
		},
		{
			name: "nil items",
			send: func(t *testing.T, service *discord.Service) error {
				t.Helper()

				return service.SendItemsContext(t.Context(), nil, nil)
			},
			wantErr:  discord.ErrEmptyMessage,
			wantText: "creating payload",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.send(t, newService(t, testServiceURL, mocks.NewMockHTTPClient(t)))

			require.Error(t, err)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			}

			assert.Contains(t, err.Error(), tt.wantText)
		})
	}
}

// TestIntegrationInitializeRejectsPaths verifies that Initialize rejects
// service URLs with a path other than /raw, including URLs pasted from the
// webhook API and URLs without a scheme.
func TestIntegrationInitializeRejectsPaths(t *testing.T) {
	t.Parallel()

	// tests lists service URLs that Initialize must reject.
	tests := []struct {
		name   string
		rawURL string
	}{
		{name: "webhook API URL", rawURL: "http://discord.com/api/webhooks/test/test"},
		{name: "nested path", rawURL: "discord://token@123/invalid/path"},
		{name: "no scheme", rawURL: "token@webhook"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			serviceURL, err := url.Parse(tt.rawURL)
			require.NoError(t, err)

			err = (&discord.Service{}).Initialize(serviceURL, log.New(t.Output(), "", 0))

			require.ErrorIs(t, err, discord.ErrIllegalURLArgument)
			assert.Contains(t, err.Error(), "setting config URL")
		})
	}
}

// TestIntegrationSetHTTPClient verifies that a client injected with
// SetHTTPClient carries the send, as when the router injects one.
//
// A nil client restores the default client in place of the deprecated client
// field.
func TestIntegrationSetHTTPClient(t *testing.T) {
	t.Parallel()

	t.Run("injected http.Client", func(t *testing.T) {
		t.Parallel()

		requests := make(chan *http.Request, 1)
		transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
			requests <- req

			return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody, Request: req}, nil
		})

		service := newService(t, testServiceURL, nil)
		service.SetHTTPClient(&http.Client{Transport: transport})

		require.NoError(t, service.Send(testMessage, nil))

		req := <-requests
		assert.Equal(t, testPostURL, req.URL.String())
		assert.Equal(t, meta.UserAgent(), req.Header.Get("User-Agent"))
	})

	// nilClients lists the nil clients that restore the default client.
	nilClients := []struct {
		name   string
		client types.HTTPClient
	}{
		{name: "nil interface", client: nil},
		{name: "nil http.Client", client: (*http.Client)(nil)},
	}

	for _, tt := range nilClients {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newService(t, testServiceURL, mocks.NewMockHTTPClient(t))
			service.SetHTTPClient(tt.client)

			// The context ends before the send, so the default client returns
			// before it dials. The mock fails the test if it is called.
			ctx, cancel := context.WithCancel(t.Context())
			cancel()

			err := service.SendContext(ctx, testMessage, nil)

			require.ErrorIs(t, err, context.Canceled)
			assert.Nil(t, service.HTTPClient, "SetHTTPClient clears the deprecated client field")
		})
	}
}

// TestIntegrationConcurrentSends verifies that concurrent sends on one service
// each use their own params, so a username never reaches another send's
// request. Run with -race, it also checks the sends share no unsynchronized
// state.
func TestIntegrationConcurrentSends(t *testing.T) {
	t.Parallel()

	const sends = 10

	client, hook := newWebhook(t, repeatReply(noContent, sends)...)
	service := newService(t, testServiceURL, client)

	errs := make([]error, sends)

	var wg sync.WaitGroup

	for i := range sends {
		wg.Go(func() {
			suffix := strconv.Itoa(i)
			errs[i] = service.Send("message "+suffix, &types.Params{"username": "bot " + suffix})
		})
	}

	wg.Wait()

	for _, err := range errs {
		require.NoError(t, err)
	}

	sent := hook.sent()
	require.Len(t, sent, sends)

	for _, req := range sent {
		payload := decodePayload(t, req.body)
		assert.Equal(t, "bot "+strings.TrimPrefix(payload.Content, "message "), payload.Username)
	}
}

// newWebhook returns a mock HTTP client that expects exactly one request per
// reply and answers them in order through a fake webhook that records them.
// A test that expects no request uses [mocks.NewMockHTTPClient] directly.
//
// Parameters:
//   - t: the test that owns the mock.
//   - replies: the replies, at least one.
//
// Returns:
//   - *mocks.MockHTTPClient: the client.
//   - *webhook: the fake webhook with the recorded requests.
func newWebhook(t *testing.T, replies ...reply) (*mocks.MockHTTPClient, *webhook) {
	t.Helper()
	require.NotEmpty(t, replies, "a mock with no expected calls accepts any number of calls")

	hook := &webhook{replies: replies}
	client := mocks.NewMockHTTPClient(t)
	client.EXPECT().Do(mock.Anything).RunAndReturn(hook.Do).Times(len(replies))

	return client, hook
}

// newService returns a service initialized from rawURL that sends through
// client and logs to the test output. The client is set before Initialize,
// which keeps it.
//
// Parameters:
//   - t: the test.
//   - rawURL: the service URL.
//   - client: the HTTP client, or nil for the default client.
//
// Returns:
//   - *discord.Service: the service.
func newService(t *testing.T, rawURL string, client types.HTTPClient) *discord.Service {
	t.Helper()

	serviceURL, err := url.Parse(rawURL)
	require.NoError(t, err)

	service := &discord.Service{HTTPClient: client}
	require.NoError(t, service.Initialize(serviceURL, log.New(t.Output(), "", 0)))

	return service
}

// textsOf returns the text of each item.
//
// Parameters:
//   - items: the message items.
//
// Returns:
//   - []string: the texts, in order.
func textsOf(items []types.MessageItem) []string {
	texts := make([]string, 0, len(items))
	for _, item := range items {
		texts = append(texts, item.Text)
	}

	return texts
}

// repeatReply returns count copies of r.
//
// Parameters:
//   - r: the reply to repeat.
//   - count: the number of copies.
//
// Returns:
//   - []reply: the replies.
func repeatReply(r reply, count int) []reply {
	replies := make([]reply, count)
	for i := range replies {
		replies[i] = r
	}

	return replies
}

// decodePayload decodes a webhook JSON payload.
//
// Parameters:
//   - t: the test.
//   - body: the JSON payload.
//
// Returns:
//   - wirePayload: the decoded payload.
func decodePayload(t *testing.T, body []byte) wirePayload {
	t.Helper()

	var payload wirePayload
	require.NoError(t, json.Unmarshal(body, &payload))

	return payload
}

// readMultipart parses a multipart request into its payload_json part and its
// file parts. File names come from the raw Content-Disposition header, since
// [multipart.Part.FileName] drops everything up to the last slash.
//
// Parameters:
//   - t: the test.
//   - req: the recorded request.
//
// Returns:
//   - string: the payload_json part.
//   - []sentFile: the file parts, in order.
func readMultipart(t *testing.T, req recordedRequest) (string, []sentFile) {
	t.Helper()

	mediaType, params, err := mime.ParseMediaType(req.header.Get("Content-Type"))
	require.NoError(t, err)
	require.Equal(t, "multipart/form-data", mediaType)

	reader := multipart.NewReader(bytes.NewReader(req.body), params["boundary"])

	var (
		payloadJSON string
		files       []sentFile
	)

	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}

		require.NoError(t, err)

		data, err := io.ReadAll(part)
		require.NoError(t, err)

		_, disposition, err := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
		require.NoError(t, err)

		if disposition["name"] == "payload_json" {
			payloadJSON = string(data)

			continue
		}

		files = append(files, sentFile{field: disposition["name"], name: disposition["filename"], data: data})
	}

	return payloadJSON, files
}

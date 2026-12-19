package fluxer_test

import (
	"encoding/json/v2"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"unicode/utf16"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/services/chat/fluxer"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// message is one message the fake Fluxer created.
type message struct {
	// thread is the ID of the thread the message was posted in, or empty for
	// the webhook's channel.
	thread string
	// content is the message's text.
	content string
	// username is the name the message asked for, or empty for the webhook's.
	username string
	// avatar is the avatar the message asked for, or empty for the webhook's.
	avatar string
}

// fakeFluxer is an in-process Fluxer API that executes one webhook as the
// HTTP API documents and as a self-hosted instance answered.
type fakeFluxer struct {
	// messages holds the messages the webhook created, in order.
	messages []message
	// connections counts the connections clients opened.
	connections int
	// mu guards the fields above, which the server's goroutines write.
	mu sync.Mutex
}

// Values shared by the integration tests.
const (
	// webhookID is the ID of the fake's webhook.
	webhookID = "1447000000000000001"
	// webhookToken is the token of the fake's webhook.
	webhookToken = "gbvR4Wq7mXt0aZk2"
	// threadID is the ID of the one thread in the webhook's channel.
	threadID = "1447000000000000002"
	// webhookPath ends the webhook's URL after the base path.
	webhookPath = "/webhooks/" + webhookID + "/" + webhookToken
	// maxContentUnits is the most UTF-16 code units of content Fluxer takes.
	maxContentUnits = 4000
	// maxNameUnits is the most UTF-16 code units of a name Fluxer takes.
	maxNameUnits = 80
)

// executePath matches the path of a webhook execution. Fluxer serves every
// route with and without the API version.
var executePath = regexp.MustCompile(`^/api(?:/v1)?/webhooks/([^/]+)/([^/]+)$`)

// ServeHTTP answers one request as Fluxer does.
//
// Parameters:
//   - w: the writer for the reply.
//   - r: the request.
func (f *fakeFluxer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	match := executePath.FindStringSubmatch(r.URL.EscapedPath())
	if match == nil || r.Method != http.MethodPost {
		replyError(w, http.StatusNotFound, `{"code":"NOT_FOUND","message":"Not found."}`)

		return
	}

	// A webhook is executed with its token in the path and no credential.
	if r.Header.Get("Authorization") != "" || r.Header.Get("Content-Type") != "application/json" {
		replyError(w, http.StatusBadRequest, `{"code":"INVALID_REQUEST","message":"Unexpected headers."}`)

		return
	}

	if match[1] != webhookID || match[2] != webhookToken {
		replyError(w, http.StatusNotFound, `{"code":"UNKNOWN_WEBHOOK","message":"Unknown webhook."}`)

		return
	}

	thread := r.URL.Query().Get("thread_id")
	if thread != "" && thread != threadID {
		replyError(w, http.StatusNotFound, `{"code":"UNKNOWN_CHANNEL","message":"Unknown channel."}`)

		return
	}

	var body struct {
		// Content is the message's text.
		Content string `json:"content"`
		// Username is the name the message asks for.
		Username string `json:"username"`
		// AvatarURL is the avatar the message asks for.
		AvatarURL string `json:"avatar_url"` //nolint:tagliatelle // Fluxer names the field.
	}

	raw, err := io.ReadAll(r.Body)
	if err != nil || json.Unmarshal(raw, &body) != nil {
		replyError(w, http.StatusBadRequest,
			`{"code":"INVALID_FORM_BODY","message":"Invalid form body.","errors":[{"path":"body","code":"INVALID_FORMAT"}]}`)

		return
	}

	switch {
	case strings.TrimSpace(body.Content) == "":
		replyError(w, http.StatusBadRequest,
			`{"code":"CANNOT_SEND_EMPTY_MESSAGE","message":"You can't send an empty message."}`)
	case units(body.Content) > maxContentUnits:
		replyError(w, http.StatusBadRequest, `{"code":"INVALID_FORM_BODY","message":"Invalid form body.","errors":[`+
			`{"path":"content","message":"Text must not exceed 4,000 characters.","code":"CONTENT_EXCEEDS_MAX_LENGTH"}]}`)
	case units(body.Username) > maxNameUnits:
		replyError(w, http.StatusBadRequest, `{"code":"INVALID_FORM_BODY","message":"Invalid form body.","errors":[`+
			`{"path":"username","message":"Invalid length.","code":"WEBHOOK_NAME_LENGTH_INVALID"}]}`)
	default:
		f.mu.Lock()
		f.messages = append(f.messages, message{
			thread: thread, content: body.Content, username: body.Username, avatar: body.AvatarURL,
		})
		f.mu.Unlock()

		w.WriteHeader(http.StatusNoContent)
	}
}

// created returns the messages the fake created so far.
//
// Returns:
//   - []message: a copy of the messages, in order.
func (f *fakeFluxer) created() []message {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]message(nil), f.messages...)
}

// replyError writes an error status with a JSON body.
//
// Parameters:
//   - w: the writer for the reply.
//   - status: the status code.
//   - body: the JSON body.
func replyError(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

// units returns the length of text in UTF-16 code units, as Fluxer counts it.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - int: the number of UTF-16 code units.
func units(text string) int {
	return len(utf16.Encode([]rune(text)))
}

// newTestService starts a fake Fluxer and returns a service that posts to it.
// The service URL is the fake's address followed by path and query, as a
// webhook URL with the service's scheme would be.
//
// Parameters:
//   - t: the test.
//   - fake: the fake Fluxer.
//   - pathAndQuery: the path of the webhook URL, with any query.
//
// Returns:
//   - *fluxer.Service: the service.
func newTestService(t *testing.T, fake *fakeFluxer, pathAndQuery string) *fluxer.Service {
	t.Helper()

	server := httptest.NewUnstartedServer(fake)
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			fake.mu.Lock()
			defer fake.mu.Unlock()

			fake.connections++
		}
	}
	server.StartTLS()
	t.Cleanup(server.Close)

	serviceURL, err := url.Parse("fluxer://" + server.Listener.Addr().String() + pathAndQuery)
	require.NoError(t, err)

	service := &fluxer.Service{}
	require.NoError(t, service.Initialize(serviceURL, log.New(t.Output(), "", 0)))
	service.SetHTTPClient(server.Client())

	return service
}

// TestIntegrationSend verifies that messages reach the webhook's channel with
// the title, the name, and the avatar a send asks for. Every message travels
// on one connection, since each reply is read to its end.
func TestIntegrationSend(t *testing.T) {
	t.Parallel()

	fake := &fakeFluxer{}
	service := newTestService(t, fake, "/api"+webhookPath+"?username=Backup+Bot")

	require.NoError(t, service.Send("backup started", nil))
	require.NoError(t, service.Send("12 GB copied", &types.Params{"title": "Nightly backup"}))
	require.NoError(t, service.Send("backup failed", &types.Params{
		"username": "Alert Bot", "avatar": "https://img.example.com/alert.png", "level": "error",
	}))

	assert.Equal(t, []message{
		{content: "backup started", username: "Backup Bot"},
		{content: "Nightly backup\n12 GB copied", username: "Backup Bot"},
		{content: "backup failed", username: "Alert Bot", avatar: "https://img.example.com/alert.png"},
	}, fake.created())
	assert.Equal(t, 1, fake.connections)
}

// TestIntegrationWebhookURLs verifies the forms of a webhook URL that reach
// the webhook: the one the Fluxer app shows, the one with the API version, and
// one that names a thread.
func TestIntegrationWebhookURLs(t *testing.T) {
	t.Parallel()

	// tests lists webhook URL paths with the thread each one posts in.
	tests := []struct {
		name       string
		path       string
		wantThread string
	}{
		{name: "as the app shows it", path: "/api" + webhookPath},
		{name: "with the API version", path: "/api/v1" + webhookPath},
		{name: "thread", path: "/api" + webhookPath + "?thread_id=" + threadID, wantThread: threadID},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fake := &fakeFluxer{}

			require.NoError(t, newTestService(t, fake, tt.path).Send("Message", nil))

			assert.Equal(t, []message{{thread: tt.wantThread, content: "Message"}}, fake.created())
		})
	}
}

// TestIntegrationLongMessage verifies that a text over Fluxer's limit arrives
// as several messages that Fluxer accepts, with the whole text in order.
func TestIntegrationLongMessage(t *testing.T) {
	t.Parallel()

	// tests lists long texts with the number of messages each one becomes.
	tests := []struct {
		name string
		text string
		want int
	}{
		{name: "words", text: strings.TrimSpace(strings.Repeat("word ", 2000)), want: 3},
		{name: "characters of two units", text: strings.Repeat("😀", maxContentUnits), want: 2},
		{name: "long text with two characters of two units", text: strings.Repeat("a", maxContentUnits) + "😀😀", want: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fake := &fakeFluxer{}

			require.NoError(t, newTestService(t, fake, "/api"+webhookPath).Send(tt.text, nil))

			created := fake.created()
			require.Len(t, created, tt.want)

			var joined strings.Builder
			for _, part := range created {
				joined.WriteString(part.content)
			}

			// A split at a space or a line break leaves that character out.
			strip := strings.NewReplacer(" ", "", "\n", "")
			assert.Equal(t, strip.Replace(tt.text), strip.Replace(joined.String()))
		})
	}
}

// TestIntegrationRefused verifies that a message Fluxer refuses fails the send
// with the status and Fluxer's error code.
func TestIntegrationRefused(t *testing.T) {
	t.Parallel()

	// tests lists refused sends with the error each one returns.
	tests := []struct {
		params  *types.Params
		name    string
		path    string
		wantErr string
	}{
		{
			name:    "wrong token",
			path:    "/api/webhooks/" + webhookID + "/wrong",
			wantErr: "server returned unexpected status: 404 Not Found: UNKNOWN_WEBHOOK",
		},
		{
			name:    "unknown thread",
			path:    "/api" + webhookPath + "?thread_id=1447000000000000009",
			wantErr: "server returned unexpected status: 404 Not Found: UNKNOWN_CHANNEL",
		},
		{
			name:    "base path the instance does not serve",
			path:    "/fluxer" + webhookPath,
			wantErr: "server returned unexpected status: 404 Not Found: NOT_FOUND",
		},
		{
			name:    "name longer than Fluxer takes",
			path:    "/api" + webhookPath,
			params:  &types.Params{"username": strings.Repeat("n", maxNameUnits+1)},
			wantErr: "server returned unexpected status: 400 Bad Request: INVALID_FORM_BODY (username: WEBHOOK_NAME_LENGTH_INVALID)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fake := &fakeFluxer{}

			err := newTestService(t, fake, tt.path).Send("Message", tt.params)

			require.ErrorIs(t, err, fluxer.ErrUnexpectedStatus)
			require.EqualError(t, err, tt.wantErr)
			assert.Empty(t, fake.created())
		})
	}
}

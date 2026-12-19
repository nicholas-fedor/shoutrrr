package e2e_test

import (
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/services/chat/fluxer"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// maxContentUnits is the most UTF-16 code units of content Fluxer takes from
// a webhook.
const maxContentUnits = 4000

// newMarker returns text that only one run of a test puts in its messages. The
// test finds its messages by it among the channel's other messages, which
// include those of earlier runs of the same test.
//
// Each call returns another marker. A test takes one and uses it for the send
// and for reading the messages back.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - string: the marker, which names the test and the time of the call.
func newMarker(t *testing.T) string {
	t.Helper()

	return "[" + strings.ReplaceAll(t.Name(), "/", " ") + " " + strconv.FormatInt(time.Now().UnixNano(), 36) + "]"
}

// TestSend verifies that a message reaches the webhook's channel with the
// title, the name, and the content a send asks for.
func TestSend(t *testing.T) {
	t.Parallel()
	requireFluxer(t)

	// tests lists sends with the name of the message each one posts and the
	// text that comes before its message. The webhook's own name is Shoutrrr.
	tests := []struct {
		params     *types.Params
		name       string
		query      string
		wantPrefix string
		wantName   string
	}{
		{name: "message alone", wantName: "Shoutrrr"},
		{name: "title from the URL", query: "title=Nightly+backup", wantPrefix: "Nightly backup\n", wantName: "Shoutrrr"},
		{name: "name from the URL", query: "username=Backup+Bot", wantName: "Backup Bot"},
		{
			name:     "name from params at the Error level",
			params:   &types.Params{"username": "Alert Bot", "level": "error"},
			wantName: "Alert Bot",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := initializeService(t, serviceURL(t, tt.query))
			marker := newMarker(t)
			message := "backup ok " + marker

			require.NoError(t, service.Send(message, tt.params))

			posted := messagesWith(t, os.Getenv("SHOUTRRR_FLUXER_CHANNEL_ID"), marker)
			require.Len(t, posted, 1)

			assert.Equal(t, tt.wantPrefix+message, posted[0].Content)
			assert.Equal(t, tt.wantName, posted[0].Author.Username)
			assert.NotEmpty(t, posted[0].WebhookID)
		})
	}
}

// TestSendWebhookURLWithVersion verifies that a webhook URL that names the
// API version reaches the same webhook.
func TestSendWebhookURLWithVersion(t *testing.T) {
	t.Parallel()
	requireFluxer(t)

	versioned := strings.Replace(serviceURL(t, ""), "/api/webhooks/", "/api/v1/webhooks/", 1)
	require.Contains(t, versioned, "/api/v1/webhooks/")

	marker := newMarker(t)

	require.NoError(t, initializeService(t, versioned).Send("versioned "+marker, nil))

	assert.Len(t, messagesWith(t, os.Getenv("SHOUTRRR_FLUXER_CHANNEL_ID"), marker), 1)
}

// TestSendLongMessage verifies that a text over Fluxer's limit arrives as
// several messages, each within the limit, with the whole text in order.
func TestSendLongMessage(t *testing.T) {
	t.Parallel()
	requireFluxer(t)

	// tests lists long texts with the number of messages each one becomes.
	// Every line of a text holds the test's marker.
	tests := []struct {
		name string
		line string
		want int
	}{
		{name: "words", line: strings.Repeat("word ", 40), want: 3},
		{name: "words with characters of two units", line: strings.Repeat("word ", 39) + "😀😀", want: 3},
		{name: "characters of two units", line: strings.Repeat("😀", 60), want: 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			marker := newMarker(t)
			line := marker + " " + strings.TrimSpace(tt.line)
			message := strings.TrimSpace(strings.Repeat(line+"\n", 9000/len([]rune(line))))

			require.NoError(t, initializeService(t, serviceURL(t, "")).Send(message, nil))

			posted := messagesWith(t, os.Getenv("SHOUTRRR_FLUXER_CHANNEL_ID"), marker)
			require.Len(t, posted, tt.want)

			var joined strings.Builder

			for _, part := range posted {
				assert.LessOrEqual(t, len(utf16.Encode([]rune(part.Content))), maxContentUnits)
				joined.WriteString(part.Content)
			}

			// A split at a space or a line break leaves that character out.
			strip := strings.NewReplacer(" ", "", "\n", "")
			assert.Equal(t, strip.Replace(message), strip.Replace(joined.String()))
		})
	}
}

// TestSendMentionNotifiesNoOne verifies that a mention in the text notifies no
// one, since the service allows no mentions.
func TestSendMentionNotifiesNoOne(t *testing.T) {
	t.Parallel()
	requireFluxer(t)

	marker := newMarker(t)

	require.NoError(t, initializeService(t, serviceURL(t, "")).Send("@everyone @here "+marker, nil))

	posted := messagesWith(t, os.Getenv("SHOUTRRR_FLUXER_CHANNEL_ID"), marker)
	require.Len(t, posted, 1)

	assert.False(t, posted[0].MentionEveryone)
	assert.Empty(t, posted[0].Mentions)
}

// TestSendToThread verifies that a send with a thread ID posts in that thread
// and not in the webhook's channel.
func TestSendToThread(t *testing.T) {
	t.Parallel()
	requireFluxer(t)

	thread := startThread(t)
	marker := newMarker(t)

	require.NoError(t, initializeService(t, serviceURL(t, "thread_id="+thread)).Send("in the thread "+marker, nil))

	assert.Len(t, messagesWith(t, thread, marker), 1)
	assert.Empty(t, messagesWith(t, os.Getenv("SHOUTRRR_FLUXER_CHANNEL_ID"), marker))
}

// TestSendRefused verifies that a message Fluxer refuses fails the send with
// the status and Fluxer's error code.
func TestSendRefused(t *testing.T) {
	t.Parallel()
	requireFluxer(t)

	// tests lists refused sends with the error each one returns. A send adds
	// its query to the webhook's service URL, or changes that URL's path.
	tests := []struct {
		newPath func(webhookPath string) string
		name    string
		query   string
		wantErr string
	}{
		{
			name:    "wrong token",
			newPath: func(webhookPath string) string { return path.Dir(webhookPath) + "/wrong" },
			wantErr: "server returned unexpected status: 404 Not Found: UNKNOWN_WEBHOOK",
		},
		{
			name:    "thread that does not exist",
			query:   "thread_id=1",
			wantErr: "server returned unexpected status: 404 Not Found: UNKNOWN_CHANNEL",
		},
		{
			name:    "name longer than Fluxer takes",
			query:   "username=" + strings.Repeat("n", 81),
			wantErr: "server returned unexpected status: 400 Bad Request: INVALID_FORM_BODY (username: WEBHOOK_NAME_LENGTH_INVALID)",
		},
		{
			name: "base path the instance does not serve",
			newPath: func(webhookPath string) string {
				return strings.Replace(webhookPath, "/webhooks/", "/hooks/webhooks/", 1)
			},
			wantErr: "server returned unexpected status: 404 Not Found: NOT_FOUND",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			target, err := url.Parse(serviceURL(t, tt.query))
			require.NoError(t, err)

			if tt.newPath != nil {
				target.Path, target.RawPath = tt.newPath(target.Path), ""
			}

			marker := newMarker(t)

			err = initializeService(t, target.String()).Send("refused "+marker, nil)

			require.ErrorIs(t, err, fluxer.ErrUnexpectedStatus)
			require.EqualError(t, err, tt.wantErr)
			assert.Empty(t, messagesWith(t, os.Getenv("SHOUTRRR_FLUXER_CHANNEL_ID"), marker))
		})
	}
}

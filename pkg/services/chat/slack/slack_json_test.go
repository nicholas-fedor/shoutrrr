package slack

import (
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// attachmentTexts returns the text of each attachment, in order.
//
// Parameters:
//   - atts: the attachments.
//
// Returns:
//   - []string: the attachment texts, empty but not nil when there are none.
func attachmentTexts(atts []attachment) []string {
	texts := make([]string, 0, len(atts))
	for _, att := range atts {
		texts = append(texts, att.Text)
	}

	return texts
}

// TestCreateJSONPayload verifies that each message line becomes an attachment
// with the configured color, that the title, bot name, thread, and icon are
// set on the payload, and that the channel is set except for a webhook.
func TestCreateJSONPayload(t *testing.T) {
	t.Parallel()

	config := &Config{
		Title: "Alert", BotName: "testbot", Color: "good", ThreadTS: "1503435956.000247",
		Icon: "ghost", Channel: "C0123456789",
	}

	payload := CreateJSONPayload(config, "One\nTwo")

	assert.Equal(t, MessagePayload{
		Text: "Alert", BotName: "testbot", ThreadTS: "1503435956.000247", Channel: "C0123456789", IconEmoji: "ghost",
		Attachments: []attachment{{Text: "One", Color: "good"}, {Text: "Two", Color: "good"}},
	}, payload)

	config.Channel = "webhook"

	payload = CreateJSONPayload(config, "One")
	assert.Empty(t, payload.Channel)
}

// TestCreateJSONPayloadLines verifies the attachments that CreateJSONPayload
// makes from the lines of a message, with CRLF line breaks and blank lines
// before, at, and past the attachment limit.
func TestCreateJSONPayloadLines(t *testing.T) {
	t.Parallel()

	lines := make([]string, 0, 110)
	for i := 1; i <= 110; i++ {
		lines = append(lines, fmt.Sprintf("Line %d", i))
	}

	first99 := slices.Clip(lines[:MaxAttachments-1])
	numbered := func(count int, lineBreak string) string {
		return strings.Join(lines[:count], lineBreak)
	}

	// tests lists messages with the text of each attachment they give.
	tests := []struct {
		name    string
		message string
		want    []string
	}{
		{name: "CRLF line breaks", message: "One\r\nTwo\r\n", want: []string{"One", "Two"}},
		{
			name:    "lines past the limit",
			message: numbered(110, "\n"),
			want:    append(first99, strings.Join(lines[MaxAttachments-1:], "\n")),
		},
		{
			name:    "CRLF and blank lines past the limit",
			message: numbered(110, "\r\n\r\n") + "\r\n",
			want:    append(first99, strings.Join(lines[MaxAttachments-1:], "\r\n\r\n")),
		},
		{
			name:    "blank lines before the tail",
			message: numbered(MaxAttachments-1, "\n") + "\n \r\n\n  Line 100\nLine 101\n",
			want:    append(first99, "  Line 100\nLine 101"),
		},
		{
			name:    "trailing whitespace on the 100th and last line",
			message: numbered(MaxAttachments-1, "\n") + "\nLine 100 \t\n\n",
			want:    append(first99, "Line 100 \t"),
		},
		{
			name:    "blank lines after the 99th line",
			message: numbered(MaxAttachments-1, "\n") + "\n\n \r\n",
			want:    first99,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, attachmentTexts(CreateJSONPayload(&Config{}, tt.message).Attachments))
		})
	}
}

// TestSetIcon verifies that a URL icon sets the icon URL and any other icon
// sets the emoji. An empty icon clears both.
func TestSetIcon(t *testing.T) {
	t.Parallel()

	// tests lists icons with the URL and emoji each should set.
	tests := []struct {
		icon      string
		wantURL   string
		wantEmoji string
	}{
		{icon: "https://example.com/logo.png", wantURL: "https://example.com/logo.png"},
		{icon: ":tanabata_tree:", wantEmoji: ":tanabata_tree:"},
		{icon: ""},
	}

	for _, tt := range tests {
		t.Run(tt.icon, func(t *testing.T) {
			t.Parallel()

			payload := MessagePayload{IconURL: "stale", IconEmoji: "stale"}
			payload.SetIcon(tt.icon)

			assert.Equal(t, tt.wantURL, payload.IconURL)
			assert.Equal(t, tt.wantEmoji, payload.IconEmoji)
		})
	}
}

// TestAPIResponse verifies that an API response decodes its status, error,
// warning, and metadata warnings.
func TestAPIResponse(t *testing.T) {
	t.Parallel()

	var response APIResponse

	body := `{"ok":false,"error":"invalid_auth","warning":"superfluous_charset","response_metadata":{"warnings":["superfluous_charset"]}}`
	require.NoError(t, json.Unmarshal([]byte(body), &response))

	assert.False(t, response.Ok)
	assert.Equal(t, "invalid_auth", response.Error)
	assert.Equal(t, "superfluous_charset", response.Warning)
	assert.Equal(t, []string{"superfluous_charset"}, response.MetaData.Warnings)
}

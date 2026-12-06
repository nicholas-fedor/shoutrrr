package util

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// TestPartitionMessage verifies the chunks of empty, short, and long text,
// with and without whitespace to split at. A chunk size below 1 yields no
// chunks. A search distance longer than the chunk size searches only within
// the chunk. A split at the space right after a chunk ends the text when
// nothing follows the space. Chunks of only whitespace are left out, and so is
// the whole CRLF line break at a split.
func TestPartitionMessage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		input     string
		chunkSize int
		distance  int
		wantTexts []string
	}{
		{name: "empty string", input: "", chunkSize: 100, distance: 10, wantTexts: []string{}},
		{name: "short message", input: "Hello World", chunkSize: 100, distance: 10, wantTexts: []string{"Hello World"}},
		{
			name:      "split at whitespace",
			input:     "Hello World this is a test message",
			chunkSize: 15,
			distance:  5,
			wantTexts: []string{"Hello World", "this is a test", "message"},
		},
		{name: "no whitespace", input: "ABCDEFGHIJ", chunkSize: 5, distance: 3, wantTexts: []string{"ABCDE", "FGHIJ"}},
		{
			name:      "distance longer than the chunk size",
			input:     "abcdefgh ij",
			chunkSize: 3,
			distance:  10,
			wantTexts: []string{"abc", "def", "gh", "ij"},
		},
		{name: "zero chunk size", input: "abcdefgh ij", chunkSize: 0, distance: 0, wantTexts: []string{}},
		{name: "negative chunk size", input: "abcdefgh ij", chunkSize: -3, distance: 0, wantTexts: []string{}},
		{name: "split at the last space", input: "abc ", chunkSize: 3, distance: 2, wantTexts: []string{"abc"}},
		{name: "chunks of only whitespace", input: "abc      def", chunkSize: 3, distance: 0, wantTexts: []string{"abc", "def"}},
		{name: "only whitespace", input: " \n\t ", chunkSize: 2, distance: 0, wantTexts: []string{}},
		{name: "split at a CRLF line break", input: "abc\r\ndef", chunkSize: 5, distance: 3, wantTexts: []string{"abc", "def"}},
		{name: "CRLF line break right after a chunk", input: "abcd\r\nef", chunkSize: 5, distance: 3, wantTexts: []string{"abcd", "ef"}},
		{name: "CRLF line break at a chunk's start", input: "abc\r\ndefgh", chunkSize: 3, distance: 3, wantTexts: []string{"abc", "def", "gh"}},
		{name: "split at a line break alone", input: "abcd\nefg", chunkSize: 5, distance: 3, wantTexts: []string{"abcd", "efg"}},
		{name: "carriage return before a space", input: "abc\r def", chunkSize: 5, distance: 3, wantTexts: []string{"abc\r", "def"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.wantTexts, itemTexts(PartitionMessage(tt.input, tt.chunkSize, tt.distance)))
		})
	}
}

// TestTitledMessage verifies that the title goes on its own line before the
// message, and that either part alone is returned as is.
func TestTitledMessage(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "hello", TitledMessage("", "hello"))
	assert.Equal(t, "Alert\nhello", TitledMessage("Alert", "hello"))
	assert.Equal(t, "Alert", TitledMessage("Alert", ""))
	assert.Empty(t, TitledMessage("", ""))
}

func TestEllipsis(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		text      string
		maxLength int
		want      string
	}{
		{
			name:      "returns short text unchanged",
			text:      "Hello",
			maxLength: 10,
			want:      "Hello",
		},
		{
			name:      "truncates long text with ellipsis",
			text:      "Hello World",
			maxLength: 10,
			want:      "Hell [...]",
		},
		{
			name:      "handles exact length",
			text:      "HelloWorld",
			maxLength: 10,
			want:      "HelloWorld",
		},
		{
			name:      "handles empty string",
			text:      "",
			maxLength: 10,
			want:      "",
		},
		{
			name:      "counts runes, not bytes",
			text:      "Hello世界",
			maxLength: 8,
			want:      "Hello世界",
		},
		{
			name:      "truncates multi-byte text on rune boundaries",
			text:      "世界世界世界世界世界",
			maxLength: 8,
			want:      "世界 [...]",
		},
		{
			name:      "truncates without ellipsis when the limit is shorter than it",
			text:      "Hello World",
			maxLength: 3,
			want:      "Hel",
		},
		{
			name:      "returns empty text for a zero limit",
			text:      "Hello",
			maxLength: 0,
			want:      "",
		},
		{
			name:      "keeps invalid bytes in text that fits",
			text:      "a\xffb\xfe",
			maxLength: 4,
			want:      "a\xffb\xfe",
		},
		{
			name:      "keeps invalid bytes in text that fits only in runes",
			text:      "\xff世界",
			maxLength: 3,
			want:      "\xff世界",
		},
		{
			name:      "replaces invalid bytes in text it cuts",
			text:      "\xff\xfe\xfd\xfc",
			maxLength: 2,
			want:      "\ufffd\ufffd",
		},
		{
			name:      "returns text unchanged when len equals maxLength",
			text:      "Hello",
			maxLength: 5,
			want:      "Hello",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := Ellipsis(tt.text, tt.maxLength)
			assert.Equal(t, tt.want, got, "Ellipsis(%q, %d) result mismatch", tt.text, tt.maxLength)
		})
	}
}

// TestMessageItemsFromLines verifies the item text of each line with text,
// that long lines are truncated with the ellipsis, and that a line whose
// truncated text is blank makes no item.
func TestMessageItemsFromLines(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		plain     string
		maxLength int
		want      []string
	}{
		{name: "empty input", plain: "", maxLength: 100, want: []string{}},
		{name: "single line", plain: "Hello World", maxLength: 100, want: []string{"Hello World"}},
		{name: "several lines", plain: "a\nb\nc\nd", maxLength: 100, want: []string{"a", "b", "c", "d"}},
		{name: "long line truncated", plain: strings.Repeat("A", 50), maxLength: 20, want: []string{strings.Repeat("A", 14) + " [...]"}},
		{name: "empty lines skipped", plain: "a\n\n\nb\n\nc", maxLength: 100, want: []string{"a", "b", "c"}},
		{name: "lines of only whitespace skipped", plain: "a\r\n\r\n \t\nb", maxLength: 100, want: []string{"a", "b"}},
		{name: "zero limit", plain: "a\nb", maxLength: 0, want: []string{}},
		{name: "truncated text of only whitespace", plain: "   abc\nxyz", maxLength: 3, want: []string{"xyz"}},
		{name: "long line of only whitespace", plain: strings.Repeat(" ", 30) + "\na", maxLength: 20, want: []string{"a"}},
		{name: "multi-byte lines kept intact", plain: "世界\nこんにちは\n안녕", maxLength: 100, want: []string{"世界", "こんにちは", "안녕"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, itemTexts(MessageItemsFromLines(tt.plain, tt.maxLength)))
		})
	}
}

// TestIsBlank verifies that isBlank matches [strings.TrimSpace] for lines of
// only whitespace, ASCII or not, and for lines with other characters.
func TestIsBlank(t *testing.T) {
	t.Parallel()

	for _, line := range []string{"", " ", "\t\r\n\v\f", "\u00a0", " \u3000\u0085"} {
		assert.True(t, isBlank(line), "%q", line)
		assert.Empty(t, strings.TrimSpace(line), "%q", line)
	}

	for _, line := range []string{"a", "  a", "\u3000x", "\u4e16\u754c", " \xff"} {
		assert.False(t, isBlank(line), "%q", line)
		assert.NotEmpty(t, strings.TrimSpace(line), "%q", line)
	}
}

// itemTexts returns the text of each item.
//
// Parameters:
//   - items: the message items.
//
// Returns:
//   - []string: the item texts in order.
func itemTexts(items []types.MessageItem) []string {
	texts := make([]string, 0, len(items))
	for _, item := range items {
		texts = append(texts, item.Text)
	}

	return texts
}

package msgtext

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// TestLines verifies that each line with text is yielded in order without
// the carriage return of a CRLF line break. Lines of only whitespace are
// skipped, whether the whitespace is ASCII or not.
func TestLines(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		text string
		want []string
	}{
		{name: "empty text", text: "", want: nil},
		{name: "several lines", text: "a\nb\nc", want: []string{"a", "b", "c"}},
		{name: "empty lines skipped", text: "a\n\n\nb\n\nc\n", want: []string{"a", "b", "c"}},
		{name: "lines of only whitespace skipped", text: "a\n \t\n\u00a0\u3000\nb", want: []string{"a", "b"}},
		{name: "CRLF line breaks", text: "a\r\n\r\nb\r\n", want: []string{"a", "b"}},
		{name: "carriage return inside a line kept", text: "a\rb\n", want: []string{"a\rb"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, slices.Collect(Lines(tt.text)))
		})
	}
}

// TestLinesStops verifies that Lines stops yielding when the loop over it
// breaks.
func TestLinesStops(t *testing.T) {
	t.Parallel()

	var got []string

	for line := range Lines("a\nb\nc") {
		got = append(got, line)
		if line == "b" {
			break
		}
	}

	assert.Equal(t, []string{"a", "b"}, got)
}

// TestLinesN verifies that LinesN yields the lines Lines yields up to its
// limit. A text with more lines than the limit ends with the rest of the text
// as written, without trailing whitespace.
func TestLinesN(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		text  string
		limit int
		want  []string
	}{
		{name: "limit of 0", text: "a\nb", limit: 0, want: nil},
		{name: "fewer lines than the limit", text: "a\r\n\r\nb\r\n", limit: 3, want: []string{"a", "b"}},
		{name: "as many lines as the limit", text: "a\nb\nc \t\r\n\n", limit: 3, want: []string{"a", "b", "c \t"}},
		{
			name:  "rest as written",
			text:  "a\r\n \r\n  b\r\n\r\nc\r\n\n",
			limit: 2,
			want:  []string{"a", "  b\r\n\r\nc"},
		},
		{name: "limit of 1", text: "\n a\nb ", limit: 1, want: []string{" a\nb"}},
		{name: "only blank lines", text: "\n \r\n", limit: 2, want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, slices.Collect(LinesN(tt.text, tt.limit)))
		})
	}
}

// TestLinesNStops verifies that LinesN stops yielding when the loop over it
// breaks.
func TestLinesNStops(t *testing.T) {
	t.Parallel()

	var got []string

	for line := range LinesN("a\nb\nc", 3) {
		got = append(got, line)
		if line == "a" {
			break
		}
	}

	assert.Equal(t, []string{"a"}, got)
}

// TestNextLine verifies that nextLine finds the first line with text. It
// returns the text from that line on, the line without a trailing carriage
// return, and the text after its line break.
func TestNextLine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		text     string
		wantFrom string
		wantLine string
		wantRest string
		wantOK   bool
	}{
		{name: "empty text", text: ""},
		{name: "only blank lines", text: "\n \r\n\t"},
		{name: "one line", text: "a", wantFrom: "a", wantLine: "a", wantOK: true},
		{
			name:     "blank lines skipped",
			text:     "\r\n \na\r\n\r\nb",
			wantFrom: "a\r\n\r\nb",
			wantLine: "a",
			wantRest: "\r\nb",
			wantOK:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			from, line, rest, ok := nextLine(tt.text)

			assert.Equal(t, tt.wantFrom, from)
			assert.Equal(t, tt.wantLine, line)
			assert.Equal(t, tt.wantRest, rest)
			assert.Equal(t, tt.wantOK, ok)
		})
	}
}

// TestLineCapacity verifies that LineCapacity counts every line, blank ones included,
// up to 1024.
func TestLineCapacity(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		text string
		want int
	}{
		{name: "empty text", text: "", want: 1},
		{name: "one line", text: "a", want: 1},
		{name: "blank lines counted", text: "a\n\nb\n", want: 4},
		{name: "1023 line breaks", text: strings.Repeat("\n", 1023), want: 1024},
		{name: "past the cap", text: strings.Repeat("\n", 5000), want: 1024},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, LineCapacity(tt.text))
		})
	}
}

// TestIsBlank verifies that IsBlank matches [strings.TrimSpace] for text of
// only whitespace, ASCII or not, and for text with other characters.
func TestIsBlank(t *testing.T) {
	t.Parallel()

	for _, text := range []string{"", " ", "\t\r\n\v\f", "\u00a0", " \u3000\u0085"} {
		assert.True(t, IsBlank(text), "%q", text)
		assert.Empty(t, strings.TrimSpace(text), "%q", text)
	}

	for _, text := range []string{"a", "  a", "\u3000x", "\u4e16\u754c", " \xff"} {
		assert.False(t, IsBlank(text), "%q", text)
		assert.NotEmpty(t, strings.TrimSpace(text), "%q", text)
	}
}

// TestPartition verifies the chunks of empty, short, and long text, with and
// without whitespace to split at. A chunk size below 1 yields no chunks. A
// search distance longer than the chunk size searches only within the chunk.
// A split at the space right after a chunk ends the text when nothing follows
// the space. Chunks of only whitespace are left out, and so is the whole CRLF
// line break at a split.
func TestPartition(t *testing.T) {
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
		{name: "as many bytes as the chunk size", input: "abcde", chunkSize: 5, distance: 3, wantTexts: []string{"abcde"}},
		{name: "invalid byte in one chunk", input: "a\xffb", chunkSize: 5, distance: 3, wantTexts: []string{"a\uFFFDb"}},
		{name: "stray continuation bytes past one chunk", input: "ab\x80\x80", chunkSize: 3, distance: 0, wantTexts: []string{"ab\uFFFD", "\uFFFD"}},
		{name: "only whitespace in one chunk", input: " \t ", chunkSize: 5, distance: 3, wantTexts: []string{}},
		{name: "more bytes than the chunk size in one chunk", input: "héllo", chunkSize: 5, distance: 3, wantTexts: []string{"héllo"}},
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

			assert.Equal(t, tt.wantTexts, itemTexts(Partition(tt.input, tt.chunkSize, tt.distance)))
		})
	}
}

// TestTitled verifies that the title goes on its own line before the
// message, and that either part alone is returned as is.
func TestTitled(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "hello", Titled("", "hello"))
	assert.Equal(t, "Alert\nhello", Titled("Alert", "hello"))
	assert.Equal(t, "Alert", Titled("Alert", ""))
	assert.Empty(t, Titled("", ""))
}

// TestEllipsis verifies that Ellipsis keeps text within the limit and cuts
// longer text on a rune boundary, with the suffix when it fits.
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

// TestItemsFromLines verifies the item text of each line with text.
// Blank lines make no item. Long lines are truncated with the ellipsis, and a
// line whose truncated text is blank makes no item either.
func TestItemsFromLines(t *testing.T) {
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
		{name: "blank and CRLF lines skipped", plain: "a\r\n\r\n \t\nb", maxLength: 100, want: []string{"a", "b"}},
		{name: "zero limit", plain: "a\nb", maxLength: 0, want: []string{}},
		{name: "truncated text of only whitespace", plain: "   abc\nxyz", maxLength: 3, want: []string{"xyz"}},
		{name: "long line of only whitespace", plain: strings.Repeat(" ", 30) + "\na", maxLength: 20, want: []string{"a"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, itemTexts(ItemsFromLines(tt.plain, tt.maxLength)))
		})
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

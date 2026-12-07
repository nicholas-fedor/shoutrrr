package msgtext

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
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

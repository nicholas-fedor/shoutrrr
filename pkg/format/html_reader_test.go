package format

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestTagName verifies the tag name read from a tag's own text.
//
// The name ends at whitespace, a slash, a closing bracket, or the end of the
// text. It is lower-cased.
func TestTagName(t *testing.T) {
	t.Parallel()

	// tests lists the tags and the name each should give.
	tests := []struct {
		name     string
		raw      string
		expected []byte
	}{
		{"start tag", "<p>", []byte("p")},
		{"end tag", "</p>", []byte("p")},
		{"upper case", "<DIV>", []byte("div")},
		{"mixed case end tag", "</BlockQuote>", []byte("blockquote")},
		{"attribute after a space", `<a href="x">`, []byte("a")},
		{"attribute after a line break", "<a\nhref=x>", []byte("a")},
		{"attribute after a tab", "<a\thref=x>", []byte("a")},
		{"attribute after a form feed", "<a\fhref=x>", []byte("a")},
		{"attribute after a carriage return", "<a\rhref=x>", []byte("a")},
		{"self-closing", "<br/>", []byte("br")},
		{"cut off", "<h1", []byte("h1")},
		{"digits and punctuation", "<x-1.b:c>", []byte("x-1.b:c")},
		{"characters next to the letters", "<x@[`{>", []byte("x@[`{")},
		{"longest name that fits", "<" + strings.Repeat("a", maxTagName) + ">", []byte(strings.Repeat("a", maxTagName))},
		{"longest name that fits, cut off", "<" + strings.Repeat("a", maxTagName), []byte(strings.Repeat("a", maxTagName))},
		{"name longer than the buffer", "<" + strings.Repeat("a", maxTagName+1) + ">", nil},
		{"name longer than the buffer, cut off", "</" + strings.Repeat("A", maxTagName+1), nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var buffer [maxTagName]byte

			assert.Equal(t, tt.expected, tagName([]byte(tt.raw), &buffer))
		})
	}
}

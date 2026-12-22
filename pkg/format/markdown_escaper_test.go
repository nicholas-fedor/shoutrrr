package format

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestMarkdownSyntax verifies that a character the table of Markdown syntax
// leaves out needs no backslash inside a line. The full check can be skipped
// for it.
func TestMarkdownSyntax(t *testing.T) {
	t.Parallel()

	for char := range 256 {
		if markdownSyntax[char] {
			continue
		}

		escaper := markdownEscaper{lineStart: false, numbered: false, heading: false, partial: true}
		run := []byte{'a', byte(char), 'a'}

		assert.False(t, escaper.needsEscape(run, 1), "character %q", rune(char))
	}
}

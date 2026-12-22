package format

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestConvertFormatTextToMarkdown verifies the Markdown that plain text
// converts to.
//
// Only characters that Markdown would read as syntax get a backslash. Each
// line keeps its line break. A line inside a paragraph keeps its indentation.
// Any other line keeps at most three spaces of it.
func TestConvertFormatTextToMarkdown(t *testing.T) {
	t.Parallel()

	// tests lists the inputs and the output each should convert to.
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"empty string", "", ""},
		{"plain text", "plain text", "plain text"},
		{"unicode safe", "你好世界", "你好世界"},

		// Characters that are syntax anywhere in a line.
		{"asterisk", "use * for emphasis", "use \\* for emphasis"},
		{"underscore", "use _ for emphasis", "use \\_ for emphasis"},
		{"underscore inside a word", "snake_case", "snake_case"},
		{"backtick", "code: `cmd`", "code: \\`cmd\\`"},
		{"brackets", "[not a link]", "\\[not a link\\]"},
		{"image", "![x](y)", "!\\[x\\](y)"},
		{"tag", "<b>x</b>", "\\<b>x\\</b>"},
		{"backslash", "a\\*b", "a\\\\\\*b"},
		{"backslash at the end of a line", "a\\\nb", "a\\\\\nb"},
		{"exclamation mark at the end", "Done!", "Done!"},

		// Ampersands are syntax only where they start an entity.
		{"named entity", "&copy;", "\\&copy;"},
		{"numbered entity", "&#35; &#x23;", "\\&#35; \\&#x23;"},
		{"ampersand inside a word", "R&D", "R&D"},
		{"ampersand before a space", "a & b;", "a & b;"},
		{"ampersand at the end of a line", "a &\ncopy;", "a &\ncopy;"},
		{"URL with a query", "https://example.com/a_b?c=1&d=2", "https://example.com/a_b?c=1&d=2"},

		// Characters that are syntax only at the start of a line.
		{"heading", "# x", "\\# x"},
		{"number sign inside a line", "fix # 1 #", "fix # 1 #"},
		{"quote", "> x", "\\> x"},
		{"dash item", "- x", "\\- x"},
		{"plus item", "+ x", "\\+ x"},
		{"numbered item", "1. x", "1\\. x"},
		{"numbered item with a parenthesis", "12) x", "12\\) x"},
		{"number inside a line", "x 1. y", "x 1. y"},
		{"dash after a number", "1-2", "1-2"},
		{"heading underline", "a\n===", "a\n\\==="},
		{"dashed heading underline", "a\n---", "a\n\\---"},
		{"tilde fence", "~~~\nx", "\\~~~\nx"},
		{"number split over two lines", "1\n. x", "1\n. x"},

		// Indentation. Four spaces or a tab start a code block only where a
		// paragraph can start.
		{"indented heading", "  # x", "  \\# x"},
		{"indented item after text", "a\n  - b", "a\n  \\- b"},
		{"three spaces", "   x", "   x"},
		{"four spaces", "    x", "   x"},
		{"tab", "\tx", "x"},
		{"spaces and a tab", "  \tx", "  x"},
		{"four spaces after text", "a\n    b", "a\n    b"},
		{"tab after text", "a\n\tb", "a\n\tb"},
		{"four spaces after a blank line", "a\n\n    b", "a\n\n   b"},
		{"four spaces after a line of whitespace", "a\n \t\n    b", "a\n \t\n   b"},
		{"four spaces on a blank first line", "    \n    x", "   \n   x"},
		{"four spaces before a carriage return", "    \rx", "   \rx"},
		{"syntax after wide indentation", "a\n      # b", "a\n      \\# b"},

		// Line breaks.
		{"blank lines", "a\n\n\nb\n", "a\n\n\nb\n"},
		{"CRLF", "a\r\n# b\r\n\r\n    c", "a\r\n\\# b\r\n\r\n   c"},
		{"four spaces after text and CRLF", "a\r\n    b", "a\r\n    b"},
		{"carriage return", "a\r# b", "a\r\\# b"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ConvertFormat(tt.input, "text", "markdown")
			require.NoError(t, err)
			assert.Equal(t, tt.expected, got)
		})
	}
}

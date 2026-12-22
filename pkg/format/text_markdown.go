package format

import (
	"bytes"
	"strings"

	"github.com/yuin/goldmark/v2/util"
)

// Limits of the conversion from text to Markdown.
const (
	// maxParagraphIndent is the most spaces that can start a paragraph. One
	// more starts a code block.
	maxParagraphIndent = 3
	// escapeHeadroom is how many bytes of text there are to each byte set aside
	// for a backslash. Text that needs no more backslashes than that is
	// converted in one allocation.
	escapeHeadroom = 8
)

// textToMarkdown converts plain text to the Markdown that [ConvertFormat]
// describes.
//
// Text that needs no change is returned without a copy.
//
// Parameters:
//   - body: the plain text.
//
// Returns:
//   - string: the Markdown.
func textToMarkdown(body string) string {
	var out strings.Builder

	text := util.StringToReadOnlyBytes(body)
	escaper := markdownEscaper{lineStart: false, numbered: false, heading: false, partial: false}

	// The text before this index is written or left out.
	written := 0

	// writeUntil writes the text up to an index.
	writeUntil := func(end int) {
		if out.Cap() == 0 {
			out.Grow(len(text) + len(text)/escapeHeadroom)
		}

		out.Write(text[written:end])

		written = end
	}

	// A line with text is always part of a paragraph, because every character
	// that opens another kind of block is escaped.
	inParagraph := false

	index := 0

	for index < len(text) {
		lineStart := index
		for index < len(text) && (text[index] == ' ' || text[index] == '\t') {
			index++
		}

		textStart := index

		// Inside a paragraph, indentation of any width is only whitespace.
		// Outside one, a blank line is cut too. goldmark reads no line ending in
		// a lone carriage return and would start a code block before it.
		if !inParagraph {
			indent := text[lineStart:textStart]

			if kept := min(util.TrimLeftLength(indent, []byte{' '}), maxParagraphIndent); kept < len(indent) {
				writeUntil(lineStart + kept)

				written = textStart
			}
		}

		escaper.startLine()

		index = escaper.nextEscape(text, index)
		for index < len(text) && !isLineBreak(text[index]) {
			writeUntil(index)
			out.WriteByte('\\')

			index = escaper.nextEscape(text, index+1)
		}

		inParagraph = index > textStart

		// A carriage return and a line feed are one line break.
		if bytes.HasPrefix(text[index:], []byte("\r\n")) {
			index++
		}

		index++
	}

	if out.Len() == 0 {
		return body[written:]
	}

	writeUntil(len(text))

	return out.String()
}

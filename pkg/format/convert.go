package format

import (
	"errors"
	"fmt"
	"html"
	"strings"
)

// ErrUnsupportedFormat indicates a conversion between formats that
// [ConvertFormat] does not support.
var ErrUnsupportedFormat = errors.New("unsupported format conversion")

// ConvertFormat converts a message body from one format to another.
//
// The formats are "text", "markdown", and "html". Each conversion works as
// follows.
//   - markdown → text: renders the Markdown to HTML and returns its text
//   - html → text: returns the text as the HTML displays
//   - text → markdown: escapes special characters for safe markdown inclusion
//   - text → html: escapes HTML entities
//   - markdown → html: renders the Markdown to HTML
//   - html → markdown: converts the HTML to CommonMark, with its text escaped
//   - any → same format: returns body unchanged
//
// Markdown renders to HTML as CommonMark specifies, except in three ways. A
// single line break becomes a <br> tag, as notification text expects. HTML
// written in the Markdown is shown as text. A link or image whose target uses
// the javascript, vbscript, file, or data scheme keeps an empty target. A
// data target that starts data:image/png;, gif;, jpeg;, or webp; is kept.
//
// HTML converts to text by the following rules. Whitespace collapses. A
// paragraph, heading, list, or table starts on a line of its own. A list item
// starts with a dash, or with its number in an ordered list. The numbers count
// up from the list's start attribute. A link is followed by its target in
// parentheses, unless its text already shows the target. An image is replaced
// by its alt text. Table cells are separated by tabs. The lines of a block
// quote start with "> ". The text of a pre element keeps its layout. Content
// that never displays is left out, such as scripts, styles, templates, the
// title, and comments.
//
// HTML converts to Markdown by the same layout rules, written in CommonMark.
// Strong and emphasized text keep their marks. Code keeps its backticks. A pre
// element becomes a fenced code block. A heading starts with a number sign for
// each level. Code and pre elements keep only the text of the elements inside
// them. A link becomes a Markdown link. An image becomes an image link.
// One whose target a link may not use, such as a script, keeps only its text.
// A link ends with its line. The later lines of a list item are indented to
// stay inside it. Text is escaped where Markdown would read it as syntax.
// CommonMark reads no mark that stands between a letter and punctuation. Such
// a mark shows as written. Table cells are separated by tabs, because
// CommonMark has no tables.
//
// Parameters:
//   - body: the message body to convert.
//   - from: the source format.
//   - targetFormat: the desired output format.
//
// Returns:
//   - string: the converted body.
//   - error: an error wrapping [ErrUnsupportedFormat] that names both formats
//     for an unsupported conversion, or nil.
func ConvertFormat(body, from, targetFormat string) (string, error) {
	if from == targetFormat {
		return body, nil
	}

	switch from {
	case "markdown":
		switch targetFormat {
		case "text":
			return htmlToText(markdownToHTML(body)), nil
		case "html":
			return markdownToHTML(body), nil
		}
	case "html":
		switch targetFormat {
		case "text":
			return htmlToText(body), nil
		case "markdown":
			return htmlToMarkdown(body), nil
		}
	case "text":
		switch targetFormat {
		case "markdown":
			return textToMarkdown(body), nil
		case "html":
			return textToHTML(body), nil
		}
	}

	return "", fmt.Errorf("%w: %s → %s", ErrUnsupportedFormat, from, targetFormat)
}

// textToMarkdown escapes special characters in the body for safe markdown inclusion.
//
// Parameters:
//   - body: the plain text.
//
// Returns:
//   - string: the escaped markdown text.
func textToMarkdown(body string) string {
	text := strings.ReplaceAll(body, "_", "\\_")
	text = strings.ReplaceAll(text, "*", "\\*")
	text = strings.ReplaceAll(text, "`", "\\`")
	text = strings.ReplaceAll(text, "[", "\\[")

	return text
}

// textToHTML escapes HTML entities in the body.
//
// Parameters:
//   - body: the plain text.
//
// Returns:
//   - string: the HTML-escaped text.
func textToHTML(body string) string {
	return html.EscapeString(body)
}

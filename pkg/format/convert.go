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

// ConvertFormat converts a message body between the "text", "markdown", and
// "html" formats.
//
// A body is returned unchanged when both formats are the same. The other
// conversions work as follows.
//   - text → markdown escapes underscores, asterisks, backticks, and opening
//     brackets.
//   - text → html escapes the characters that HTML reads as markup.
//   - markdown → html renders CommonMark. A single line break becomes a <br>
//     tag. HTML written in the Markdown shows as text. A link or image loses
//     a javascript, vbscript, file, or data target, apart from a PNG, GIF,
//     JPEG, or WebP data image.
//   - markdown → text renders the Markdown to HTML, then converts that HTML
//     to text.
//   - html → text keeps the lines that the HTML displays. Content that never
//     displays, such as a script, is left out. A link is followed by its
//     target unless its text shows it. An image gives its alt text.
//   - html → markdown writes CommonMark with the same lines. Text that
//     Markdown would read as syntax is escaped. A link or image whose target
//     is relative or a script keeps only its text or alt text.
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

package format

import (
	"errors"
	"fmt"
	"html"
	"regexp"
	"strings"
)

// The pattern for the HTML to Markdown conversion, and the conversion error.
var (
	// htmlTagRegex matches an HTML tag.
	htmlTagRegex = regexp.MustCompile(`<[^>]+>`)
	// ErrUnsupportedFormat indicates a conversion between formats that
	// [ConvertFormat] does not support.
	ErrUnsupportedFormat = errors.New("unsupported format conversion")
)

// ConvertFormat converts a message body from one format to another.
//
// The formats are "text", "markdown", and "html". Each conversion works as
// follows.
//   - markdown → text: renders the Markdown to HTML and returns its text
//   - html → text: returns the text as the HTML displays
//   - text → markdown: escapes special characters for safe markdown inclusion
//   - text → html: escapes HTML entities
//   - markdown → html: renders the Markdown to HTML
//   - html → markdown: converts basic HTML to markdown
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

// htmlToMarkdown converts basic HTML to markdown.
//
// Parameters:
//   - body: the HTML text.
//
// Returns:
//   - string: the markdown text.
func htmlToMarkdown(body string) string {
	var lastHref string

	text := htmlTagRegex.ReplaceAllStringFunc(body, func(tag string) string {
		lower := strings.ToLower(tag)
		switch {
		case strings.HasPrefix(lower, "<br"):
			return "\n"
		case lower == "</strong>", lower == "</b>":
			return "**"
		case lower == "</em>", lower == "</i>":
			return "_"
		case strings.HasPrefix(lower, "<h1"):
			return "# "
		case strings.HasPrefix(lower, "<h2"):
			return "## "
		case strings.HasPrefix(lower, "<h3"):
			return "### "
		case strings.HasPrefix(lower, "<h4"):
			return "#### "
		case strings.HasPrefix(lower, "<h5"):
			return "##### "
		case strings.HasPrefix(lower, "<h6"):
			return "###### "
		case strings.HasPrefix(lower, "<a") && (len(lower) > 2 && (lower[2] == ' ' || lower[2] == '>')):
			if idx := strings.Index(lower, `href="`); idx != -1 {
				start := idx + len(`href="`)

				end := strings.Index(lower[start:], `"`)
				if end != -1 {
					lastHref = tag[start : start+end]
				}
			} else if idx := strings.Index(lower, `href='`); idx != -1 {
				start := idx + len(`href='`)

				end := strings.Index(lower[start:], `'`)
				if end != -1 {
					lastHref = tag[start : start+end]
				}
			}

			return "["
		case lower == "</a>":
			href := lastHref
			lastHref = ""

			if href != "" {
				return "](" + href + ")"
			}

			return "]"
		case strings.HasPrefix(lower, "<strong") && (len(lower) > 7 && (lower[7] == '>' || lower[7] == ' ')),
			strings.HasPrefix(lower, "<b") && (len(lower) > 2 && (lower[2] == '>' || lower[2] == ' ')):
			return "**"
		case strings.HasPrefix(lower, "<em") && (len(lower) > 3 && (lower[3] == '>' || lower[3] == ' ')),
			strings.HasPrefix(lower, "<i") && (len(lower) > 2 && (lower[2] == '>' || lower[2] == ' ')):
			return "_"
		case lower == "</p>":
			return "\n\n"
		case strings.HasPrefix(lower, "</h1"), strings.HasPrefix(lower, "</h2"),
			strings.HasPrefix(lower, "</h3"), strings.HasPrefix(lower, "</h4"),
			strings.HasPrefix(lower, "</h5"), strings.HasPrefix(lower, "</h6"):
			return "\n"
		case strings.HasPrefix(lower, "</"), strings.HasPrefix(lower, "<!"):
			return ""
		default:
			return ""
		}
	})

	text = strings.TrimSpace(text)
	text = html.UnescapeString(text)

	return text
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

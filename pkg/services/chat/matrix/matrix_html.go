package matrix

import (
	"cmp"
	"html"
	"strings"

	nethtml "golang.org/x/net/html"
)

// maxNesting is the deepest the Matrix specification lets the tags of a
// formatted body nest.
const maxNesting = 100

// fitMarkdownHTML makes the HTML that Markdown renders to fit the tags and
// attributes the Matrix specification lets a formatted body hold.
//
// An image whose source is not an mxc:// URL becomes a link to its source,
// since clients show no other image. Its text is the alt text, or the source
// when it has none. An image without a source is its alt text.
//
// Parameters:
//   - rendered: the HTML that the Markdown renders to.
//
// Returns:
//   - string: the HTML with its images fitted.
//   - bool: false when its tags nest deeper than the specification allows.
func fitMarkdownHTML(rendered string) (string, bool) {
	// A tag can only nest deeper than the limit when there are more tags than
	// the limit, so most messages need no reading.
	if !strings.Contains(rendered, "<img") && strings.Count(rendered, "<") <= maxNesting {
		return rendered, true
	}

	tokenizer := nethtml.NewTokenizer(strings.NewReader(rendered))

	var out strings.Builder

	out.Grow(len(rendered))

	depth := 0

	for {
		kind := tokenizer.Next()

		switch kind {
		case nethtml.ErrorToken:
			return out.String(), true
		case nethtml.StartTagToken, nethtml.SelfClosingTagToken:
			name, hasAttr := tokenizer.TagName()

			switch string(name) {
			case "img":
				writeImage(&out, tokenizer, hasAttr)

				continue
			case "br", "hr":
			default:
				if kind == nethtml.StartTagToken {
					depth++
					if depth > maxNesting {
						return "", false
					}
				}
			}
		case nethtml.EndTagToken:
			depth--
		case nethtml.TextToken, nethtml.CommentToken, nethtml.DoctypeToken:
		default:
		}

		out.Write(tokenizer.Raw())
	}
}

// writeImage writes an image tag of rendered Markdown as the HTML that a
// Matrix client shows.
//
// Parameters:
//   - out: the HTML being written.
//   - tokenizer: the tokenizer, at the image tag.
//   - hasAttr: whether the tag has attributes left to read.
func writeImage(out *strings.Builder, tokenizer *nethtml.Tokenizer, hasAttr bool) {
	var source, alt string

	for hasAttr {
		var key, value []byte

		key, value, hasAttr = tokenizer.TagAttr()

		switch string(key) {
		case "src":
			source = string(value)
		case "alt":
			alt = string(value)
		default:
		}
	}

	switch {
	case strings.HasPrefix(source, "mxc://"):
		out.Write(tokenizer.Raw())
	case source == "":
		out.WriteString(html.EscapeString(alt))
	default:
		out.WriteString(`<a href="`)
		out.WriteString(html.EscapeString(source))
		out.WriteString(`">`)
		out.WriteString(html.EscapeString(cmp.Or(alt, source)))
		out.WriteString("</a>")
	}
}

// onlyParagraphs reports whether HTML holds no tags but paragraphs and line
// breaks, so its text shows all it says.
//
// Parameters:
//   - formatted: the HTML.
//
// Returns:
//   - bool: whether every tag is p or br.
func onlyParagraphs(formatted string) bool {
	for rest := formatted; ; {
		start := strings.IndexByte(rest, '<')
		if start < 0 {
			return true
		}

		rest = strings.TrimPrefix(rest[start+1:], "/")

		end := 0
		for end < len(rest) && isTagNameByte(rest[end]) {
			end++
		}

		// A "<" that starts no tag name is text, or a comment that shows nothing.
		if end > 0 && !isDigit(rest[0]) {
			if name := strings.ToLower(rest[:end]); name != "p" && name != "br" {
				return false
			}
		}
	}
}

// isDigit reports whether a byte is an ASCII digit, which cannot start a tag
// name.
//
// Parameters:
//   - b: the byte.
//
// Returns:
//   - bool: whether it is 0 to 9.
func isDigit(b byte) bool {
	return '0' <= b && b <= '9'
}

// isTagNameByte reports whether a byte can be part of an HTML tag name.
//
// Parameters:
//   - b: the byte.
//
// Returns:
//   - bool: whether it is an ASCII letter or digit.
func isTagNameByte(b byte) bool {
	return 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z' || isDigit(b)
}

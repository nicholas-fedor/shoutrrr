package format

import (
	"bytes"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark/v2/util"

	nethtml "golang.org/x/net/html"
)

// htmlReader reads the tokens of an HTML document that carry its content.
//
// It leaves out comments, the doctype, and each element whose content never
// displays, with everything inside it. Those are the template element and the
// elements that hold hidden text.
type htmlReader struct {
	// tokenizer splits the document into tokens, or is nil for a document
	// without a tag.
	tokenizer *nethtml.Tokenizer
	// plain is the text of a document without a tag, until it is read.
	plain []byte
	// templates is the number of open template elements.
	templates int
	// name holds the lower-cased name of the tag last read.
	name [maxTagName]byte
	// afterPreStart reports whether the last token was a pre start tag.
	afterPreStart bool
	// hiddenText reports whether an element that holds hidden text is open.
	hiddenText bool
}

// Names of the elements that more than one rule reads.
const (
	// blockquoteElement is the name of the block quote element.
	blockquoteElement = "blockquote"
	// preElement is the name of the preformatted text element.
	preElement = "pre"
)

// maxTagName is the length of the longest tag name that is read. Every
// element with a rule here has a shorter name.
const maxTagName = 16

// attribute returns the value of an attribute of the start tag last read.
//
// The attributes of a tag can be read once, so a tag is read by one call to
// attribute or [htmlReader.attributes]. The first of two attributes with one
// name counts, as HTML reads them.
//
// Parameters:
//   - key: the lower-cased attribute name.
//
// Returns:
//   - []byte: the value with its entities decoded, valid until the next token
//     is read, or nil for a tag without the attribute.
func (r *htmlReader) attribute(key string) []byte {
	// The tokenizer's call sequence puts TagName before TagAttr.
	_, hasAttr := r.tokenizer.TagName()

	for hasAttr {
		var name, value []byte

		name, value, hasAttr = r.tokenizer.TagAttr()
		if string(name) == key {
			return value
		}
	}

	return nil
}

// attributes returns the values of two attributes of the start tag last read.
//
// Parameters:
//   - first: the lower-cased name of the first attribute.
//   - second: the lower-cased name of the second attribute, another name than
//     the first.
//
// Returns:
//   - firstValue: the first attribute's value, read as [htmlReader.attribute]
//     reads it.
//   - secondValue: the second attribute's value, read as the first is.
//
//nolint:nonamedreturns // Same-type returns need names.
func (r *htmlReader) attributes(first, second string) (firstValue, secondValue []byte) {
	// The tokenizer's call sequence puts TagName before TagAttr.
	_, hasAttr := r.tokenizer.TagName()

	for hasAttr && (firstValue == nil || secondValue == nil) {
		var name, value []byte

		name, value, hasAttr = r.tokenizer.TagAttr()

		switch {
		case firstValue == nil && string(name) == first:
			firstValue = value
		case secondValue == nil && string(name) == second:
			secondValue = value
		default:
		}
	}

	return firstValue, secondValue
}

// next returns the next token that carries content.
//
// Returns:
//   - nethtml.TokenType: a text token, a start tag token for a start or
//     self-closing tag, an end tag token, or an error token at the end of the
//     HTML.
//   - []byte: the text with its entities decoded, or the lower-cased tag name,
//     valid until the next token is read. A tag name longer than 16 bytes is
//     nil.
func (r *htmlReader) next() (nethtml.TokenType, []byte) {
	if r.tokenizer == nil {
		text := r.plain
		r.plain = nil

		if text == nil {
			return nethtml.ErrorToken, nil
		}

		return nethtml.TextToken, text
	}

	for {
		token := r.tokenizer.Next()

		// Only the token after a pre start tag directly follows it.
		afterPreStart := r.afterPreStart
		r.afterPreStart = false

		switch token {
		case nethtml.ErrorToken:
			// The only error is the end of the HTML, which is in memory.
			return token, nil
		case nethtml.TextToken:
			if r.templates > 0 || r.hiddenText {
				continue
			}

			text := r.tokenizer.Text()

			// HTML leaves out a line break that directly follows a pre start
			// tag.
			if afterPreStart {
				text = bytes.TrimPrefix(text, []byte{'\n'})
			}

			return token, text
		case nethtml.StartTagToken, nethtml.SelfClosingTagToken:
			name := tagName(r.tokenizer.Raw(), &r.name)

			// No script runs here, so the content of a noscript element
			// displays. The tokenizer reads it as HTML only when told to,
			// inside a template too.
			if string(name) == "noscript" {
				r.tokenizer.NextIsNotRawText()
			}

			switch {
			case string(name) == "template":
				r.templates++

				continue
			case isHiddenText(name):
				r.hiddenText = true

				continue
			case r.templates > 0:
				continue
			default:
			}

			r.afterPreStart = string(name) == preElement

			// HTML reads a self-closing tag as a start tag.
			return nethtml.StartTagToken, name
		case nethtml.EndTagToken:
			name := tagName(r.tokenizer.Raw(), &r.name)

			switch {
			case string(name) == "template":
				r.templates = max(r.templates-1, 0)

				continue
			case isHiddenText(name):
				r.hiddenText = false

				continue
			case r.templates > 0:
				continue
			default:
			}

			return token, name
		case nethtml.CommentToken, nethtml.DoctypeToken:
		default:
		}
	}
}

// newHTMLReader returns a reader of an HTML document.
//
// Parameters:
//   - body: the HTML text.
//
// Returns:
//   - htmlReader: the reader, before the document's first token.
func newHTMLReader(body string) htmlReader {
	reader := htmlReader{
		tokenizer:     nil,
		plain:         nil,
		templates:     0,
		name:          [maxTagName]byte{},
		afterPreStart: false,
		hiddenText:    false,
	}

	// HTML without a tag is one run of text, which needs no tokenizer.
	if strings.IndexByte(body, '<') < 0 {
		// The writers only read the text, so it needs no copy.
		reader.plain = util.StringToReadOnlyBytes(nethtml.UnescapeString(body))
	} else {
		reader.tokenizer = nethtml.NewTokenizer(strings.NewReader(body))
	}

	return reader
}

// appendLinkTarget appends a link's target as a reader would follow it.
//
// A target inside the page is left out, because it leads nowhere outside the
// page. The target loses the whitespace and control characters at its ends,
// and its tabs and line breaks, as a URL does when a browser reads it.
//
// Parameters:
//   - dst: the buffer to append to.
//   - href: the value of the link's href attribute.
//
// Returns:
//   - []byte: the buffer, which holds nothing more for a target inside the
//     page or an empty target.
func appendLinkTarget(dst, href []byte) []byte {
	target := bytes.TrimFunc(href, isURLTrim)
	if bytes.HasPrefix(target, []byte{'#'}) {
		return dst
	}

	for {
		end := bytes.IndexAny(target, "\t\n\r")
		if end < 0 {
			return append(dst, target...)
		}

		dst = append(dst, target[:end]...)
		target = target[end+1:]
	}
}

// isHiddenText reports whether an element holds text that never displays.
//
// The tokenizer reads the content of each such element as one run of text
// that ends at the element's end tag.
//
// Parameters:
//   - name: the lower-cased tag name.
//
// Returns:
//   - bool: true for a script, style, title, iframe, noembed, or noframes
//     element.
func isHiddenText(name []byte) bool {
	switch string(name) {
	case "script", "style", "title", "iframe", "noembed", "noframes":
		return true
	default:
		return false
	}
}

// isSpace reports whether HTML counts a character as whitespace.
//
// Parameters:
//   - char: the character.
//
// Returns:
//   - bool: true for a space, tab, line feed, form feed, or carriage return.
func isSpace(char byte) bool {
	switch char {
	case ' ', '\t', '\n', '\f', '\r':
		return true
	default:
		return false
	}
}

// isSpaceRune reports whether HTML counts a character as whitespace.
//
// Parameters:
//   - char: the character.
//
// Returns:
//   - bool: true for a space, tab, line feed, form feed, or carriage return.
func isSpaceRune(char rune) bool {
	return char < utf8.RuneSelf && isSpace(byte(char)) //nolint:gosec // The character is ASCII, checked before the conversion.
}

// isURLTrim reports whether a character is trimmed from the ends of a link's
// target.
//
// Parameters:
//   - char: the character.
//
// Returns:
//   - bool: true for a control character below U+0020, a space, or other
//     Unicode whitespace.
func isURLTrim(char rune) bool {
	return char <= ' ' || unicode.IsSpace(char)
}

// tagName returns the lower-cased name of a tag.
//
// It reads the name from the tag's own text, which saves the copy that the
// tokenizer makes of each name it returns.
//
// Parameters:
//   - raw: the text of a start or end tag, from its opening bracket.
//   - buffer: the space that holds the name.
//
// Returns:
//   - []byte: the name, valid until the buffer is written again, or nil for a
//     name longer than the buffer.
func tagName(raw []byte, buffer *[maxTagName]byte) []byte {
	raw = raw[1:]
	if len(raw) > 0 && raw[0] == '/' {
		raw = raw[1:]
	}

	for index, char := range raw {
		if isSpace(char) || char == '/' || char == '>' {
			return buffer[:index]
		}

		if index == len(buffer) {
			return nil
		}

		if char >= 'A' && char <= 'Z' {
			char += 'a' - 'A'
		}

		buffer[index] = char
	}

	return buffer[:len(raw)]
}

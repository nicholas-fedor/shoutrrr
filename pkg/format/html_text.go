package format

import (
	"bytes"
	"encoding/hex"
	"strings"

	nethtml "golang.org/x/net/html"
)

// textWriter builds the plain text of an HTML document from its tokens.
type textWriter struct { // betteralign:ignore // The embedded layout comes first, as embeddedstructfieldcheck requires.
	// lineLayout lays out the text's lines.
	lineLayout

	// href is the target to write after the open link's text, or empty.
	href []byte
	// lastItem is the index among the containers of the list item opened
	// last, or -1 before the first.
	lastItem int
	// preformatted is the number of open pre elements.
	preformatted int
	// linkStart is where the text written since the last link opened starts
	// in the output, or -1 while there is none.
	linkStart int
}

// Markers of the conversion from HTML to text.
const (
	// noLinkText marks that no text followed the last link start.
	noLinkText = -1
	// escapeLength is the length of a percent escape in a URL, such as %3F.
	escapeLength = 3
	// itemIndent is the number of spaces that each list around an item's own
	// list indents the item's marker by.
	itemIndent = 2
)

// closeLink ends the open link and writes its target after its text, unless
// the text already shows the target.
func (w *textWriter) closeLink() {
	// The target keeps its bytes while the field is emptied for the next
	// link, which reuses its memory.
	href := w.href
	w.href = w.href[:0]

	if len(href) == 0 {
		return
	}

	if w.linkStart == noLinkText {
		w.write(href)

		return
	}

	if !showsTarget(w.out.String()[w.linkStart:], href) {
		w.out.WriteString(" (")
		w.out.Write(href)
		w.out.WriteByte(')')
	}
}

// endTag handles an end tag.
//
// Parameters:
//   - name: the lower-cased tag name.
func (w *textWriter) endTag(name []byte) {
	switch string(name) {
	case preElement:
		w.preformatted = max(w.preformatted-1, 0)
	case "a":
		w.closeLink()
	default:
	}

	w.endElement(name, blockBreaks(name))
}

// finish ends the open link and returns the text.
//
// Returns:
//   - string: the text.
func (w *textWriter) finish() string {
	w.closeLink()

	return w.out.String()
}

// item starts a list item on a line that opens with the item's marker.
//
// Each list around the item's own indents the marker by two spaces. The
// item's later lines are not indented. An item that opens before the item
// around it shows its marker leaves that item without one.
func (w *textWriter) item() {
	// Only the item opened last can still wait for its marker, because each
	// item that opens leaves the one around it without one. An item there is
	// that item, since every item that opens moves the index.
	if w.lastItem >= 0 && w.lastItem < len(w.containers) && w.containers[w.lastItem].kind != quoteContainer {
		w.containers[w.lastItem].started = true
	}

	item := w.openItem()
	item.indent = itemIndent * min(max(len(w.lists)-1, 0), maxPrefixDepth-1)
	w.lastItem = len(w.containers) - 1
}

// openLink starts a link, ending a link that is still open.
//
// Parameters:
//   - href: the link's target.
func (w *textWriter) openLink(href []byte) {
	w.closeLink()

	w.linkStart = noLinkText
	w.href = appendLinkTarget(w.href, href)
}

// preText writes the text of a pre element as it is, line by line.
//
// Parameters:
//   - text: the text.
func (w *textWriter) preText(text []byte) {
	for {
		line, rest, found := bytes.Cut(text, []byte{'\n'})
		if len(line) > 0 {
			w.write(line)
		}

		if !found {
			return
		}

		w.breaks++
		text = rest
	}
}

// startTag handles a start tag.
//
// Parameters:
//   - reader: the reader, at the tag.
//   - name: the lower-cased tag name.
func (w *textWriter) startTag(reader *htmlReader, name []byte) {
	w.startElement(reader, name, blockBreaks(name))

	switch string(name) {
	case preElement:
		w.preformatted++
	case "li":
		w.item()
	case "a":
		w.openLink(reader.attribute("href"))
	case "img":
		w.text(reader.attribute("alt"))
	default:
	}
}

// text writes text, collapsing each run of whitespace into one space.
//
// Whitespace at the start or the end of a line is dropped. The text of a pre
// element keeps its layout.
//
// Parameters:
//   - text: the text, with its entities decoded.
func (w *textWriter) text(text []byte) {
	if w.preformatted > 0 {
		w.preText(text)

		return
	}

	for run, rest := w.nextRun(text); run != nil; run, rest = w.nextRun(rest) {
		w.write(run)
	}
}

// write writes text that holds no line break, after what is due before it.
//
// Parameters:
//   - text: the text.
func (w *textWriter) write(text []byte) {
	w.flush()

	if w.linkStart == noLinkText {
		w.linkStart = w.out.Len()
	}

	w.out.Write(text)
}

// htmlToText converts HTML to the plain text that [ConvertFormat] describes.
//
// Parameters:
//   - body: the HTML text.
//
// Returns:
//   - string: the plain text.
func htmlToText(body string) string {
	writer := textWriter{
		lineLayout:   newLineLayout(),
		href:         nil,
		lastItem:     -1,
		preformatted: 0,
		linkStart:    noLinkText,
	}

	// One allocation holds the text, which is seldom longer than its HTML.
	writer.out.Grow(len(body))

	reader := newHTMLReader(body)

	for {
		token, data := reader.next()

		switch token {
		case nethtml.TextToken:
			writer.text(data)
		case nethtml.StartTagToken:
			writer.startTag(&reader, data)
		case nethtml.EndTagToken:
			writer.endTag(data)
		case nethtml.ErrorToken, nethtml.SelfClosingTagToken, nethtml.CommentToken, nethtml.DoctypeToken:
			// The reader returns none of these but the error token, at the
			// end of the HTML.
			return writer.finish()
		default:
		}
	}
}

// showsTarget reports whether a link's text already shows its target.
//
// Parameters:
//   - text: the link's text.
//   - href: the link's target.
//
// Returns:
//   - bool: true when the text is the target. A mailto prefix of the target,
//     with or without the same prefix on the text, and a slash at the end of
//     either do not count. A percent escape in the target matches itself or
//     the character it encodes, unless that character is a percent sign, a
//     backslash, a tab, a line break, or one RFC 3986 reserves as a delimiter.
//     An escaped space or control character at either end matches only itself.
func showsTarget(text string, href []byte) bool {
	if text == string(href) {
		return true
	}

	address, mail := bytes.CutPrefix(href, []byte("mailto:"))
	if mail {
		text = strings.TrimPrefix(text, "mailto:")
	}

	address = bytes.TrimSuffix(address, []byte{'/'})
	text = strings.TrimSuffix(text, "/")

	// A text can show the target with its escapes as written.
	if text == string(address) {
		return true
	}

	// A decoded escape is never a slash, so trimming the slash before
	// decoding gives the same result as trimming it after.
	whole := len(address)

	for len(address) > 0 {
		char, size := address[0], 1

		// RFC 3986 section 2.2 makes a delimiter and its escape different URLs.
		// The WHATWG URL Standard reads a backslash in an http URL as a slash.
		// It removes tabs and line breaks anywhere in a URL. It removes spaces
		// and control characters at either end. Such an escape therefore
		// matches only itself.
		var decoded [1]byte
		if char == '%' && len(address) >= escapeLength {
			_, err := hex.Decode(decoded[:], address[1:escapeLength])
			end := len(address) == whole || len(address) == escapeLength

			if err == nil && strings.IndexByte(":/?#[]@!$&'()*+,;=%\\\t\n\r", decoded[0]) < 0 &&
				(decoded[0] > ' ' || !end) {
				char, size = decoded[0], escapeLength
			}
		}

		if text == "" || text[0] != char {
			return false
		}

		text = text[1:]
		address = address[size:]
	}

	return text == ""
}

package format

import (
	"bytes"
	"encoding/hex"
	"math"
	"strconv"
	"strings"

	nethtml "golang.org/x/net/html"
)

// htmlList is a list that the HTML being read has open.
type htmlList struct {
	// next is the number of the next item of an ordered list.
	next int
	// ordered reports whether the items are numbered.
	ordered bool
}

// itemMarker is the kind of marker that a list item's line starts with.
type itemMarker uint8

// htmlReader reads the tokens of an HTML document that carry its content.
//
// It leaves out comments, the doctype, and each element whose content never
// displays, with everything inside it. Those are the template element and the
// elements that hold hidden text.
type htmlReader struct {
	// tokenizer splits the document into tokens.
	tokenizer *nethtml.Tokenizer
	// templates is the number of open template elements.
	templates int
	// name holds the lower-cased name of the tag last read.
	name [maxTagName]byte
	// afterPreStart reports whether the last token was a pre start tag.
	afterPreStart bool
	// hiddenText reports whether an element that holds hidden text is open.
	hiddenText bool
}

// textWriter builds the plain text of an HTML document from its tokens.
//
// It writes a line break only once text follows it. The text therefore never
// starts or ends with one.
type textWriter struct {
	// href is the target to write after the open link's text, or empty.
	href []byte
	// lists holds the open lists, the innermost last.
	lists []htmlList
	// out is the text written so far.
	out strings.Builder
	// breaks is the number of line breaks to write before the next text.
	breaks int
	// quotes is the number of open block quotes.
	quotes int
	// tabs is the number of tabs to write before the next text of the row.
	tabs int
	// cellQuotes is the number of block quotes that were open when the open
	// table cell started.
	cellQuotes int
	// lineQuotes is the number of quote marks written on the current line.
	lineQuotes int
	// preformatted is the number of open pre elements.
	preformatted int
	// linkStart is where the text written since the last link opened starts
	// in the output, or -1 while there is none.
	linkStart int
	// markerDepth is the number of lists that were open at the item whose
	// marker the next line starts with.
	markerDepth int
	// markerNumber is the number of that item in an ordered list.
	markerNumber int
	// marker is the kind of list item marker that the next line starts with.
	marker itemMarker
	// rowHasCell reports whether the open table row has started a cell.
	rowHasCell bool
	// rowHasText reports whether a cell of the open table row holds text.
	rowHasText bool
	// cellStart reports whether the open table cell holds no text yet.
	cellStart bool
	// space reports whether whitespace followed the last text.
	space bool
}

// The kinds of list item marker.
const (
	// noMarker starts a line without a marker.
	noMarker itemMarker = iota
	// dashMarker starts a line with a dash.
	dashMarker
	// numberMarker starts a line with the item's number.
	numberMarker
)

// Limits and markers of the conversion from HTML to text.
const (
	// lineBreak ends the line.
	lineBreak = 1
	// blankLine ends the line and leaves the next one empty.
	blankLine = 2
	// maxPrefixDepth is the number of nested lists or block quotes that a
	// line shows. Deeper nesting adds no more to the line. That keeps the
	// length of the text in proportion to the HTML.
	maxPrefixDepth = 8
	// noLinkText marks that no text followed the last link start.
	noLinkText = -1
	// maxTagName is the length of the longest tag name that is read. Every
	// element with a rule here has a shorter name.
	maxTagName = 16
	// maxNumberLength is the length of the longest item number in decimal.
	maxNumberLength = 20
	// decimal is the base that item numbers are written in.
	decimal = 10
	// escapeLength is the length of a percent escape in a URL, such as %3F.
	escapeLength = 3
)

// attribute returns the value of an attribute of the start tag last read.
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

			r.afterPreStart = string(name) == "pre"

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

// block asks for line breaks before the next text.
//
// Requests do not add up. Nested blocks therefore leave one blank line at
// most. A request is dropped while the open table cell holds no text, because
// the blocks that open a cell do not break its row.
//
// Parameters:
//   - breaks: the line breaks that the element takes, or 0 for none.
func (w *textWriter) block(breaks int) {
	if w.cellStart {
		return
	}

	w.breaks = max(w.breaks, breaks)
}

// cell starts a table cell, separated from the cell before it by a tab that
// is written once text follows it.
//
// A cell stays on its row's line. The line breaks that the blocks of the cell
// before it left due are dropped, once the row has text.
func (w *textWriter) cell() {
	if w.rowHasCell {
		w.tabs++

		if w.rowHasText {
			w.breaks = 0
		}
	}

	w.rowHasCell = true
	w.cellStart = true
	w.cellQuotes = w.quotes
}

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

// closeList ends the innermost list.
//
// A marker that waits for the text of one of the list's items is dropped. A
// marker of an item around the list stays.
func (w *textWriter) closeList() {
	if w.markerDepth >= len(w.lists) {
		w.marker = noMarker
	}

	if len(w.lists) > 0 {
		w.lists = w.lists[:len(w.lists)-1]
	}

	w.listBreak()
}

// endRow ends the open table row.
//
// The tabs of the row's empty last cells are dropped. A row with text ends its
// line once, whatever line breaks the blocks in its cells left due.
func (w *textWriter) endRow() {
	if w.rowHasText {
		w.breaks = lineBreak
	}

	w.tabs = 0
	w.rowHasCell = false
	w.rowHasText = false
	w.cellStart = false
}

// endTag handles an end tag.
//
// Parameters:
//   - name: the lower-cased tag name.
func (w *textWriter) endTag(name []byte) {
	switch string(name) {
	case "blockquote":
		w.quotes = max(w.quotes-1, 0)
	case "pre":
		w.preformatted = max(w.preformatted-1, 0)
	case "ul", "ol":
		w.closeList()
	case "li":
		// An item without text leaves no marker for the text after it.
		w.marker = noMarker
	case "a":
		w.closeLink()
	case "tr", "table":
		w.endRow()
	default:
	}

	// The row ends before the element's own line breaks are asked for.
	w.block(blockBreaks(name))
}

// flush writes what is due before text.
//
// On a new line that is the line breaks and the line's quote marks. Inside a
// line it is the space between two words. The tabs between table cells follow
// either. The marks of a block quote that opens a table cell come after the
// cell's tab, and the list item marker comes last.
func (w *textWriter) flush() {
	quotes := min(w.quotes, maxPrefixDepth)

	switch {
	case w.out.Len() == 0 || w.breaks > 0:
		if w.out.Len() > 0 {
			for range w.breaks {
				w.out.WriteByte('\n')
			}
		}

		// lineStart is the number of quote marks that open the line.
		lineStart := quotes
		if w.cellStart {
			lineStart = min(w.cellQuotes, quotes)
		}

		w.lineQuotes = 0
		w.writeQuotes(lineStart)
	case w.tabs == 0 && w.space:
		w.out.WriteByte(' ')
	default:
	}

	for range w.tabs {
		w.out.WriteByte('\t')
	}

	w.writeQuotes(quotes)
	w.writeMarker()

	w.breaks = 0
	w.tabs = 0
	w.space = false
	w.cellStart = false
	w.rowHasText = w.rowHasCell
}

// item starts a list item on a line that opens with the item's marker.
func (w *textWriter) item() {
	w.markerDepth = len(w.lists)

	if len(w.lists) == 0 || !w.lists[len(w.lists)-1].ordered {
		w.marker = dashMarker

		return
	}

	list := &w.lists[len(w.lists)-1]
	w.marker = numberMarker
	w.markerNumber = list.next

	// The numbers stop at the largest one instead of starting over below zero.
	if list.next < math.MaxInt {
		list.next++
	}
}

// listBreak asks for the line breaks around a list.
//
// A list inside another list starts on the next line. Any other list leaves a
// blank line.
func (w *textWriter) listBreak() {
	if len(w.lists) > 0 {
		w.block(lineBreak)

		return
	}

	w.block(blankLine)
}

// openLink starts a link, ending a link that is still open.
//
// A target inside the page is not kept, because it leads nowhere outside the
// page. A kept target loses its tabs and line breaks, as a URL does when a
// browser reads it.
//
// Parameters:
//   - href: the link's target.
func (w *textWriter) openLink(href []byte) {
	w.closeLink()

	w.linkStart = noLinkText

	target := bytes.TrimSpace(href)
	if bytes.HasPrefix(target, []byte{'#'}) {
		return
	}

	for {
		end := bytes.IndexAny(target, "\t\n\r")
		if end < 0 {
			w.href = append(w.href, target...)

			return
		}

		w.href = append(w.href, target[:end]...)
		target = target[end+1:]
	}
}

// openList starts a list.
//
// Parameters:
//   - list: the list.
func (w *textWriter) openList(list htmlList) {
	w.listBreak()
	w.lists = append(w.lists, list)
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
	w.block(blockBreaks(name))

	switch string(name) {
	case "br":
		// Line breaks add up. Two of them leave a blank line.
		w.breaks++
	case "blockquote":
		w.quotes++
	case "pre":
		w.preformatted++
	case "ul":
		w.openList(htmlList{next: 0, ordered: false})
	case "ol":
		w.openList(htmlList{next: listStart(reader.attribute("start")), ordered: true})
	case "li":
		w.item()
	case "tr":
		w.endRow()
	case "td", "th":
		w.cell()
	case "a":
		w.openLink(reader.attribute("href"))
	case "img":
		w.text(reader.attribute("alt"))
	default:
	}
}

// text writes text, collapsing each run of whitespace into one space.
//
// Whitespace at the start or the end of a line is dropped.
//
// Parameters:
//   - text: the text, with its entities decoded.
func (w *textWriter) text(text []byte) {
	if w.preformatted > 0 {
		w.preText(text)

		return
	}

	// start is where the run being read starts, or -1 between runs. A run is
	// words with one space between them, which is written as it is.
	start := -1

	for index, char := range text {
		if !isSpace(char) {
			if start < 0 {
				start = index
			}

			continue
		}

		if char == ' ' && start >= 0 && index+1 < len(text) && !isSpace(text[index+1]) {
			continue
		}

		if start >= 0 {
			w.write(text[start:index])

			start = -1
		}

		w.space = true
	}

	if start >= 0 {
		w.write(text[start:])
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

// writeMarker writes the list item marker that is due.
//
// The marker is a dash, or the item's number in an ordered list. Each list
// around the item's own indents it by two spaces.
func (w *textWriter) writeMarker() {
	if w.marker == noMarker {
		return
	}

	for range min(max(w.markerDepth-1, 0), maxPrefixDepth-1) {
		w.out.WriteString("  ")
	}

	if w.marker == numberMarker {
		var digits [maxNumberLength]byte

		w.out.Write(strconv.AppendInt(digits[:0], int64(w.markerNumber), decimal))
		w.out.WriteString(". ")
	} else {
		w.out.WriteString("- ")
	}

	w.marker = noMarker
}

// writeQuotes writes quote marks until the current line has the given number.
//
// Parameters:
//   - count: the number of quote marks.
func (w *textWriter) writeQuotes(count int) {
	for ; w.lineQuotes < count; w.lineQuotes++ {
		w.out.WriteString("> ")
	}
}

// blockBreaks returns the line breaks around an element that takes lines of
// its own.
//
// A list is left out, because its breaks depend on its nesting.
//
// Parameters:
//   - name: the lower-cased tag name.
//
// Returns:
//   - int: 2 for an element set apart by a blank line, 1 for an element on a
//     line of its own, or 0 for any other element.
func blockBreaks(name []byte) int {
	switch string(name) {
	case "p", "h1", "h2", "h3", "h4", "h5", "h6", "blockquote", "pre", "table", "hr", "dl":
		return blankLine
	case "div", "li", "tr", "dt", "dd", "section", "article", "header", "footer", "nav", "aside",
		"main", "figure", "figcaption", "details", "summary", "caption", "address", "form", "fieldset":
		return lineBreak
	default:
		return 0
	}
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
		href:         nil,
		lists:        nil,
		out:          strings.Builder{},
		breaks:       0,
		quotes:       0,
		tabs:         0,
		cellQuotes:   0,
		lineQuotes:   0,
		preformatted: 0,
		linkStart:    noLinkText,
		markerDepth:  0,
		markerNumber: 0,
		marker:       noMarker,
		rowHasCell:   false,
		rowHasText:   false,
		cellStart:    false,
		space:        false,
	}

	// One allocation holds the text, which is seldom longer than its HTML.
	writer.out.Grow(len(body))

	// HTML without a tag is one run of text, which needs no tokenizer.
	if strings.IndexByte(body, '<') < 0 {
		writer.text([]byte(nethtml.UnescapeString(body)))

		return writer.out.String()
	}

	reader := htmlReader{
		tokenizer:     nethtml.NewTokenizer(strings.NewReader(body)),
		templates:     0,
		name:          [maxTagName]byte{},
		afterPreStart: false,
		hiddenText:    false,
	}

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
			writer.closeLink()

			return writer.out.String()
		default:
		}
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

// listStart returns the number of an ordered list's first item.
//
// Parameters:
//   - start: the value of the list's start attribute, or nil.
//
// Returns:
//   - int: the number, or 1 when the value is no number.
func listStart(start []byte) int {
	number, err := strconv.Atoi(string(start))
	if err != nil {
		return 1
	}

	return number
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

package format

import (
	"bytes"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/v2/renderer/html"
	"github.com/yuin/goldmark/v2/util"

	nethtml "golang.org/x/net/html"
)

// markKind is the kind of inline element that Markdown marks around its text.
type markKind uint8

// inlineMark is an open inline element that Markdown marks around its text.
type inlineMark struct {
	// nested is the number of elements of the mark's kind open inside it,
	// which write no marks of their own.
	nested int
	// kind is the kind of element.
	kind markKind
	// written reports whether the current line has written the mark's
	// opening.
	written bool
}

// markdownWriter builds the CommonMark text of an HTML document from its
// tokens.
//
// Text is escaped, so it reads back as written. Marks are written only around
// text. They end with each line, and strong and emphasis marks open again on
// the next one.
type markdownWriter struct { // betteralign:ignore // The embedded layout comes first, as embeddedstructfieldcheck requires.
	// lineLayout lays out the document's lines.
	lineLayout

	// marks holds the open strong, emphasis, and link elements, the
	// outermost first.
	marks []inlineMark
	// ended holds the marks that ended, the first to close first. Their
	// closings wait for what follows, so a mark that ends where a mark of its
	// kind starts again joins the two.
	ended []markKind
	// target is the target of the open link, or of the link whose closing
	// waits.
	target []byte
	// source is the source of the image being written.
	source []byte
	// code is the text of the code span that waits to be written, empty
	// until it holds text.
	code []byte
	// pre is the text of the open pre element.
	pre []byte
	// tail is the whitespace beyond ASCII that ended the last text inside
	// open marks. It waits until their closings are written, because a mark next
	// to whitespace marks nothing.
	tail []byte
	// endedList is the list that ended last, while no content has followed
	// it.
	endedList htmlList
	// codeDepth is the number of open code elements.
	codeDepth int
	// preformatted is the number of open pre elements.
	preformatted int
	// heading is the level of the heading whose marker waits for its text.
	heading int
	// lineDigits is the number of digits that the current line's text starts
	// with.
	lineDigits int
	// textDepth is the number of containers that the last line of text
	// started inside, or 0 after a code block.
	textDepth int
	// lineStart reports whether the current line holds no text yet.
	lineStart bool
	// headingLine reports whether the current line is a heading.
	headingLine bool
	// listEnded reports whether a list ended with no content after it.
	listEnded bool
}

// The kinds of inline mark.
const (
	// strongMark is strong importance, marked with "**".
	strongMark markKind = iota
	// emphasisMark is emphasis, marked with "*".
	emphasisMark
	// linkMark is a link, marked with "[" and "](target)".
	linkMark
)

// Limits of the conversion from HTML to Markdown.
const (
	// minFence is the length of the shortest fence of a fenced code block.
	minFence = 3
	// maxListNumber is the largest number that CommonMark reads as a list
	// item's marker.
	maxListNumber = 999_999_999
	// numberMarkerSuffix is the width of the ". " after an item's number.
	numberMarkerSuffix = 2
)

// Tables of the characters that can need a backslash.
var (
	// markdownSyntax marks the characters of text that can need a backslash
	// inside a line, which [markdownWriter.needsEscape] decides. Any other
	// character needs one only where it starts a line.
	markdownSyntax = [256]bool{
		'\\': true, '`': true, '*': true, '[': true, ']': true, '<': true, '#': true, '_': true, '&': true, '!': true,
	}
	// destinationSyntax marks the characters of a link destination that can
	// need a backslash. An ampersand needs one only before an entity.
	destinationSyntax = [256]bool{'\\': true, '<': true, '>': true, '(': true, ')': true, '&': true}
)

// beginContent writes what is due before text, but the openings of the open
// marks.
//
// That is the code span that ended, the closings of the marks that ended, the
// whitespace that waits after them, the line's prefixes, and a heading's
// marker on a new line.
func (w *markdownWriter) beginContent() {
	w.endCode()

	w.listEnded = false

	newLine := w.newLine()

	if !newLine && !w.space && w.tabs == 0 {
		w.joinEnded()
	}

	w.writeEnded()

	if newLine {
		w.closeWritten()

		// A tab would indent the line's text.
		w.tabs = 0

		// Text on the line after a list item would continue the item's
		// paragraph. A blank line ends the item, unless the line starts
		// another item.
		if top := len(w.containers) - 1; w.breaks == lineBreak && top+1 < w.textDepth &&
			(top < 0 || w.containers[top].kind == quoteContainer || w.containers[top].started) {
			w.breaks = blankLine
		}

		// In CommonMark, a list item numbered other than 1 cannot interrupt a
		// paragraph. Directly after a paragraph in the same container, it
		// would read as more of the paragraph's text. A blank line ends the
		// paragraph first.
		if next := w.lineDepth; w.breaks == lineBreak && next == w.textDepth && next < len(w.containers) &&
			w.containers[next].kind == numberItem && w.containers[next].number != 1 {
			w.breaks = blankLine
		}
	}

	w.writeTail()
	w.writeBlankLines()
	w.flush()

	if newLine {
		w.textDepth = len(w.containers)
		w.lineStart = true
		w.lineDigits = 0
		w.headingLine = false

		// A heading in a table row would take the whole row.
		if w.heading > 0 && !w.rowHasCell {
			writeRepeated(&w.out, '#', w.heading)
			w.out.WriteByte(' ')

			w.headingLine = true
			w.heading = 0
		}
	}
}

// closeLink ends the open link.
//
// A link without text shows its target.
func (w *markdownWriter) closeLink() {
	index := w.markIndex(linkMark)
	if index < 0 {
		return
	}

	if !w.marks[index].written {
		w.writeText(w.target)
	}

	w.endMarks(index)
}

// closeMark ends an open strong or emphasis element.
//
// Parameters:
//   - kind: the kind of element.
func (w *markdownWriter) closeMark(kind markKind) {
	index := w.markIndex(kind)

	switch {
	case index < 0:
	case w.marks[index].nested > 0:
		w.marks[index].nested--
	default:
		w.endMarks(index)
	}
}

// closeWritten writes the closings of the open marks that the current line
// has opened.
//
// Strong and emphasis marks open again on the next line. A link ends, so its
// target is written once.
func (w *markdownWriter) closeWritten() {
	link := w.markIndex(linkMark)

	for index, mark := range slices.Backward(w.marks) {
		if mark.written {
			w.writeClosing(mark.kind)
			w.marks[index].written = false
		} else if index == link {
			link = -1
		}
	}

	if link >= 0 {
		w.marks = slices.Delete(w.marks, link, link+1)
	}
}

// codeText adds text to the open code span.
//
// Parameters:
//   - run: words with one space between them.
func (w *markdownWriter) codeText(run []byte) {
	if len(w.code) == 0 {
		w.startContent()
	} else if w.space {
		w.code = append(w.code, ' ')
	}

	w.space = false
	w.code = append(w.code, run...)
}

// endCode writes the code span that waits to be written, if it holds text.
//
// Its fence of backticks is longer than any run of backticks in its text. A
// space pads text that starts or ends with a backtick.
func (w *markdownWriter) endCode() {
	if len(w.code) == 0 {
		return
	}

	w.lineStart = false

	fence := longestRun(w.code, '`') + 1
	pad := w.code[0] == '`' || w.code[len(w.code)-1] == '`'

	writeRepeated(&w.out, '`', fence)

	if pad {
		w.out.WriteByte(' ')
	}

	w.out.Write(w.code)

	if pad {
		w.out.WriteByte(' ')
	}

	writeRepeated(&w.out, '`', fence)

	w.code = w.code[:0]
}

// endMarks ends the open marks from an index on.
//
// The closings of the marks that the current line opened wait for what
// follows.
//
// Parameters:
//   - index: the index of the outermost mark that ends.
func (w *markdownWriter) endMarks(index int) {
	for _, mark := range slices.Backward(w.marks[index:]) {
		if mark.written {
			w.ended = append(w.ended, mark.kind)
		}
	}

	w.marks = w.marks[:index]
}

// endPre writes the text of the pre element that ended as a fenced code
// block, if it holds more than line breaks.
//
// Its fence of backticks is longer than any run of backticks in its text.
func (w *markdownWriter) endPre() {
	content := bytes.TrimRight(w.pre, "\n")
	if len(content) == 0 {
		w.pre = w.pre[:0]

		return
	}

	fence := max(minFence, longestRun(content, '`')+1)

	w.startBlock()
	writeRepeated(&w.out, '`', fence)

	for line := range bytes.SplitSeq(content, []byte{'\n'}) {
		w.breaks = lineBreak
		w.flush()
		w.out.Write(line)
	}

	w.breaks = lineBreak
	w.flush()
	writeRepeated(&w.out, '`', fence)

	w.pre = w.pre[:0]
	w.textDepth = 0
	w.listEnded = false

	// Text after the closing fence would leave the block open, so the next
	// cell of the row starts a line of its own.
	w.rowHasText = false
}

// endTag handles an end tag.
//
// Parameters:
//   - name: the lower-cased tag name.
func (w *markdownWriter) endTag(name []byte) {
	breaks := blockBreaks(name)

	switch {
	case w.preformatted > 0:
		if string(name) == preElement {
			w.preformatted--
		}

		if w.preformatted > 0 {
			w.preBreak(breaks)

			return
		}

		w.endPre()
	case !hasLayout(name, breaks):
		w.inlineEndTag(name)

		return
	default:
	}

	w.endCode()

	if headingLevel(name) > 0 {
		w.heading = 0
	}

	// A following list must stay apart from the last list that the Markdown
	// shows. A list that wrote nothing shows nothing, so it is not recorded.
	if (string(name) == "ul" || string(name) == "ol") && len(w.lists) > 0 &&
		w.out.Len() > w.lists[len(w.lists)-1].offset {
		w.endedList = w.lists[len(w.lists)-1]
		w.listEnded = true
	}

	w.endElement(name, breaks)
}

// finish ends the open elements and returns the Markdown.
//
// Returns:
//   - string: the Markdown.
func (w *markdownWriter) finish() string {
	w.endCode()

	if w.preformatted > 0 {
		w.endPre()
	}

	w.closeLink()
	w.writeEnded()
	w.closeWritten()
	w.writeTail()

	return w.out.String()
}

// image writes an image as an image link to its source.
//
// An image without a source that a link may use writes its alt text.
//
// Parameters:
//   - reader: the reader, at the image's tag.
func (w *markdownWriter) image(reader *htmlReader) {
	alt, src := reader.attributes("alt", "src")

	w.source = usableTarget(w.source, src)
	if len(w.source) == 0 {
		w.text(alt)

		return
	}

	// Whitespace around the alt text sets the image apart, as the text does.
	if len(alt) > 0 && isSpace(alt[0]) {
		w.space = true
	}

	w.startContent()
	w.lineStart = false
	w.out.WriteString("![")

	space := false

	for word := range bytes.FieldsFuncSeq(alt, isSpaceRune) {
		if space {
			w.out.WriteByte(' ')
		}

		w.writeEscaped(word)

		space = true
	}

	w.out.WriteByte(']')
	w.writeDestination(w.source)

	if len(alt) > 0 && isSpace(alt[len(alt)-1]) {
		w.space = true
	}
}

// inlineEndTag handles the end tag of an element without lines of its own.
//
// Parameters:
//   - name: the lower-cased tag name.
func (w *markdownWriter) inlineEndTag(name []byte) {
	// The code span is written once what follows it is known, because a code
	// element directly after it joins it. Two spans side by side would read
	// as one span holding the fences between them.
	if string(name) == "code" {
		w.codeDepth = max(w.codeDepth-1, 0)

		return
	}

	// A code span holds text only.
	if w.codeDepth > 0 {
		return
	}

	switch string(name) {
	case "a":
		w.closeLink()
	case "b", "strong":
		w.closeMark(strongMark)
	case "i", "em":
		w.closeMark(emphasisMark)
	default:
	}
}

// inlineStartTag handles the start tag of an element without lines of its
// own.
//
// Parameters:
//   - reader: the reader, at the tag.
//   - name: the lower-cased tag name.
func (w *markdownWriter) inlineStartTag(reader *htmlReader, name []byte) {
	if string(name) == "code" {
		// A code element joins the code span that ended directly before it.
		// Whitespace between them ends that span, and so does a mark that
		// closes or opens between them.
		if w.codeDepth == 0 && (w.space || len(w.tail) > 0 || len(w.ended) > 0 ||
			len(w.marks) > 0 && !w.marks[len(w.marks)-1].written) {
			w.endCode()
		}

		w.codeDepth++

		return
	}

	// A code span holds text only. An image in it adds its alt text.
	if w.codeDepth > 0 {
		if string(name) == "img" {
			w.text(reader.attribute("alt"))
		}

		return
	}

	// A mark that opens leaves the code span waiting, since it writes nothing
	// until text follows it.
	switch string(name) {
	case "a":
		w.openLink(reader.attribute("href"))
	case "img":
		w.image(reader)
	case "b", "strong":
		w.openMark(strongMark)
	case "i", "em":
		w.openMark(emphasisMark)
	default:
	}
}

// item starts a list item on a line that opens with the item's marker.
//
// The item's later lines are indented by the marker's width, so they stay
// inside the item.
func (w *markdownWriter) item() {
	item := w.openItem()
	item.hang = dashMarkerWidth

	if item.kind == numberItem {
		// CommonMark reads no list item from a number past nine digits, or
		// below zero. The lines after such a number are not indented.
		if item.number < 0 || item.number > maxListNumber {
			item.hang = 0

			return
		}

		var digits [maxNumberLength]byte

		item.hang = len(strconv.AppendInt(digits[:0], int64(item.number), decimal)) + numberMarkerSuffix
	}
}

// joinEnded joins the marks that ended to the marks of their kinds that
// start again directly after them.
func (w *markdownWriter) joinEnded() {
	first := 0
	for first < len(w.marks) && w.marks[first].written {
		first++
	}

	for len(w.ended) > 0 && first < len(w.marks) {
		last := w.ended[len(w.ended)-1]
		if last == linkMark || w.marks[first].kind != last {
			return
		}

		w.marks[first].written = true
		w.ended = w.ended[:len(w.ended)-1]
		first++
	}
}

// markIndex returns the index of the innermost open mark of a kind.
//
// Parameters:
//   - kind: the kind of mark.
//
// Returns:
//   - int: the index, or -1 when no mark of the kind is open.
func (w *markdownWriter) markIndex(kind markKind) int {
	for index, mark := range slices.Backward(w.marks) {
		if mark.kind == kind {
			return index
		}
	}

	return -1
}

// needsEscape reports whether a character of text needs a backslash before
// it, so it reads as text.
//
// It tracks the start of the current line, where the characters that open a
// block need one.
//
// Parameters:
//   - run: the text.
//   - index: the index of the character.
//
// Returns:
//   - bool: true for a character that Markdown would read as syntax.
func (w *markdownWriter) needsEscape(run []byte, index int) bool {
	char := run[index]

	if w.lineStart {
		switch {
		case w.lineDigits == 0 && strings.IndexByte("#>-+=~", char) >= 0:
			w.lineStart = false

			return true
		case char >= '0' && char <= '9':
			w.lineDigits++

			return false
		case w.lineDigits > 0 && (char == '.' || char == ')'):
			w.lineStart = false

			return true
		default:
			w.lineStart = false
		}
	}

	switch char {
	case '\\', '`', '*', '[', ']', '<':
		return true
	case '#':
		// A heading drops the run of number signs that ends its line.
		return w.headingLine
	case '_':
		// An underscore between two letters or digits marks nothing.
		before, beforeSize := utf8.DecodeLastRune(run[:index])
		after, afterSize := utf8.DecodeRune(run[index+1:])

		return !isWordRune(before, beforeSize) || !isWordRune(after, afterSize)
	case '&':
		// An ampersand starts an entity only before a letter, digit, or
		// number sign. The text that follows the run can start with one.
		return index+1 == len(run) || isEntityStart(run[index+1])
	case '!':
		// An exclamation mark before a link would make it an image.
		return index == len(run)-1
	default:
		return false
	}
}

// openLink starts a link, ending a link that is still open.
//
// A link whose target a link may not use, such as a script, keeps its text
// only.
//
// Parameters:
//   - href: the link's target.
func (w *markdownWriter) openLink(href []byte) {
	w.closeLink()

	// A link whose closing waits needs its target until the closing is
	// written, after the code span before it.
	if len(w.ended) > 0 {
		w.endCode()
		w.writeEnded()
	}

	w.target = usableTarget(w.target, href)
	if len(w.target) == 0 {
		return
	}

	w.marks = append(w.marks, inlineMark{nested: 0, kind: linkMark, written: false})
}

// openMark starts a strong or emphasis element.
//
// Parameters:
//   - kind: the kind of element.
func (w *markdownWriter) openMark(kind markKind) {
	if index := w.markIndex(kind); index >= 0 {
		w.marks[index].nested++

		return
	}

	w.marks = append(w.marks, inlineMark{nested: 0, kind: kind, written: false})
}

// openMarks writes the openings of the open marks that the current line has
// not opened.
func (w *markdownWriter) openMarks() {
	for index := range w.marks {
		if !w.marks[index].written {
			w.writeOpening(w.marks[index].kind)
			w.marks[index].written = true
		}
	}
}

// preBreak asks the text of the open pre element for line breaks after it.
//
// Requests do not add up, and a pre element's text starts with none.
//
// Parameters:
//   - breaks: the line breaks that the element takes, or 0 for none.
func (w *markdownWriter) preBreak(breaks int) {
	if breaks == 0 || len(w.pre) == 0 {
		return
	}

	// Only the line breaks that the request could be short of are counted.
	due := 0
	for due < breaks && due < len(w.pre) && w.pre[len(w.pre)-1-due] == '\n' {
		due++
	}

	for ; due < breaks; due++ {
		w.pre = append(w.pre, '\n')
	}
}

// preStartTag handles a start tag inside a pre element.
//
// Parameters:
//   - reader: the reader, at the tag.
//   - name: the lower-cased tag name.
//   - breaks: the line breaks that the element takes.
func (w *markdownWriter) preStartTag(reader *htmlReader, name []byte, breaks int) {
	switch string(name) {
	case preElement:
		w.preformatted++
	case "br":
		w.pre = append(w.pre, '\n')
	case "img":
		w.text(reader.attribute("alt"))
	default:
	}

	w.preBreak(breaks)
}

// startBlock starts a line for a block that its own lines make up.
//
// The marks that the line before it opened are closed.
func (w *markdownWriter) startBlock() {
	w.writeEnded()
	w.closeWritten()
	w.writeTail()

	w.breaks = max(w.breaks, lineBreak)

	// A tab would indent the line's text.
	w.tabs = 0

	w.writeBlankLines()
	w.flush()

	w.lineStart = false
}

// startContent writes what is due before content, the openings of the open
// marks last.
func (w *markdownWriter) startContent() {
	w.beginContent()
	w.openMarks()
}

// startTag handles a start tag.
//
// Parameters:
//   - reader: the reader, at the tag.
//   - name: the lower-cased tag name.
func (w *markdownWriter) startTag(reader *htmlReader, name []byte) {
	breaks := blockBreaks(name)

	switch {
	case w.preformatted > 0:
		w.preStartTag(reader, name, breaks)

		return
	case !hasLayout(name, breaks):
		w.inlineStartTag(reader, name)

		return
	default:
	}

	// A code span ends with its line.
	w.endCode()
	w.startElement(reader, name, breaks)

	switch string(name) {
	case preElement:
		w.preformatted++
	case "li":
		w.item()
	case "ul", "ol":
		// CommonMark reads a list directly after a list of its kind as one
		// list, unless their markers differ.
		list := &w.lists[len(w.lists)-1]
		if w.listEnded && w.endedList.depth == list.depth && w.endedList.ordered == list.ordered {
			list.alternate = !w.endedList.alternate
		}
	default:
		if level := headingLevel(name); level > 0 {
			w.heading = level
		}
	}
}

// text writes text, collapsing each run of whitespace into one space.
//
// Whitespace at the start or the end of a line is dropped. The text of a pre
// element keeps its layout.
//
// Parameters:
//   - text: the text, with its entities decoded.
func (w *markdownWriter) text(text []byte) {
	switch {
	case w.preformatted > 0:
		w.pre = append(w.pre, text...)
	case w.codeDepth > 0:
		for run, rest := w.nextRun(text); run != nil; run, rest = w.nextRun(rest) {
			w.codeText(run)
		}
	default:
		for run, rest := w.nextRun(text); run != nil; run, rest = w.nextRun(rest) {
			w.writeText(run)
		}
	}
}

// writeClosing writes the closing of a mark.
//
// Parameters:
//   - kind: the kind of mark.
func (w *markdownWriter) writeClosing(kind markKind) {
	switch kind {
	case strongMark:
		w.out.WriteString("**")
	case emphasisMark:
		w.out.WriteByte('*')
	case linkMark:
		w.out.WriteByte(']')
		w.writeDestination(w.target)
	default:
	}
}

// writeDestination writes a link's destination in parentheses.
//
// A destination that holds whitespace or a control character goes in angle
// brackets. A backslash escapes the characters that would end it, and an
// ampersand that would start an entity.
//
// Parameters:
//   - target: the destination.
func (w *markdownWriter) writeDestination(target []byte) {
	pointed := false

	for _, char := range target {
		if char <= ' ' || char == utf8.RuneSelf-1 {
			pointed = true

			break
		}
	}

	w.out.WriteByte('(')

	if pointed {
		w.out.WriteByte('<')
	}

	start := 0

	for index, char := range target {
		if !destinationSyntax[char] || char == '&' && (index+1 == len(target) || !isEntityStart(target[index+1])) {
			continue
		}

		w.out.Write(target[start:index])
		w.out.WriteByte('\\')

		start = index
	}

	w.out.Write(target[start:])

	if pointed {
		w.out.WriteByte('>')
	}

	w.out.WriteByte(')')
}

// writeEnded writes the closings of the marks that ended.
func (w *markdownWriter) writeEnded() {
	for _, kind := range w.ended {
		w.writeClosing(kind)
	}

	w.ended = w.ended[:0]
}

// writeEscaped writes text with a backslash before each character that
// Markdown would read as syntax.
//
// Parameters:
//   - run: the text.
func (w *markdownWriter) writeEscaped(run []byte) {
	start := 0

	for index, char := range run {
		if !w.lineStart && !markdownSyntax[char] || !w.needsEscape(run, index) {
			continue
		}

		w.out.Write(run[start:index])
		w.out.WriteByte('\\')

		start = index
	}

	w.out.Write(run[start:])
}

// writeOpening writes the opening of a mark.
//
// Parameters:
//   - kind: the kind of mark.
func (w *markdownWriter) writeOpening(kind markKind) {
	switch kind {
	case strongMark:
		w.out.WriteString("**")
	case emphasisMark:
		w.out.WriteByte('*')
	case linkMark:
		w.out.WriteByte('[')
	default:
	}
}

// writeTail writes the whitespace that waits after the closings of marks.
func (w *markdownWriter) writeTail() {
	w.out.Write(w.tail)
	w.tail = w.tail[:0]
}

// writeText writes text that holds no line break, after what is due before
// it.
//
// Inside strong or emphasis elements, whitespace beyond ASCII at either end of
// the text stays outside the marks. At the start it goes before their
// openings. At the end it goes after their closings.
//
// Parameters:
//   - run: the text.
func (w *markdownWriter) writeText(run []byte) {
	if !slices.ContainsFunc(w.marks, isFlanked) {
		w.startContent()
		w.writeEscaped(run)

		return
	}

	body := bytes.TrimLeftFunc(run, isMarkSpace)

	// Whitespace alone inside marks that the line has opened waits, with the
	// space before it, until it is clear whether the marks close next.
	if len(body) == 0 && len(w.marks) > 0 && w.marks[0].written && w.breaks == 0 && w.tabs == 0 {
		if w.space {
			w.tail = append(w.tail, ' ')
			w.space = false
		}

		w.tail = append(w.tail, run...)

		return
	}

	w.beginContent()
	w.writeEscaped(run[:len(run)-len(body)])

	if len(body) == 0 {
		return
	}

	trimmed := bytes.TrimRightFunc(body, isMarkSpace)

	w.openMarks()
	w.writeEscaped(trimmed)

	w.tail = append(w.tail, body[len(trimmed):]...)
}

// hasScheme reports whether a link's target starts with a URL scheme.
//
// Parameters:
//   - target: the target.
//
// Returns:
//   - bool: true for a target that starts with a letter, then any letters,
//     digits, plus signs, hyphens, or periods, then a colon (RFC 3986,
//     section 3.1).
func hasScheme(target []byte) bool {
	for index, char := range target {
		switch {
		case char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z':
		case index > 0 && (char >= '0' && char <= '9' || char == '+' || char == '-' || char == '.'):
		case index > 0 && char == ':':
			return true
		default:
			return false
		}
	}

	return false
}

// headingLevel returns the level of a heading element.
//
// Parameters:
//   - name: the lower-cased tag name.
//
// Returns:
//   - int: the level from 1 to 6, or 0 for any other element.
func headingLevel(name []byte) int {
	if len(name) == len("h1") && name[0] == 'h' && name[1] >= '1' && name[1] <= '6' {
		return int(name[1] - '0')
	}

	return 0
}

// htmlToMarkdown converts HTML to the Markdown that [ConvertFormat]
// describes.
//
// Parameters:
//   - body: the HTML text.
//
// Returns:
//   - string: the Markdown.
func htmlToMarkdown(body string) string {
	writer := markdownWriter{
		lineLayout:   newLineLayout(),
		marks:        nil,
		ended:        nil,
		target:       nil,
		source:       nil,
		code:         nil,
		pre:          nil,
		tail:         nil,
		endedList:    htmlList{next: 0, depth: 0, items: 0, offset: 0, ordered: false, alternate: false},
		codeDepth:    0,
		preformatted: 0,
		heading:      0,
		lineDigits:   0,
		textDepth:    0,
		lineStart:    false,
		headingLine:  false,
		listEnded:    false,
	}

	// One allocation holds the Markdown of HTML that needs few escapes.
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

// isEntityStart reports whether a character after an ampersand can start an
// entity or a character reference.
//
// Parameters:
//   - char: the character.
//
// Returns:
//   - bool: true for an ASCII letter, a digit, or a number sign.
func isEntityStart(char byte) bool {
	return char == '#' || util.IsAlphaNumeric(char)
}

// isFlanked reports whether a mark is one that CommonMark reads only with text
// beside it.
//
// Parameters:
//   - mark: the mark.
//
// Returns:
//   - bool: true for a strong or emphasis mark.
func isFlanked(mark inlineMark) bool {
	return mark.kind != linkMark
}

// isMarkSpace reports whether CommonMark counts a character that text can
// hold as whitespace next to a mark.
//
// Of ASCII whitespace, text holds only the space between two words, because
// HTML collapses the rest. Beyond ASCII, a mark sees what goldmark's
// [util.IsSpaceRune] reports.
//
// Parameters:
//   - char: the character.
//
// Returns:
//   - bool: true for a space or for whitespace beyond ASCII.
func isMarkSpace(char rune) bool {
	return char == ' ' || char >= utf8.RuneSelf && util.IsSpaceRune(char)
}

// isWordRune reports whether a character is one that goldmark counts as
// neither whitespace nor punctuation next to a delimiter.
//
// Parameters:
//   - char: the character.
//   - size: the character's length in bytes, or 0 for none.
//
// Returns:
//   - bool: true for a valid character that is not whitespace, punctuation,
//     or a symbol.
func isWordRune(char rune, size int) bool {
	return size > 0 && char != utf8.RuneError && !util.IsSpaceRune(char) && !util.IsPunctRune(char)
}

// longestRun returns the length of the longest run of a character in text.
//
// Parameters:
//   - text: the text.
//   - char: the character.
//
// Returns:
//   - int: the length, or 0 when the text does not hold the character.
func longestRun(text []byte, char byte) int {
	longest, run := 0, 0

	for _, next := range text {
		if next != char {
			run = 0

			continue
		}

		run++
		longest = max(longest, run)
	}

	return longest
}

// usableTarget returns a link's target as the text conversion reads it, if a
// link may use it.
//
// A target without a scheme is relative. It is left out because the
// Markdown carries no address to resolve it against.
//
// Parameters:
//   - buffer: the memory to reuse.
//   - href: the value of the link's href or the image's src attribute.
//
// Returns:
//   - []byte: the target, or empty for a relative target, such as one inside
//     the page, or for one that goldmark counts as dangerous, such as a
//     script.
func usableTarget(buffer, href []byte) []byte {
	target := appendLinkTarget(buffer[:0], href)
	if !hasScheme(target) || html.IsDangerousURL(util.BytesToReadOnlyString(target)) {
		return target[:0]
	}

	return target
}

package format

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

// containerKind is the kind of container that a line can be inside.
type containerKind uint8

// container is a block quote or a list item that lines are written inside.
//
// Each line inside it starts with the container's prefix. A block quote's
// prefix is a quote mark. A list item's first line starts with its marker,
// and its later lines with its hang.
type container struct {
	// number is the number of a numbered list item.
	number int
	// indent is the number of spaces before a list item's marker.
	indent int
	// hang is the number of spaces that start a list item's later lines.
	hang int
	// kind is the kind of container.
	kind containerKind
	// started reports whether a line has started with the list item's marker.
	started bool
	// alternate reports whether the list item's marker is "* " or a number
	// and ") ", in place of "- " or a number and ". ".
	alternate bool
}

// htmlList is a list that the HTML being read has open.
type htmlList struct {
	// next is the number of the next item of an ordered list.
	next int
	// depth is the number of containers that were open when the list opened.
	depth int
	// items is the number of list items that were open when the list opened.
	items int
	// offset is the length of the document when the list opened.
	offset int
	// ordered reports whether the items are numbered.
	ordered bool
	// alternate reports whether the items take the alternate marker.
	alternate bool
}

// lineLayout lays out the lines of a document built from HTML.
//
// It writes a line break only once text follows it. The document therefore
// never starts or ends with one. Each line starts with the prefixes of the
// block quotes and list items that it is inside.
type lineLayout struct {
	// containers holds the open block quotes and list items, the innermost
	// last.
	containers []container
	// lists holds the open lists, the innermost last.
	lists []htmlList
	// out is the document written so far.
	out strings.Builder
	// breaks is the number of line breaks to write before the next text.
	breaks int
	// tabs is the number of tabs to write before the next text of the row.
	tabs int
	// cellDepth is the number of containers that were open when the open
	// table cell started.
	cellDepth int
	// lineDepth is the number of containers whose prefix the current line
	// has written.
	lineDepth int
	// items is the number of open list items.
	items int
	// quotes is the number of open block quotes.
	quotes int
	// rowHasCell reports whether the open table row has started a cell.
	rowHasCell bool
	// rowHasText reports whether a cell of the open table row holds text.
	rowHasText bool
	// cellStart reports whether the open table cell holds no text yet.
	cellStart bool
	// space reports whether whitespace followed the last text.
	space bool
}

// The kinds of container.
const (
	// quoteContainer is a block quote, whose lines start with "> ".
	quoteContainer containerKind = iota
	// dashItem is a list item whose marker is a dash.
	dashItem
	// numberItem is a list item whose marker is its number.
	numberItem
)

// Limits and line breaks of the layout.
const (
	// lineBreak ends the line.
	lineBreak = 1
	// blankLine ends the line and leaves the next one empty.
	blankLine = 2
	// maxPrefixDepth is the number of containers whose prefixes a line
	// writes. Deeper containers add no more to the line, apart from the
	// marker of the innermost list item. That keeps the length of the
	// document in proportion to the HTML.
	maxPrefixDepth = 8
	// maxNumberLength is the length of the longest item number in decimal.
	maxNumberLength = 20
	// decimal is the base that item numbers are written in.
	decimal = 10
	// dashMarkerWidth is the width of the marker "- ".
	dashMarkerWidth = 2
)

// block asks for line breaks before the next text.
//
// Requests do not add up. Nested blocks therefore leave one blank line at
// most. A request is dropped while the open table cell holds no text, because
// the blocks that open a cell do not break its row.
//
// Parameters:
//   - breaks: the line breaks that the element takes, or 0 for none.
func (l *lineLayout) block(breaks int) {
	if l.cellStart {
		return
	}

	l.breaks = max(l.breaks, breaks)
}

// cell starts a table cell, separated from the cell before it by a tab that
// is written once text follows it.
//
// A cell stays on its row's line. The line breaks that the blocks of the cell
// before it left due are dropped, once the row has text.
func (l *lineLayout) cell() {
	if l.rowHasCell {
		l.tabs++

		if l.rowHasText {
			l.breaks = 0
		}
	}

	l.rowHasCell = true
	l.cellStart = true
	l.cellDepth = len(l.containers)
}

// closeItem ends the innermost list item of the innermost list, with the
// containers inside it.
//
// An item that holds no text leaves no marker.
func (l *lineLayout) closeItem() {
	floor, items := 0, 0

	if len(l.lists) > 0 {
		list := l.lists[len(l.lists)-1]
		floor, items = list.depth, list.items
	}

	// Without an item above the innermost list there is nothing to close. The
	// count saves a stray end tag from searching the containers.
	if l.items <= items {
		return
	}

	for index := len(l.containers) - 1; index >= floor; index-- {
		if l.containers[index].kind != quoteContainer {
			l.truncate(index)

			return
		}
	}
}

// closeList ends the innermost list, with its items.
//
// A marker that waits for the text of one of the list's items is dropped. A
// marker of an item around the list stays.
func (l *lineLayout) closeList() {
	if len(l.lists) > 0 {
		list := l.lists[len(l.lists)-1]
		l.truncate(list.depth)
		l.lists = l.lists[:len(l.lists)-1]
	}

	l.listBreak()
}

// closeQuote ends the innermost block quote, with the containers inside it.
func (l *lineLayout) closeQuote() {
	// The count saves a stray end tag from searching the containers.
	if l.quotes == 0 {
		return
	}

	for index, open := range slices.Backward(l.containers) {
		if open.kind == quoteContainer {
			l.truncate(index)

			return
		}
	}
}

// endElement handles the end tag of an element that the layout lays out.
//
// Parameters:
//   - name: the lower-cased tag name.
//   - breaks: the line breaks that the element takes.
func (l *lineLayout) endElement(name []byte, breaks int) {
	switch string(name) {
	case blockquoteElement:
		l.closeQuote()
	case "ul", "ol":
		l.closeList()
	case "li":
		l.closeItem()
	case "tr", "table":
		l.endRow()
	default:
	}

	// The row ends before the element's own line breaks are asked for.
	l.block(breaks)
}

// endRow ends the open table row.
//
// The tabs of the row's empty last cells are dropped. A row with text ends its
// line once, whatever line breaks the blocks in its cells left due.
func (l *lineLayout) endRow() {
	if l.rowHasText {
		l.breaks = lineBreak
	}

	l.tabs = 0
	l.rowHasCell = false
	l.rowHasText = false
	l.cellStart = false
}

// flush writes what is due before text.
//
// On a new line that is the line breaks and the line's prefixes. Inside a
// line it is the space between two words. The tabs between table cells follow
// either. The prefixes of the containers that open a table cell come after
// the cell's tab.
func (l *lineLayout) flush() {
	switch {
	case l.newLine():
		if l.out.Len() > 0 {
			for range l.breaks {
				l.out.WriteByte('\n')
			}
		}

		// lineStart is the number of containers whose prefixes open the line.
		lineStart := len(l.containers)
		if l.cellStart {
			lineStart = min(l.cellDepth, lineStart)
		}

		l.lineDepth = 0
		l.writePrefixes(lineStart)
	case l.tabs == 0 && l.space:
		l.out.WriteByte(' ')
	default:
	}

	for range l.tabs {
		l.out.WriteByte('\t')
	}

	if l.lineDepth < len(l.containers) {
		l.writePrefixes(len(l.containers))
	}

	l.breaks = 0
	l.tabs = 0
	l.space = false
	l.cellStart = false
	l.rowHasText = l.rowHasCell
}

// listBreak asks for the line breaks around a list.
//
// A list inside another list starts on the next line. Any other list leaves a
// blank line.
func (l *lineLayout) listBreak() {
	if len(l.lists) > 0 {
		l.block(lineBreak)

		return
	}

	l.block(blankLine)
}

// newLine reports whether the next text starts a line.
//
// Returns:
//   - bool: true at the start of the document or after a line break.
func (l *lineLayout) newLine() bool {
	return l.out.Len() == 0 || l.breaks > 0
}

// nextRun returns the first run of words in text, a run holding words with
// one space between them.
//
// Whitespace before the run, or at the end of the text, is left out. It sets
// the layout's space, so the next text after it starts with one space.
//
// Parameters:
//   - text: the text, with its entities decoded.
//
// Returns:
//   - run: the run, or nil when the text holds no more words.
//   - rest: the text after the run.
//
//nolint:nonamedreturns // Same-type returns need names.
func (l *lineLayout) nextRun(text []byte) (run, rest []byte) {
	// start is where the run starts, or -1 before it.
	start := -1

	for index, char := range text {
		switch {
		case !isSpace(char):
			if start < 0 {
				start = index
			}
		case start < 0:
			l.space = true
		case char == ' ' && index+1 < len(text) && !isSpace(text[index+1]):
		default:
			return text[start:index], text[index:]
		}
	}

	if start < 0 {
		return nil, nil
	}

	return text[start:], nil
}

// openItem starts a list item, ending the item of the same list before it.
//
// An item of an ordered list takes the list's next number. Any other item
// takes a dash.
//
// Returns:
//   - *container: the item, which the writer gives its indent and hang. It is
//     valid until the next container opens.
func (l *lineLayout) openItem() *container {
	floor := 0
	if len(l.lists) > 0 {
		floor = l.lists[len(l.lists)-1].depth
	}

	// An item directly inside the item before it ends that item.
	if top := len(l.containers) - 1; top >= floor && l.containers[top].kind != quoteContainer {
		l.truncate(top)
	}

	item := container{number: 0, indent: 0, hang: 0, kind: dashItem, started: false, alternate: false}

	if len(l.lists) > 0 {
		item.alternate = l.lists[len(l.lists)-1].alternate
	}

	if len(l.lists) > 0 && l.lists[len(l.lists)-1].ordered {
		list := &l.lists[len(l.lists)-1]
		item.kind = numberItem
		item.number = list.next

		// The numbers stop at the largest one instead of starting over below
		// zero.
		if list.next < math.MaxInt {
			list.next++
		}
	}

	l.items++
	l.containers = append(l.containers, item)

	return &l.containers[len(l.containers)-1]
}

// openList starts a list inside the open containers.
//
// Parameters:
//   - list: the list, whose depth, items, and offset this sets.
func (l *lineLayout) openList(list htmlList) {
	l.listBreak()

	list.depth = len(l.containers)
	list.items = l.items
	list.offset = l.out.Len()
	l.lists = append(l.lists, list)
}

// openQuote starts a block quote.
func (l *lineLayout) openQuote() {
	l.quotes++
	l.containers = append(l.containers, container{number: 0, indent: 0, hang: 0, kind: quoteContainer, started: false, alternate: false})
}

// startElement handles the start tag of an element that the layout lays out:
// a block, a line break, a block quote, a list, a table row, or a table cell.
//
// A list item is left to the writer, which sets its marker's indent and hang.
//
// Parameters:
//   - reader: the reader, at the tag.
//   - name: the lower-cased tag name.
//   - breaks: the line breaks that the element takes.
func (l *lineLayout) startElement(reader *htmlReader, name []byte, breaks int) {
	l.block(breaks)

	switch string(name) {
	case "br":
		// Line breaks add up. Two of them leave a blank line.
		l.breaks++
	case blockquoteElement:
		l.openQuote()
	case "ul":
		l.openList(htmlList{next: 0, depth: 0, items: 0, offset: 0, ordered: false, alternate: false})
	case "ol":
		l.openList(htmlList{
			next:      listStart(reader.attribute("start")),
			depth:     0,
			items:     0,
			offset:    0,
			ordered:   true,
			alternate: false,
		})
	case "tr":
		l.endRow()
	case "td", "th":
		l.cell()
	default:
	}
}

// truncate ends the containers past a depth, with the lists inside them.
//
// Parameters:
//   - depth: the number of containers that stay open.
func (l *lineLayout) truncate(depth int) {
	for _, closed := range l.containers[depth:] {
		if closed.kind == quoteContainer {
			l.quotes--
		} else {
			l.items--
		}
	}

	l.containers = l.containers[:depth]

	for len(l.lists) > 0 && l.lists[len(l.lists)-1].depth > depth {
		l.lists = l.lists[:len(l.lists)-1]
	}

	l.lineDepth = min(l.lineDepth, depth)
	l.cellDepth = min(l.cellDepth, depth)
}

// writeBlankLines writes the line breaks that leave blank lines before the
// next line.
//
// A blank line inside a block quote keeps the quote's marks, with the
// indents of the list items around them, so the quote goes on past it. It
// ends with its last quote mark. A quote that opens after the blank line
// first shows on the next line. That keeps it apart from a quote that closed
// before the blank line. One line break stays due.
func (l *lineLayout) writeBlankLines() {
	if l.breaks <= lineBreak || l.out.Len() == 0 {
		return
	}

	// last is the number of containers up to the innermost quote that a
	// blank line shows. A blank line shows only the containers that the line
	// before it showed and that are still open.
	last := 0

	for index, open := range l.containers[:min(len(l.containers), l.lineDepth, maxPrefixDepth)] {
		if open.kind != quoteContainer && !open.started {
			break
		}

		if open.kind == quoteContainer {
			last = index + 1
		}
	}

	for ; l.breaks > lineBreak; l.breaks-- {
		l.out.WriteByte('\n')

		for index, open := range l.containers[:last] {
			if open.kind != quoteContainer {
				writeRepeated(&l.out, ' ', open.hang)

				continue
			}

			l.out.WriteByte('>')

			if index+1 < last {
				l.out.WriteByte(' ')
			}
		}
	}
}

// writePrefix writes the prefix of a container.
//
// Parameters:
//   - open: the container.
func (l *lineLayout) writePrefix(open *container) {
	switch {
	case open.kind == quoteContainer:
		l.out.WriteString("> ")
	case open.started:
		writeRepeated(&l.out, ' ', open.hang)
	default:
		open.started = true

		writeRepeated(&l.out, ' ', open.indent)

		switch {
		case open.kind == numberItem:
			var digits [maxNumberLength]byte

			l.out.Write(strconv.AppendInt(digits[:0], int64(open.number), decimal))

			if open.alternate {
				l.out.WriteString(") ")
			} else {
				l.out.WriteString(". ")
			}
		case open.alternate:
			l.out.WriteString("* ")
		default:
			l.out.WriteString("- ")
		}
	}
}

// writePrefixes writes the prefixes of the containers that the current line
// has not written, up to a depth.
//
// Parameters:
//   - depth: the number of containers whose prefixes the line has once this
//     returns.
func (l *lineLayout) writePrefixes(depth int) {
	for ; l.lineDepth < min(depth, maxPrefixDepth); l.lineDepth++ {
		l.writePrefix(&l.containers[l.lineDepth])
	}

	if l.lineDepth >= depth {
		return
	}

	// Past the deepest prefix that a line writes, a line still shows the
	// marker of the innermost list item that waits for its first line.
	if depth == len(l.containers) {
		if top := &l.containers[depth-1]; top.kind != quoteContainer && !top.started {
			l.writePrefix(top)
		}
	}

	l.lineDepth = depth
}

// hasLayout reports whether an element changes the layout of the lines.
//
// Parameters:
//   - name: the lower-cased tag name.
//   - breaks: the line breaks that the element takes.
//
// Returns:
//   - bool: true for an element that takes lines of its own, a line break, a
//     list, or a table cell.
func hasLayout(name []byte, breaks int) bool {
	switch string(name) {
	case "br", "ul", "ol", "td", "th":
		return true
	default:
		return breaks > 0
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
	case "p", "h1", "h2", "h3", "h4", "h5", "h6", blockquoteElement, preElement, "table", "hr", "dl":
		return blankLine
	case "div", "li", "tr", "dt", "dd", "section", "article", "header", "footer", "nav", "aside",
		"main", "figure", "figcaption", "details", "summary", "caption", "address", "form", "fieldset":
		return lineBreak
	default:
		return 0
	}
}

// newLineLayout returns a layout for an empty document.
//
// Returns:
//   - lineLayout: the layout.
func newLineLayout() lineLayout {
	return lineLayout{
		containers: nil,
		lists:      nil,
		out:        strings.Builder{},
		breaks:     0,
		tabs:       0,
		cellDepth:  0,
		lineDepth:  0,
		items:      0,
		quotes:     0,
		rowHasCell: false,
		rowHasText: false,
		cellStart:  false,
		space:      false,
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

// writeRepeated writes a character a number of times.
//
// Parameters:
//   - out: the builder to write to.
//   - char: the character.
//   - count: the number of times.
func writeRepeated(out *strings.Builder, char byte, count int) {
	for range count {
		out.WriteByte(char)
	}
}

package format

import (
	"bytes"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/v2/util"
)

// markdownEscaper writes text into a Markdown document with a backslash
// before each character that CommonMark would read as syntax.
//
// It tracks the start of each line, where more characters are syntax.
type markdownEscaper struct {
	// lineStart reports whether the current line holds no text yet, or only
	// digits.
	lineStart bool
	// numbered reports whether the current line's text starts with a digit.
	numbered bool
	// heading reports whether the current line is a heading.
	heading bool
	// partial reports whether a line's text can come in several pieces, with
	// more text or a link directly after each.
	partial bool
}

// Tables of the characters that Markdown can read as syntax.
var (
	// markdownSyntax marks the characters that can need a backslash inside a
	// line. It marks the line breaks too, because the same scan looks for them.
	markdownSyntax = [256]bool{
		'\\': true, '`': true, '*': true, '[': true, ']': true, '<': true, '#': true, '_': true, '&': true, '!': true,
		'\n': true, '\r': true,
	}
	// blockSyntax marks the characters that need a backslash where they start a
	// line. They open a block or underline a heading.
	blockSyntax = [256]bool{'#': true, '>': true, '-': true, '+': true, '=': true, '~': true}
	// destinationSyntax marks the characters of a link destination that can
	// need a backslash. An ampersand needs one only before an entity.
	destinationSyntax = [256]bool{'\\': true, '<': true, '>': true, '(': true, ')': true, '&': true}
)

// endLineStart records content other than text on the current line. The text
// after it no longer starts the line.
func (e *markdownEscaper) endLineStart() {
	e.lineStart = false
}

// needsEscape reports whether a character needs a backslash to read as text.
//
// The characters of a line are asked about in order, because each one can end
// the start of the line.
//
// Parameters:
//   - text: the text.
//   - index: the index of the character.
//
// Returns:
//   - bool: true for a character that Markdown would read as syntax.
func (e *markdownEscaper) needsEscape(text []byte, index int) bool {
	char := text[index]

	if e.lineStart {
		if util.IsNumeric(char) {
			e.numbered = true

			return false
		}

		e.lineStart = false

		// A period or parenthesis after a number makes it a list marker.
		if e.numbered && (char == '.' || char == ')') || !e.numbered && blockSyntax[char] {
			return true
		}
	}

	switch char {
	case '\\', '`', '*', '[', ']', '<':
		return true
	case '#':
		// A heading drops the run of number signs that ends its line.
		return e.heading
	case '_':
		// An underscore between two letters or digits marks nothing.
		before, _ := utf8.DecodeLastRune(text[:index])
		after, _ := utf8.DecodeRune(text[index+1:])

		return !isWordRune(before) || !isWordRune(after)
	case '&':
		// The next piece of the line can complete an entity that this one
		// starts.
		rest := afterEntityName(text[index+1:])

		return len(rest) == 0 && e.partial || bytes.HasPrefix(rest, []byte{';'})
	case '!':
		// An exclamation mark before a link would make it an image.
		return e.partial && index == len(text)-1
	default:
		return false
	}
}

// nextEscape returns the index of the next character that needs a backslash,
// or of the line break that ends the line.
//
// Parameters:
//   - text: the text.
//   - index: the index of the first character to check.
//
// Returns:
//   - int: the index of the character, or the text's length for none.
func (e *markdownEscaper) nextEscape(text []byte, index int) int {
	for ; e.lineStart && index < len(text); index++ {
		if isLineBreak(text[index]) || e.needsEscape(text, index) {
			return index
		}
	}

	for ; index < len(text); index++ {
		if markdownSyntax[text[index]] && (isLineBreak(text[index]) || e.needsEscape(text, index)) {
			return index
		}
	}

	return len(text)
}

// startHeading starts the text of a heading.
func (e *markdownEscaper) startHeading() {
	e.startLine()

	e.heading = true
}

// startLine starts a line of text that is not a heading.
func (e *markdownEscaper) startLine() {
	e.lineStart = true
	e.numbered = false
	e.heading = false
}

// write writes text that holds no line break.
//
// Parameters:
//   - out: the document to write to.
//   - text: the text.
func (e *markdownEscaper) write(out *strings.Builder, text []byte) {
	start := 0

	for index := e.nextEscape(text, 0); index < len(text); index = e.nextEscape(text, index+1) {
		out.Write(text[start:index])
		out.WriteByte('\\')

		start = index
	}

	out.Write(text[start:])
}

// afterEntityName returns what follows the name or number of an entity.
//
// CommonMark reads an entity only when a semicolon follows.
//
// Parameters:
//   - text: the text after an ampersand.
//
// Returns:
//   - []byte: the text after an optional number sign and the ASCII letters
//     and digits behind it.
func afterEntityName(text []byte) []byte {
	text = bytes.TrimPrefix(text, []byte{'#'})
	end, _ := util.ReadWhile(text, [2]int{0, len(text)}, util.IsAlphaNumeric)

	return text[end:]
}

// isLineBreak reports whether a character ends a line, as in CommonMark.
//
// Parameters:
//   - char: the character.
//
// Returns:
//   - bool: true for a line feed or a carriage return.
func isLineBreak(char byte) bool {
	return char == '\n' || char == '\r'
}

// isWordRune reports whether a character is one that goldmark counts as
// neither whitespace nor punctuation next to a delimiter.
//
// Missing or invalid text decodes to U+FFFD, which is a symbol.
//
// Parameters:
//   - char: the character.
//
// Returns:
//   - bool: true for a character that is not whitespace, punctuation, or a
//     symbol.
func isWordRune(char rune) bool {
	return !util.IsSpaceRune(char) && !util.IsPunctRune(char)
}

// writeDestination writes a link's destination in parentheses.
//
// A destination that holds whitespace or a control character goes in angle
// brackets. A backslash escapes the characters that would end it, and an
// ampersand that would start an entity.
//
// Parameters:
//   - out: the document to write to.
//   - target: the destination.
func writeDestination(out *strings.Builder, target []byte) {
	pointed := false

	for _, char := range target {
		if char <= ' ' || char == utf8.RuneSelf-1 {
			pointed = true

			break
		}
	}

	out.WriteByte('(')

	if pointed {
		out.WriteByte('<')
	}

	start := 0

	for index, char := range target {
		if !destinationSyntax[char] || char == '&' && !bytes.HasPrefix(afterEntityName(target[index+1:]), []byte{';'}) {
			continue
		}

		out.Write(target[start:index])
		out.WriteByte('\\')

		start = index
	}

	out.Write(target[start:])

	if pointed {
		out.WriteByte('>')
	}

	out.WriteByte(')')
}

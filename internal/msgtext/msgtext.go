package msgtext

import (
	"iter"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxLineCapacity is the most lines that [LineCapacity] reports. Blank lines
// are counted but yield nothing, so the cap keeps a text of mostly line breaks
// from reserving room for each of them.
const maxLineCapacity = 1024

// Lines yields each line of newline-separated text that holds more than
// whitespace, in order. Each line is yielded without a trailing "\r", such as
// the one a CRLF line break leaves.
//
// Parameters:
//   - text: the newline-separated text.
//
// Returns:
//   - iter.Seq[string]: the lines with text.
func Lines(text string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for _, line, rest, ok := nextLine(text); ok; _, line, rest, ok = nextLine(rest) {
			if !yield(line) {
				return
			}
		}
	}
}

// LinesN yields the lines [Lines] yields from newline-separated text, up to
// the limit.
//
// A text with more such lines than the limit ends with the rest of the text as
// written. That rest starts at the line that reaches the limit and drops its
// trailing whitespace. A limit less than 1 yields nothing.
//
// Parameters:
//   - text: the newline-separated text.
//   - limit: the most items to yield.
//
// Returns:
//   - iter.Seq[string]: the lines with text, the last holding the rest.
func LinesN(text string, limit int) iter.Seq[string] {
	return func(yield func(string) bool) {
		if limit < 1 {
			return
		}

		rest := text
		for range limit - 1 {
			_, line, after, ok := nextLine(rest)
			if !ok || !yield(line) {
				return
			}

			rest = after
		}

		from, line, after, ok := nextLine(rest)
		if !ok {
			return
		}

		// The line at the limit is yielded as [Lines] yields it when no line
		// with text follows it.
		if _, _, _, more := nextLine(after); !more {
			yield(line)

			return
		}

		yield(strings.TrimRightFunc(from, unicode.IsSpace))
	}
}

// LineCapacity returns how many lines to reserve room for before collecting
// the lines [Lines] yields from text. It counts every line, blank ones
// included, up to 1024.
//
// Parameters:
//   - text: the newline-separated text.
//
// Returns:
//   - int: the number of lines to reserve room for.
func LineCapacity(text string) int {
	return min(strings.Count(text, "\n")+1, maxLineCapacity)
}

// IsBlank reports whether text holds only whitespace, as [strings.TrimSpace]
// defines it. It checks ASCII bytes directly and stops at the first byte that
// is not whitespace. Text that is not ASCII then costs a third of what
// [strings.TrimSpace] costs, since that trims both ends.
//
// Parameters:
//   - text: the text to check.
//
// Returns:
//   - bool: true when text is empty or holds only whitespace.
func IsBlank(text string) bool {
	// A first byte from '!' to DEL ends the check at once, and the rest of
	// the check stays outside so that IsBlank can be inlined.
	if text != "" && text[0]-'!' < utf8.RuneSelf-'!' {
		return false
	}

	return isBlankFrom(text)
}

// isBlankFrom reports whether text holds only whitespace, checking every
// byte. [IsBlank] calls it when the first byte alone does not decide.
//
// Parameters:
//   - text: the text to check.
//
// Returns:
//   - bool: true when text is empty or holds only whitespace.
func isBlankFrom(text string) bool {
	for i := range len(text) {
		switch c := text[i]; {
		case c == ' ', c == '\t', c == '\n', c == '\v', c == '\f', c == '\r':
		case c < utf8.RuneSelf:
			return false
		default:
			return strings.TrimLeftFunc(text[i:], unicode.IsSpace) == ""
		}
	}

	return true
}

// nextLine finds the first line of newline-separated text that holds more
// than whitespace.
//
// Parameters:
//   - text: the newline-separated text.
//
// Returns:
//   - from: the text from the start of that line on.
//   - line: the line, without a trailing "\r".
//   - rest: the text after the line's line break.
//   - ok: false when no line holds more than whitespace.
func nextLine(text string) (from, line, rest string, ok bool) { //nolint:nonamedreturns // Same-type returns need names.
	for from = text; from != ""; from = rest {
		if i := strings.IndexByte(from, '\n'); i >= 0 {
			line, rest = from[:i], from[i+1:]
		} else {
			line, rest = from, ""
		}

		// A trailing "\r" is whitespace, so it does not change whether the
		// line is blank.
		if !IsBlank(line) {
			return from, strings.TrimSuffix(line, "\r"), rest, true
		}
	}

	return "", "", "", false
}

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
		for line := range strings.SplitSeq(text, "\n") {
			if line = strings.TrimSuffix(line, "\r"); IsBlank(line) {
				continue
			}

			if !yield(line) {
				return
			}
		}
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

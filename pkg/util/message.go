package util

import (
	"math/bits"
	"unicode/utf8"

	"github.com/nicholas-fedor/shoutrrr/internal/msgtext"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// ellipsis is the suffix appended to truncated strings.
const ellipsis = " [...]"

// maxReservedChunkFactor caps the chunks [PartitionMessage] reserves room
// for, as a multiple of the chunks a text cut only at the chunk size makes.
const maxReservedChunkFactor = 2

// Rune counting finds runes by their UTF-8 continuation bytes, which have the
// bit pattern 10xxxxxx.
const (
	// wordSize is how many bytes rune counting reads at once.
	wordSize = 8
	// continuationMask selects the top two bits of a byte.
	continuationMask = 0xC0
	// continuationPattern is the top two bits of a continuation byte.
	continuationPattern = 0x80
	// continuationBits marks the top bit of each byte in a word.
	continuationBits = 0x8080808080808080
)

// PartitionMessage splits input into chunks of at most chunkSize runes, in
// order.
//
// It splits at a space or line break when one lies within distance runes
// before a chunk's end, and never searches before the chunk's own start. The
// space or line break it splits at is left out, and so are chunks of only
// whitespace, so input of only whitespace gives none. Each byte of input that
// is not valid UTF-8 becomes U+FFFD in the chunks.
//
// Parameters:
//   - input: the text to split.
//   - chunkSize: the most runes in a chunk.
//   - distance: the most runes to search back from a chunk's end for a space
//     or line break.
//
// Returns:
//   - []types.MessageItem: the chunks, or none for input without text or a
//     chunk size below 1.
func PartitionMessage(input string, chunkSize, distance int) []types.MessageItem {
	if input == "" || chunkSize < 1 {
		return []types.MessageItem{}
	}

	input = replaceInvalidBytes(input)
	runeCount := countRunes(input)
	// A search longer than the chunk would read before the chunk's start.
	distance = max(min(distance, chunkSize), 0)
	// Every chunk but the last moves past the whole chunk, or past a split
	// found at most distance-1 runes before its end and the space or line
	// break there. Either way it moves at least minStep runes, so the chunks
	// fit this capacity. A search almost as long as the chunk would reserve a
	// slot for every other rune, so the capacity is capped.
	minStep := min(chunkSize, chunkSize-(distance-1)+1)
	evenCount := runeCount/chunkSize + 1
	items := make([]types.MessageItem, 0, min(runeCount/minStep+1, maxReservedChunkFactor*evenCount))

	// Each chunk starts at chunkStart runes, which is chunkByte bytes in.
	chunkStart, chunkByte := 0, 0

	// A split at the space right after a chunk can end the text.
	for chunkStart < runeCount {
		if runeCount-chunkStart <= chunkSize {
			// The rest of the text fits in this chunk.
			items = appendText(items, input[chunkByte:])

			break
		}

		chunkEnd := chunkStart + chunkSize
		endByte := runeOffset(input, chunkByte, chunkSize)
		nextStart, nextByte := chunkEnd, endByte

		// Search backwards for a whitespace to split at a word boundary.
		// A space or line break is one byte, and no byte of a longer rune
		// equals either.
		for r, split := 0, endByte; r < distance; r++ {
			if input[split] == '\n' || input[split] == ' ' {
				// Split here and skip the whitespace in the next chunk.
				endByte, nextByte, nextStart = split, split+1, chunkEnd-r+1

				// The "\r" of a CRLF line break is left out too. The search
				// stops before the chunk's first rune, so the byte before the
				// split is in the chunk.
				if input[split] == '\n' && input[split-1] == '\r' {
					endByte--
				}

				break
			}

			split--
			for isContinuation(input[split]) {
				split--
			}
		}

		items = appendText(items, input[chunkByte:endByte])
		chunkStart, chunkByte = nextStart, nextByte
	}

	return items
}

// Ellipsis truncates text to maxLength runes, appending an ellipsis if truncated.
//
// Truncation happens on rune boundaries, so multi-byte characters are never split.
// When maxLength is too short to fit the ellipsis, the text is truncated without it.
// Each byte of shortened text that is not valid UTF-8 becomes U+FFFD.
//
// Parameters:
//   - text: the string to potentially truncate.
//   - maxLength: the maximum length in runes.
//
// Returns:
//   - string: the original text if it fits within maxLength, otherwise the
//     truncated text, with " [...]" appended when it fits.
func Ellipsis(text string, maxLength int) string {
	// Text holds at least one byte per rune, so a short text needs no count.
	if len(text) <= maxLength {
		return text
	}

	if maxLength <= 0 {
		return ""
	}

	keep, suffix := maxLength, ""
	if maxLength > len(ellipsis) {
		keep, suffix = maxLength-len(ellipsis), ellipsis
	}

	// Ranging over text reads each invalid byte as one rune, as a rune
	// conversion does. cut is the byte offset after the first keep runes.
	count, cut := 0, 0
	for offset := range text {
		if count == keep {
			cut = offset
		}

		if count == maxLength {
			return replaceInvalidBytes(text[:cut]) + suffix
		}

		count++
	}

	return text
}

// TitledMessage returns a message with its title on its own line before it.
// Either part may be empty, and then the other is returned alone.
//
// Parameters:
//   - title: the title, or an empty string for none.
//   - message: the message, or an empty string for none.
//
// Returns:
//   - string: the title and the message joined by a line break.
func TitledMessage(title, message string) string {
	if title == "" {
		return message
	}

	if message == "" {
		return title
	}

	return title + "\n" + message
}

// MessageItemsFromLines creates a MessageItem for each line of
// newline-separated text that holds more than whitespace, in order. An item
// drops a line's trailing "\r", such as the one a CRLF line break leaves.
// Lines longer than maxLength runes are truncated with an ellipsis, as
// [Ellipsis] truncates them. A line whose truncated text holds only whitespace
// is skipped, as every line is for a maxLength below 1.
//
// Parameters:
//   - plain: the input text containing newline-separated lines.
//   - maxLength: the most runes in a line.
//
// Returns:
//   - []types.MessageItem: an item for each line with text.
func MessageItemsFromLines(plain string, maxLength int) []types.MessageItem {
	items := make([]types.MessageItem, 0, msgtext.LineCapacity(plain))

	// The lines skip blank text before the cut, since a blank line's cut text
	// could end in the ellipsis. A cut can still leave text of only
	// whitespace, as every cut does for a limit below 1.
	for line := range msgtext.Lines(plain) {
		if len(line) > maxLength {
			if line = Ellipsis(line, maxLength); msgtext.IsBlank(line) {
				continue
			}
		}

		//nolint:exhaustruct_v5 // MessageItem only requires Text field for this use case
		items = append(items, types.MessageItem{Text: line})
	}

	return items
}

// appendText appends a chunk holding text to items unless text holds only
// whitespace.
//
// Parameters:
//   - items: the items so far.
//   - text: the item text.
//
// Returns:
//   - []types.MessageItem: items, with the new item when text holds more than
//     whitespace.
func appendText(items []types.MessageItem, text string) []types.MessageItem {
	if msgtext.IsBlank(text) {
		return items
	}

	//nolint:exhaustruct_v5 // MessageItem only requires Text field for this use case
	return append(items, types.MessageItem{Text: text})
}

// countRunes returns the number of runes in text. It counts the bytes that
// start a rune, eight at a time.
//
// Parameters:
//   - text: valid UTF-8.
//
// Returns:
//   - int: the number of runes.
func countRunes(text string) int {
	count, offset := len(text), 0

	for ; offset+wordSize <= len(text); offset += wordSize {
		count -= continuations(text, offset)
	}

	for ; offset < len(text); offset++ {
		if isContinuation(text[offset]) {
			count--
		}
	}

	return count
}

// runeOffset returns the byte offset that lies count runes after offset,
// skipping eight bytes at a time while they hold no more rune starts than
// remain to skip.
//
// Parameters:
//   - text: valid UTF-8 holding at least count runes after offset.
//   - offset: the byte offset of a rune boundary to start from.
//   - count: the number of runes to move past.
//
// Returns:
//   - int: the byte offset of the rune boundary count runes on.
func runeOffset(text string, offset, count int) int {
	for offset+wordSize <= len(text) {
		starts := wordSize - continuations(text, offset)
		if starts > count {
			break
		}

		count -= starts
		offset += wordSize
	}

	// The last word skipped may end inside a rune it counted.
	for offset < len(text) && isContinuation(text[offset]) {
		offset++
	}

	for ; count > 0; count-- {
		offset++

		for offset < len(text) && isContinuation(text[offset]) {
			offset++
		}
	}

	return offset
}

// continuations returns how many of the eight bytes at offset in text are
// UTF-8 continuation bytes, which have the bit pattern 10xxxxxx.
//
// Parameters:
//   - text: text holding at least eight bytes from offset.
//   - offset: the byte offset of the first byte.
//
// Returns:
//   - int: the number of continuation bytes, from 0 to 8.
func continuations(text string, offset int) int {
	word := text[offset : offset+wordSize]
	//nolint:mnd // Each shift places one of the eight bytes in a little-endian word.
	bytes := uint64(word[0]) | uint64(word[1])<<8 | uint64(word[2])<<16 | uint64(word[3])<<24 |
		uint64(word[4])<<32 | uint64(word[5])<<40 | uint64(word[6])<<48 | uint64(word[7])<<56

	// A byte is a continuation byte when its top bit is set and the bit
	// below it is clear.
	return bits.OnesCount64(bytes &^ (bytes << 1) & continuationBits)
}

// isContinuation reports whether b is a UTF-8 continuation byte, one with the
// bit pattern 10xxxxxx.
//
// Parameters:
//   - b: the byte to check.
//
// Returns:
//   - bool: true when b continues a rune that an earlier byte starts.
func isContinuation(b byte) bool {
	return b&continuationMask == continuationPattern
}

// replaceInvalidBytes returns text with each byte that is not valid UTF-8
// replaced by U+FFFD, as converting it to runes does. The results then match
// a rune conversion's, and the rune counting by continuation bytes holds.
//
// Parameters:
//   - text: the text to check.
//
// Returns:
//   - string: text itself when it is valid UTF-8, otherwise its replacement.
func replaceInvalidBytes(text string) string {
	if utf8.ValidString(text) {
		return text
	}

	return string([]rune(text))
}

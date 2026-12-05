package util

import (
	"math/bits"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// ellipsis is the suffix appended to truncated strings.
const ellipsis = " [...]"

// maxReservedLines is the most lines that batching reserves item room for
// before it reads them. Blank lines are counted but make no items, so the cap
// keeps a message of mostly line breaks from reserving about 80 bytes for
// each of them.
const maxReservedLines = 1024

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

// PartitionMessage splits input into chunks that fit within the specified limits.
//
// The function attempts to split at word boundaries (spaces or newlines) to improve
// readability. It searches backwards up to distance runes from the chunk boundary
// to find a suitable split point, and never further than the chunk's own start.
// The last chunk at the total size is cut exactly there, without a search.
//
// It makes at most ChunkCount chunks. Limits with a chunk count, chunk size, or
// total size below 1 yield no chunks and count every rune as omitted. Each byte
// of input that is not valid UTF-8 becomes U+FFFD in the chunks.
//
// Parameters:
//   - input: The string to partition into chunks.
//   - limits: The message limits containing ChunkSize, TotalChunkSize, and ChunkCount.
//   - distance: The maximum number of runes to search backwards for a whitespace character.
//
// Returns:
//   - A slice of MessageItem containing the partitioned chunks.
//   - The number of runes that were omitted (exceeded limits).
func PartitionMessage(
	input string,
	limits types.MessageLimit,
	distance int,
) ([]types.MessageItem, int) {
	if input == "" || limits.ChunkCount < 1 || limits.ChunkSize < 1 || limits.TotalChunkSize < 1 {
		return []types.MessageItem{}, utf8.RuneCountInString(input)
	}

	input = replaceInvalidBytes(input)
	runeCount := countRunes(input)
	maxTotal := min(runeCount, limits.TotalChunkSize)
	maxCount := min(limits.ChunkCount, maxTotal)
	// Splits at whitespace can make more chunks than this, which append then
	// makes room for.
	items := make([]types.MessageItem, 0, min(maxCount, maxTotal/limits.ChunkSize+1))
	// A search longer than the chunk would read before the chunk's start.
	distance = min(distance, limits.ChunkSize)

	// Each chunk starts at chunkStart runes, which is chunkByte bytes in.
	chunkStart, chunkByte := 0, 0

	for range maxCount {
		chunkEnd := chunkStart + limits.ChunkSize

		if chunkEnd >= maxTotal {
			// The rest of the text within the total size fits in this chunk.
			endByte := len(input)
			if maxTotal < runeCount {
				endByte = runeOffset(input, chunkByte, maxTotal-chunkStart)
			}

			//nolint:exhaustruct_v5 // MessageItem only requires Text field for this use case
			items = append(items, types.MessageItem{Text: input[chunkByte:endByte]})
			chunkStart = maxTotal

			break
		}

		endByte := runeOffset(input, chunkByte, limits.ChunkSize)
		nextStart, nextByte := chunkEnd, endByte

		// Search backwards for a whitespace to split at a word boundary.
		// A space or line break is one byte, and no byte of a longer rune
		// equals either.
		for r, split := 0, endByte; r < distance; r++ {
			if input[split] == '\n' || input[split] == ' ' {
				// Split here and skip the whitespace in the next chunk.
				endByte, nextByte, nextStart = split, split+1, chunkEnd-r+1

				break
			}

			split--
			for isContinuation(input[split]) {
				split--
			}
		}

		//nolint:exhaustruct_v5 // MessageItem only requires Text field for this use case
		items = append(items, types.MessageItem{Text: input[chunkByte:endByte]})

		// A split at the space right after the chunk can end the text.
		chunkStart, chunkByte = nextStart, nextByte
		if chunkStart >= maxTotal {
			break
		}
	}

	return items, runeCount - chunkStart
}

// Ellipsis truncates text to maxLength runes, appending an ellipsis if truncated.
//
// Truncation happens on rune boundaries, so multi-byte characters are never split.
// When maxLength is too short to fit the ellipsis, the text is truncated without it.
// Each byte of shortened text that is not valid UTF-8 becomes U+FFFD.
//
// Parameters:
//   - text: The string to potentially truncate.
//   - maxLength: The maximum length in runes.
//
// Returns:
//   - The original text if it fits within maxLength, otherwise the truncated text,
//     with " [...]" appended when it fits.
func Ellipsis(text string, maxLength int) string {
	// Text holds at least one byte per rune, so a short text needs no count.
	if len(text) <= maxLength {
		return text
	}

	shortened, _ := shorten(text, maxLength)

	return shortened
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

// MessageItemsFromLines creates batches of MessageItem from newline-separated text.
//
// This function splits the input by newlines and creates batches that respect
// the chunk count and total chunk size limits, measured in runes. The "\r" that
// a CRLF line break leaves at the end of a line is dropped. Blank lines and
// lines of only whitespace are skipped. Lines that exceed ChunkSize are
// truncated with an ellipsis.
//
// Parameters:
//   - plain: The input text containing newline-separated lines.
//   - limits: The message limits for chunking (ChunkSize, TotalChunkSize, ChunkCount).
//
// Returns:
//   - A slice of message item batches, where each batch is a slice of MessageItem.
func MessageItemsFromLines(plain string, limits types.MessageLimit) [][]types.MessageItem {
	var (
		// items holds every batch's items in order. It starts with room for
		// an item per line, for up to 1024 lines. The batches are cut out of
		// it at the end, so the slice of batches is made at its exact length.
		items = make([]types.MessageItem, 0, min(strings.Count(plain, "\n")+1, maxReservedLines))
		// endsBuf holds where each batch ends in items while there are at
		// most eight batches, as most messages make.
		endsBuf [8]int
		// batchStart is where the current batch starts in items.
		batchStart int
		// totalLength is the runes of the current batch.
		totalLength int
	)

	// ends lists where each batch ends in items.
	ends := endsBuf[:0]

	for line := range strings.SplitSeq(plain, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if isBlank(line) {
			continue
		}

		line, lineLength := shorten(line, limits.ChunkSize)

		if batchSize := len(items) - batchStart; batchSize > 0 &&
			(batchSize == limits.ChunkCount || totalLength+lineLength > limits.TotalChunkSize) {
			// The current batch is full, so start a new one.
			ends = append(ends, len(items))
			batchStart, totalLength = len(items), 0
		}

		//nolint:exhaustruct_v5 // MessageItem only requires Text field for this use case
		items = append(items, types.MessageItem{
			Text: line,
		})

		totalLength += lineLength
	}

	if len(items) > batchStart {
		ends = append(ends, len(items))
	}

	batches := make([][]types.MessageItem, len(ends))

	start := 0
	for i, end := range ends {
		// A batch's capacity ends with it, so appending to one cannot change
		// the next.
		batches[i] = items[start:end:end]
		start = end
	}

	return batches
}

// isBlank reports whether line holds only whitespace, as [strings.TrimSpace]
// defines it. It checks ASCII bytes directly and stops at the first byte that
// is not whitespace, so a line of non-ASCII text costs a third of what
// [strings.TrimSpace] costs, which trims both ends.
//
// Parameters:
//   - line: the line to check.
//
// Returns:
//   - bool: true when line is empty or holds only whitespace.
func isBlank(line string) bool {
	for i := range len(line) {
		switch c := line[i]; {
		case c == ' ', c == '\t', c == '\n', c == '\v', c == '\f', c == '\r':
		case c < utf8.RuneSelf:
			return false
		default:
			return strings.TrimLeftFunc(line[i:], unicode.IsSpace) == ""
		}
	}

	return true
}

// shorten returns the text truncated as [Ellipsis] truncates it, with the
// number of runes in the result.
//
// Parameters:
//   - text: the string to potentially truncate.
//   - maxLength: the maximum length in runes.
//
// Returns:
//   - string: the text, truncated as [Ellipsis] truncates it.
//   - int: the number of runes in that text, each byte that is not valid
//     UTF-8 counting as one.
func shorten(text string, maxLength int) (string, int) {
	// Text holds at least one byte per rune, so a short text needs no cut.
	if len(text) <= maxLength {
		return text, utf8.RuneCountInString(text)
	}

	if maxLength <= 0 {
		return "", 0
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
			// The kept runes and the suffix make exactly maxLength runes.
			return replaceInvalidBytes(text[:cut]) + suffix, maxLength
		}

		count++
	}

	return text, count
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

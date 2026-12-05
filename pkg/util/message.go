package util

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// ellipsis is the suffix appended to truncated strings.
const ellipsis = " [...]"

// PartitionMessage splits input into chunks that fit within the specified limits.
//
// The function attempts to split at word boundaries (spaces or newlines) to improve
// readability. It searches backwards up to distance runes from the chunk boundary
// to find a suitable split point, and never further than the chunk's own start.
//
// It makes at most ChunkCount chunks. Limits with a chunk count, chunk size, or
// total size below 1 yield no chunks and count every rune as omitted.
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

	runes := []rune(input)
	maxTotal := min(len(runes), limits.TotalChunkSize)
	maxCount := min(limits.ChunkCount, maxTotal)
	// Splits at whitespace can make more chunks than this, which append then
	// makes room for.
	items := make([]types.MessageItem, 0, min(maxCount, maxTotal/limits.ChunkSize+1))
	chunkOffset := 0
	// A search longer than the chunk would read before the chunk's start.
	distance = min(distance, limits.ChunkSize)

	for range maxCount {
		// Default chunkEnd is the maximum chunk size from current offset.
		chunkEnd := chunkOffset + limits.ChunkSize
		// Default next chunk starts immediately after this one.
		nextChunkStart := chunkEnd

		if chunkEnd >= maxTotal {
			// The remaining content fits within limits; use all remaining runes.
			chunkEnd = maxTotal
			nextChunkStart = maxTotal
		} else {
			// Search backwards for a whitespace to split at a word boundary.
			for r := range distance {
				rp := chunkEnd - r
				if runes[rp] == '\n' || runes[rp] == ' ' {
					// Found a suitable split point at this whitespace.
					chunkEnd = rp
					// Skip the whitespace in the next chunk.
					nextChunkStart = chunkEnd + 1

					break
				}
			}
		}

		//nolint:exhaustruct_v5 // MessageItem only requires Text field for this use case
		items = append(items, types.MessageItem{
			Text: string(runes[chunkOffset:chunkEnd]),
		})

		chunkOffset = nextChunkStart
		if chunkOffset >= maxTotal {
			break
		}
	}

	return items, len(runes) - chunkOffset
}

// Ellipsis truncates text to maxLength runes, appending an ellipsis if truncated.
//
// Truncation happens on rune boundaries, so multi-byte characters are never split.
// When maxLength is too short to fit the ellipsis, the text is truncated without it.
//
// Parameters:
//   - text: The string to potentially truncate.
//   - maxLength: The maximum length in runes.
//
// Returns:
//   - The original text if it fits within maxLength, otherwise the truncated text,
//     with " [...]" appended when it fits.
func Ellipsis(text string, maxLength int) string {
	runes := []rune(text)
	if len(runes) <= maxLength {
		return text
	}

	if maxLength <= len(ellipsis) {
		return string(runes[:max(maxLength, 0)])
	}

	return string(runes[:maxLength-len(ellipsis)]) + ellipsis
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
	batches := make([][]types.MessageItem, 0)

	var (
		items       []types.MessageItem
		totalLength int
	)

	for line := range strings.SplitSeq(plain, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if isBlank(line) {
			continue
		}

		line = Ellipsis(line, limits.ChunkSize)
		lineLength := utf8.RuneCountInString(line)

		if len(items) > 0 &&
			(len(items) == limits.ChunkCount || totalLength+lineLength > limits.TotalChunkSize) {
			// The current batch is full, so start a new one.
			batches = append(batches, items)
			items = nil
			totalLength = 0
		}

		//nolint:exhaustruct_v5 // MessageItem only requires Text field for this use case
		items = append(items, types.MessageItem{
			Text: line,
		})

		totalLength += lineLength
	}

	if len(items) > 0 {
		batches = append(batches, items)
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

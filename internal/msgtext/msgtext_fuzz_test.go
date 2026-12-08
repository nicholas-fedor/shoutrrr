package msgtext

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// FuzzItemsFromLines checks that each line with text becomes one item, in
// order, truncated as Ellipsis truncates it, for any input and limit, invalid
// UTF-8 included. A line whose text or truncated text is blank, as
// strings.TrimSpace reads it, makes no item.
//
// The seed corpus covers:
//   - ASCII and multi-byte text.
//   - Lines longer than the limit.
//   - Empty lines and lines of only whitespace.
//   - Invalid bytes, in a line that is cut and one that is not.
//   - Limits of zero and of two, which can leave a cut line blank.
func FuzzItemsFromLines(f *testing.F) {
	for _, seed := range []string{
		"",
		"a\nb\nc\nd",
		"a\n\n\nb\n\nc",
		"a\r\n\r\n \t\nb",
		"世界\nこんにちは\n안녕",
		strings.Repeat("x", 50) + "\nshort",
		"bad \xff\nbytes \xfe " + strings.Repeat("y", 30),
	} {
		f.Add(seed, 20)
		f.Add(seed, 2)
		f.Add(seed, 0)
	}

	f.Fuzz(func(t *testing.T, plain string, maxLength int) {
		want := []string{}

		for line := range strings.SplitSeq(plain, "\n") {
			line = strings.TrimSuffix(line, "\r")
			if shortened := Ellipsis(line, maxLength); strings.TrimSpace(line) != "" && strings.TrimSpace(shortened) != "" {
				want = append(want, shortened)
			}
		}

		require.Equal(t, want, itemTexts(ItemsFromLines(plain, maxLength)), "items of %q with limit %d", plain, maxLength)
	})
}

// FuzzPartition checks that, for any input, invalid UTF-8 included, the chunks
// match a split of the input's runes without its chunks of only whitespace.
// For valid UTF-8, the split keeps every chunk within the chunk size, emits an
// empty chunk only for the "\r" of a CRLF line break it splits at, and only
// drops a single space, newline, or CRLF line break at each split, so its
// chunks and their separators rebuild the input. A chunk size below 1 yields
// no chunks.
//
// The seed corpus covers:
//   - ASCII with and without whitespace.
//   - Multi-byte text, newlines, and CRLF line breaks.
//   - Carriage returns and CRLF line breaks in chunks of one rune, which
//     match the text at many offsets.
//   - Invalid bytes.
//   - ASCII and multi-byte input of several chunks.
//   - Runs of whitespace longer than a chunk.
//   - A search distance longer than the chunk size.
//   - A chunk size of zero.
func FuzzPartition(f *testing.F) {
	for _, seed := range []string{
		"",
		"a",
		"lorem ipsum dolor sit amet consectetur adipiscing elit",
		strings.Repeat("x", 120),
		"世界 こんにちは 안녕 世界 こんにちは 안녕",
		strings.Repeat("世界 こんにちは 안녕 ", 8),
		"line one\nline two\nline three\n\n\nline four",
		"line one\r\nline two\r\nline three\r\n\r\nline four\r\n",
		"bad \xff bytes\xfe here \xc3 and \xe4\xb8 cut",
		"abc" + strings.Repeat(" ", 30) + "def\n\n\n\t\u3000 ",
	} {
		f.Add(seed, 10, 5)
		f.Add(seed, 3, 20)
		f.Add(seed, 20, 5)
		f.Add(seed, 0, 0)
	}

	f.Add(strings.Repeat("\r\n\r", 32), 1, 1)

	f.Fuzz(func(t *testing.T, input string, chunkSize, distance int) {
		if chunkSize < -5 || chunkSize > 200 || distance < -5 || distance > 400 {
			t.Skip()
		}

		chunks := partitionRunes(input, chunkSize, distance)
		want := slices.DeleteFunc(slices.Clone(chunks), func(chunk types.MessageItem) bool {
			return strings.TrimSpace(chunk.Text) == ""
		})
		require.Equal(t, want, Partition(input, chunkSize, distance), "chunks differ from the rune version")

		if !utf8.ValidString(input) || chunkSize < 1 {
			return
		}

		runes := []rune(input)
		// ends holds the offsets where the last chunk can end, since a chunk
		// may follow a skipped separator or start with its own whitespace.
		ends := []int{0}

		for i, item := range chunks {
			chunk := []rune(item.Text)
			require.LessOrEqual(t, len(chunk), chunkSize, "chunk %d %q is too long", i, item.Text)

			var next []int

			for _, start := range splitStarts(runes, ends, i > 0) {
				// An empty chunk can only be the "\r" that a split leaves out
				// of a CRLF line break.
				if len(chunk) == 0 && !isCRLF(runes, start) {
					continue
				}

				if start+len(chunk) <= len(runes) && string(runes[start:start+len(chunk)]) == item.Text {
					next = append(next, start+len(chunk))
				}
			}

			require.NotEmpty(t, next, "chunk %d %q does not continue the input %q", i, item.Text, input)

			ends = next
		}

		assert.Contains(t, splitStarts(runes, ends, len(chunks) > 0), len(runes), "the chunks leave out the end of %q", input)
	})
}

// FuzzEllipsis checks that Ellipsis gives the same result as shortening the
// text's runes, for any text and limit, invalid UTF-8 included. Shortened
// valid text stays within the limit as a rune prefix of the input, with the
// ellipsis only when the limit leaves room for it. The seed corpus covers
// ASCII, multi-byte text, invalid bytes, and limits around the ellipsis
// length, including negative ones.
func FuzzEllipsis(f *testing.F) {
	for _, seed := range []struct {
		text      string
		maxLength int
	}{
		{"", 0},
		{"hello", 10},
		{"hello world", 5},
		{"hello world", 6},
		{"hello world", 7},
		{"世界こんにちは안녕하세요", 8},
		{"truncate me", -1},
		{"bad \xff bytes \xfe", 20},
		{"bad \xff bytes \xfe here", 10},
		{"bad \xff bytes \xfe here and more", 12},
	} {
		f.Add(seed.text, seed.maxLength)
	}

	f.Fuzz(func(t *testing.T, text string, maxLength int) {
		got := Ellipsis(text, maxLength)
		require.Equal(t, ellipsisRunes(text, maxLength), got,
			"Ellipsis(%q, %d) differs from the rune version", text, maxLength)

		if !utf8.ValidString(text) || utf8.RuneCountInString(text) <= maxLength {
			return
		}

		require.LessOrEqual(t, utf8.RuneCountInString(got), max(maxLength, 0), "Ellipsis(%q, %d) = %q", text, maxLength, got)

		prefix := got

		if maxLength > len(ellipsis) {
			var found bool

			prefix, found = strings.CutSuffix(got, ellipsis)
			require.True(t, found, "Ellipsis(%q, %d) = %q, want the %q suffix", text, maxLength, got, ellipsis)
		}

		assert.True(t, strings.HasPrefix(text, prefix) && utf8.ValidString(prefix),
			"Ellipsis(%q, %d) = %q, want a rune prefix of the text", text, maxLength, got)
	})
}

// splitStarts returns the offsets where the next chunk or the end of the text
// can start after chunks ending at the given ends, without duplicates. Each
// end is one such offset. After a split, so is the offset past a space,
// newline, or CRLF line break at that end.
//
// Parameters:
//   - runes: the partitioned input.
//   - ends: the offsets where the previous chunk can end, in increasing order.
//   - split: whether a chunk precedes the offsets, so a separator may follow it.
//
// Returns:
//   - []int: the possible start offsets, in increasing order.
func splitStarts(runes []rune, ends []int, split bool) []int {
	starts := make([]int, 0, 2*len(ends))

	for _, end := range ends {
		starts = append(starts, end)

		if !split || end >= len(runes) {
			continue
		}

		switch {
		case runes[end] == ' ' || runes[end] == '\n':
			starts = append(starts, end+1)
		case isCRLF(runes, end):
			starts = append(starts, end+2)
		default:
		}
	}

	// The offset past a CRLF line break can pass the next end, so the offsets
	// are sorted before repeats are dropped. Repeats left in would double the
	// offsets with each chunk that matches at both.
	slices.Sort(starts)

	return slices.Compact(starts)
}

// isCRLF reports whether a CRLF line break starts at offset in runes.
//
// Parameters:
//   - runes: the partitioned input.
//   - offset: the offset to check.
//
// Returns:
//   - bool: true when runes holds "\r\n" at offset.
func isCRLF(runes []rune, offset int) bool {
	return offset+1 < len(runes) && runes[offset] == '\r' && runes[offset+1] == '\n'
}

// partitionRunes splits input as Partition does, working on the input
// converted to runes, and keeps chunks of only whitespace.
//
// Parameters:
//   - input: the text to split.
//   - chunkSize: the most runes in a chunk.
//   - distance: how many runes back a split looks for a space or line break.
//
// Returns:
//   - []types.MessageItem: the chunks.
func partitionRunes(input string, chunkSize, distance int) []types.MessageItem {
	if chunkSize < 1 {
		return []types.MessageItem{}
	}

	runes := []rune(input)
	items := []types.MessageItem{}
	chunkOffset := 0
	distance = min(distance, chunkSize)

	for chunkOffset < len(runes) {
		chunkEnd := chunkOffset + chunkSize
		nextChunkStart := chunkEnd

		if chunkEnd >= len(runes) {
			chunkEnd, nextChunkStart = len(runes), len(runes)
		} else {
			for r := range distance {
				if rp := chunkEnd - r; runes[rp] == '\n' || runes[rp] == ' ' {
					chunkEnd, nextChunkStart = rp, rp+1

					if runes[rp] == '\n' && runes[rp-1] == '\r' {
						chunkEnd--
					}

					break
				}
			}
		}

		items = append(items, types.MessageItem{Text: string(runes[chunkOffset:chunkEnd])})
		chunkOffset = nextChunkStart
	}

	return items
}

// ellipsisRunes shortens text as Ellipsis does, working on the text converted
// to runes.
//
// Parameters:
//   - text: the text to shorten.
//   - maxLength: the longest result, in runes.
//
// Returns:
//   - string: the text, or its shortened form.
func ellipsisRunes(text string, maxLength int) string {
	runes := []rune(text)
	if len(runes) <= maxLength {
		return text
	}

	if maxLength <= len(ellipsis) {
		return string(runes[:max(maxLength, 0)])
	}

	return string(runes[:maxLength-len(ellipsis)]) + ellipsis
}

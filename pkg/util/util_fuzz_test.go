package util

import (
	"net/url"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// FuzzMessageItemsFromLines checks that batching keeps every line with text exactly
// once and in order, keeps each batch within its limits, and never emits invalid
// UTF-8. For any input and limits, invalid UTF-8 included, the batches match
// batches grown one append at a time.
//
// The seed corpus covers:
//   - ASCII and multi-byte text.
//   - Lines longer than the chunk size.
//   - Empty lines and lines of only whitespace.
//   - Invalid bytes, in a line that is cut and one that is not.
func FuzzMessageItemsFromLines(f *testing.F) {
	for _, seed := range []string{
		"",
		"a\nb\nc\nd",
		"a\n\n\nb\n\nc",
		"a\r\n\r\n \t\nb",
		"世界\nこんにちは\n안녕",
		strings.Repeat("x", 50) + "\nshort",
		"bad \xff\nbytes \xfe " + strings.Repeat("y", 30),
	} {
		f.Add(seed, 20, 30, 3)
	}

	f.Fuzz(func(t *testing.T, plain string, chunkSize, totalSize, chunkCount int) {
		limits := types.MessageLimit{ChunkSize: chunkSize, TotalChunkSize: totalSize, ChunkCount: chunkCount}
		require.Equal(t, messageItemsFromLinesAppend(plain, limits), MessageItemsFromLines(plain, limits),
			"batches of %q with limits %+v differ from the batches grown one append at a time", plain, limits)

		if chunkSize < 1 || chunkSize > 200 || totalSize < chunkSize || totalSize > 2000 ||
			chunkCount < 1 || chunkCount > 20 || !utf8.ValidString(plain) {
			return
		}

		var want []string

		for line := range strings.SplitSeq(plain, "\n") {
			line = strings.TrimSuffix(line, "\r")
			if strings.TrimSpace(line) != "" {
				want = append(want, Ellipsis(line, chunkSize))
			}
		}

		var got []string

		for _, batch := range MessageItemsFromLines(plain, limits) {
			if len(batch) == 0 || len(batch) > chunkCount {
				t.Fatalf("batch has %d items, want 1 to %d", len(batch), chunkCount)
			}

			total := 0

			for _, item := range batch {
				if !utf8.ValidString(item.Text) {
					t.Fatalf("item %q is not valid UTF-8", item.Text)
				}

				total += utf8.RuneCountInString(item.Text)
				got = append(got, item.Text)
			}

			if len(batch) > 1 && total > totalSize {
				t.Fatalf("batch holds %d runes, want at most %d", total, totalSize)
			}
		}

		if strings.Join(got, "\n") != strings.Join(want, "\n") || len(got) != len(want) {
			t.Fatalf("lines = %q, want %q", got, want)
		}
	})
}

// FuzzPartitionMessage checks that partitioning keeps every chunk within its
// limits, never emits an empty chunk or invalid UTF-8, and only drops a single
// space or newline at each split, so the chunks, their separators, and the
// omitted runes rebuild the input. Limits that leave no room for a chunk yield
// no chunks and omit every rune. For any input, invalid UTF-8 included, the
// chunks and the omitted count match a split of the input's runes.
//
// The seed corpus covers:
//   - ASCII with and without whitespace.
//   - Multi-byte text and newlines.
//   - Invalid bytes.
//   - ASCII and multi-byte input longer than the total size.
//   - Chunks that reach the total size.
//   - A search distance longer than the chunk size.
//   - Limits of zero.
func FuzzPartitionMessage(f *testing.F) {
	for _, seed := range []string{
		"",
		"a",
		"lorem ipsum dolor sit amet consectetur adipiscing elit",
		strings.Repeat("x", 120),
		"世界 こんにちは 안녕 世界 こんにちは 안녕",
		strings.Repeat("世界 こんにちは 안녕 ", 8),
		"line one\nline two\nline three\n\n\nline four",
		"bad \xff bytes\xfe here \xc3 and \xe4\xb8 cut",
	} {
		f.Add(seed, 10, 50, 4, 5)
		f.Add(seed, 3, 50, 4, 20)
		f.Add(seed, 20, 50, 4, 5)
		f.Add(seed, 0, 0, 0, 0)
	}

	f.Fuzz(func(t *testing.T, input string, chunkSize, totalSize, chunkCount, distance int) {
		if chunkSize < -5 || chunkSize > 200 || totalSize < -5 || totalSize > 2000 ||
			chunkCount < -5 || chunkCount > 20 || distance < -5 || distance > 400 {
			t.Skip()
		}

		limits := types.MessageLimit{ChunkSize: chunkSize, TotalChunkSize: totalSize, ChunkCount: chunkCount}
		items, omitted := PartitionMessage(input, limits, distance)

		wantItems, wantOmitted := partitionMessageRunes(input, limits, distance)
		require.Equal(t, wantItems, items, "chunks differ from the rune version")
		require.Equal(t, wantOmitted, omitted, "omitted count differs from the rune version")

		if !utf8.ValidString(input) {
			return
		}

		if chunkSize < 1 || totalSize < 1 || chunkCount < 1 {
			return
		}

		require.LessOrEqual(t, len(items), chunkCount, "too many chunks")

		runes := []rune(input)
		// ends holds the offsets where the last chunk can end, since a chunk
		// may follow a skipped space or newline or start with its own.
		ends := []int{0}
		total := 0

		for i, item := range items {
			chunk := []rune(item.Text)
			require.NotEmpty(t, chunk, "chunk %d is empty", i)
			require.LessOrEqual(t, len(chunk), chunkSize, "chunk %d %q is too long", i, item.Text)
			require.True(t, utf8.ValidString(item.Text), "chunk %d %q is not valid UTF-8", i, item.Text)

			total += len(chunk)

			var next []int

			for _, start := range splitStarts(runes, ends, i > 0) {
				if start+len(chunk) <= len(runes) && string(runes[start:start+len(chunk)]) == item.Text {
					next = append(next, start+len(chunk))
				}
			}

			require.NotEmpty(t, next, "chunk %d %q does not continue the input %q", i, item.Text, input)

			ends = next
		}

		require.LessOrEqual(t, total, totalSize, "the chunks hold too many runes")

		rests := make([]int, 0, len(ends))
		for _, start := range splitStarts(runes, ends, len(items) > 0) {
			rests = append(rests, len(runes)-start)
		}

		assert.Contains(t, rests, omitted, "omitted does not count the runes after the last chunk of %q", input)
	})
}

// FuzzEllipsis checks that Ellipsis gives the same result as shortening the
// text's runes, for any text and limit, invalid UTF-8 included. Shortened valid
// text stays within the limit as a rune prefix of the input, with the ellipsis
// only when the limit leaves room for it. The seed corpus
// covers ASCII, multi-byte text, invalid bytes, and limits around the ellipsis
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

		shortened, count := shorten(text, maxLength)
		require.Equal(t, got, shortened, "shorten(%q, %d) differs from Ellipsis", text, maxLength)
		require.Equal(t, utf8.RuneCountInString(shortened), count, "shorten(%q, %d) miscounts %q", text, maxLength, shortened)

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

// splitStarts returns the offsets where the next chunk or the omitted runes can
// start after chunks ending at ends: each end itself and, after a split, the
// offset past a space or newline at that end, without duplicates.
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

		if split && end < len(runes) && (runes[end] == ' ' || runes[end] == '\n') {
			starts = append(starts, end+1)
		}
	}

	// An end one past the previous end repeats its separator offset.
	return slices.Compact(starts)
}

// partitionMessageRunes splits input as PartitionMessage does, working on the
// input converted to runes. FuzzPartitionMessage compares PartitionMessage
// with it.
//
// Parameters:
//   - input: the text to split.
//   - limits: the chunk size, total size, and chunk count.
//   - distance: how many runes back a split looks for a space or line break.
//
// Returns:
//   - []types.MessageItem: the chunks.
//   - int: the number of runes left out.
func partitionMessageRunes(input string, limits types.MessageLimit, distance int) ([]types.MessageItem, int) {
	if input == "" || limits.ChunkCount < 1 || limits.ChunkSize < 1 || limits.TotalChunkSize < 1 {
		return []types.MessageItem{}, utf8.RuneCountInString(input)
	}

	runes := []rune(input)
	maxTotal := min(len(runes), limits.TotalChunkSize)
	items := []types.MessageItem{}
	chunkOffset := 0
	distance = min(distance, limits.ChunkSize)

	for range min(limits.ChunkCount, maxTotal) {
		chunkEnd := chunkOffset + limits.ChunkSize
		nextChunkStart := chunkEnd

		if chunkEnd >= maxTotal {
			chunkEnd, nextChunkStart = maxTotal, maxTotal
		} else {
			for r := range distance {
				if rp := chunkEnd - r; runes[rp] == '\n' || runes[rp] == ' ' {
					chunkEnd, nextChunkStart = rp, rp+1

					break
				}
			}
		}

		items = append(items, types.MessageItem{Text: string(runes[chunkOffset:chunkEnd])})

		chunkOffset = nextChunkStart
		if chunkOffset >= maxTotal {
			break
		}
	}

	return items, len(runes) - chunkOffset
}

// ellipsisRunes shortens text as Ellipsis does, working on the text converted
// to runes. FuzzEllipsis compares Ellipsis with it.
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

// messageItemsFromLinesAppend batches plain as MessageItemsFromLines does,
// growing each batch one append at a time and counting each line after it is
// shortened. FuzzMessageItemsFromLines compares MessageItemsFromLines with it.
//
// Parameters:
//   - plain: the input text containing newline-separated lines.
//   - limits: the message limits for chunking.
//
// Returns:
//   - [][]types.MessageItem: the batches of message items.
func messageItemsFromLinesAppend(plain string, limits types.MessageLimit) [][]types.MessageItem {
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
			batches = append(batches, items)
			items = nil
			totalLength = 0
		}

		items = append(items, types.MessageItem{Text: line})
		totalLength += lineLength
	}

	if len(items) > 0 {
		batches = append(batches, items)
	}

	return batches
}

// FuzzValidateHostToken checks that ValidateHostToken accepts a token exactly
// when it reads back unchanged, as both the host and the host name, from the
// URL that url.URL.String writes for it, and holds no colon or bracket. A lone
// bracket can read back unchanged, but brackets and colons are rejected
// everywhere, since they read back as a port or an IPv6 address in other
// tokens. Seeds hold accepted tokens and tokens with a port or brackets. Others
// hold characters a host cannot hold.
func FuzzValidateHostToken(f *testing.F) {
	for _, seed := range []string{"token", "o.abc-123_X~", "a%41", "+15551234567", "key:443", "[::1]", "a/b", "a b", "a@b", "a?b#c", "\u00e9t\xff"} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, token string) {
		if token == "" {
			t.Skip()
		}

		parsed, err := url.Parse((&url.URL{Scheme: "x", Host: token}).String())
		readsBack := err == nil && parsed.Host == token && parsed.Hostname() == token
		want := readsBack && !strings.ContainsAny(token, ":[]")

		assert.Equal(t, want, ValidateHostToken(token) == nil, "%q", token)
	})
}

// FuzzIsIPv6 checks that isIPv6 accepts a host exactly when it reads back
// unchanged as the host name from the bracketed URL host that url.URL.String
// writes for it. url.Parse accepts only an IPv6 address between brackets, so
// such a host holds a colon. A bracket in the host is rejected, since it ends
// the brackets early in a raw URL host. Seeds hold hostnames, IPv4 and
// IPv6 addresses, zones with spaces and colons, and text a zone cannot hold.
func FuzzIsIPv6(f *testing.F) {
	for _, seed := range []string{"", "srv.example", "192.0.2.1", "2001:db8::1", "::ffff:192.0.2.1", "fe80::1%eth0:1", "fe80::1%Ethernet 2", "fe80::1%a/b", "fe80::1%a]b", "fe80%eth0", "x%y:z", "::", ":"} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, host string) {
		parsed, err := url.Parse((&url.URL{Scheme: "x", Host: "[" + host + "]"}).String())
		want := err == nil && parsed.Hostname() == host && !strings.ContainsAny(host, "[]")

		assert.Equal(t, want, isIPv6(host), "%q", host)
	})
}

// FuzzValidatePathSegments checks that ValidatePathSegments rejects a path
// exactly when splitting it at every slash gives a "." or ".." segment. Seeds
// hold paths with and without dots, empty segments, and dot segments at the
// start, middle, and end.
func FuzzValidatePathSegments(f *testing.F) {
	for _, seed := range []string{"", "/", "base/path", "a//b", ".a/b.", "...", ".", "..", "/..", "a/./b", "a/..", "../x"} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, path string) {
		want := !slices.ContainsFunc(strings.Split(path, "/"), func(segment string) bool {
			return segment == "." || segment == ".."
		})

		assert.Equal(t, want, ValidatePathSegments(path) == nil, "%q", path)
	})
}

// FuzzJoinEscapedPath checks that values written by JoinEscapedPath into a
// URL's path come back whole from SplitEscapedPath after the URL is written
// and parsed again. Seeds hold values with slashes, signs, escapes, and
// invalid UTF-8.
func FuzzJoinEscapedPath(f *testing.F) {
	for _, seed := range [][2]string{{"a", "b"}, {"group.ab/+cd==", "+15551234567"}, {"%2F", "#tag"}, {"a b?c", "../x"}, {"\xff", ""}} {
		f.Add(seed[0], seed[1])
	}

	f.Fuzz(func(t *testing.T, first, second string) {
		values := []string{first, second}
		path, rawPath := JoinEscapedPath(values)

		parsed, err := url.Parse((&url.URL{Scheme: "x", Host: "h", Path: path, RawPath: rawPath}).String())
		require.NoError(t, err)
		assert.Equal(t, append([]string{""}, values...), SplitEscapedPath(parsed.EscapedPath()))
	})
}

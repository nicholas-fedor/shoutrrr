package msgtext

import (
	"strings"
	"testing"
)

// Message splitting sizes for the benchmarks, Discord's chunk size and search
// distance.
const (
	// benchChunkSize is the largest chunk, in runes.
	benchChunkSize = 2000
	// benchSearchDistance is how far back, in runes, a split looks for whitespace.
	benchSearchDistance = 100
)

// benchMessages lists messages by name. Two fit in a single chunk. The others
// need several, one of them with multibyte runes.
var benchMessages = []struct{ name, text string }{
	{name: "short", text: "Backup finished on host-01 in 42 seconds."},
	{name: "long single chunk", text: strings.Repeat("lorem ipsum dolor sit amet ", 70)},
	{name: "multiple", text: strings.Repeat("lorem ipsum dolor sit amet ", 200)},
	{name: "multibyte", text: strings.Repeat("世界 こんにちは 안녕 ", 400)},
}

// BenchmarkPartition measures splitting a message into chunks at word
// boundaries.
func BenchmarkPartition(b *testing.B) {
	for _, message := range benchMessages {
		b.Run(message.name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				_ = Partition(message.text, benchChunkSize, benchSearchDistance)
			}
		})
	}
}

// BenchmarkItemsFromLines measures making an item from each line of a
// message.
func BenchmarkItemsFromLines(b *testing.B) {
	for _, message := range benchMessages {
		lines := strings.ReplaceAll(message.text, " ", "\n")

		b.Run(message.name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				_ = ItemsFromLines(lines, benchChunkSize)
			}
		})
	}
}

// BenchmarkEllipsis measures shortening a message to a rune limit.
func BenchmarkEllipsis(b *testing.B) {
	for _, message := range benchMessages {
		b.Run(message.name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				_ = Ellipsis(message.text, benchChunkSize)
			}
		})
	}
}

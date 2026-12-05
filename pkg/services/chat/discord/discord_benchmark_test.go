package discord

import (
	"strings"
	"testing"
)

// BenchmarkPlainItems measures splitting a plain message into items without
// split lines. The messages repeat a six-letter word and a space. They range
// from one that fits a single chunk to one of about ten requests.
func BenchmarkPlainItems(b *testing.B) {
	// benchmarks lists the messages by name.
	benchmarks := []struct {
		name    string
		message string
	}{
		{name: "one chunk", message: strings.Repeat("abcdef ", 100)},
		{name: "one request", message: strings.Repeat("abcdef ", TotalChunkSize/7)},
		{name: "ten requests", message: strings.Repeat("abcdef ", 10*TotalChunkSize/7)},
	}

	for _, bm := range benchmarks {
		b.Run(bm.name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				plainItems(bm.message, false)
			}
		})
	}
}

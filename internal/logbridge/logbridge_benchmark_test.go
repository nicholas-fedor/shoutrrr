package logbridge

import (
	"io"
	"log"
	"log/slog"
	"testing"
)

// BenchmarkTextHandler measures a record that goes to a plain logger as a line of text,
// with and without attributes of the record and of the logger. The router gives each
// service's logger the service's ID.
func BenchmarkTextHandler(b *testing.B) {
	plain := New(log.New(io.Discard, "", 0))
	service := plain.With("service", "ntfy")
	attrs := []slog.Attr{slog.String("host", "ntfy.sh"), slog.Int("status", 200)}

	// benchmarks lists the loggers with the attributes of their records.
	benchmarks := []struct {
		logger *slog.Logger
		name   string
		attrs  []slog.Attr
	}{
		{name: "message", logger: plain, attrs: nil},
		{name: "attributes", logger: plain, attrs: attrs},
		{name: "service", logger: service, attrs: nil},
		{name: "service and attributes", logger: service, attrs: attrs},
	}

	for _, bb := range benchmarks {
		b.Run(bb.name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				LogAttrs(b.Context(), bb.logger, 0, slog.LevelDebug, "notification sent", bb.attrs...)
			}
		})
	}
}

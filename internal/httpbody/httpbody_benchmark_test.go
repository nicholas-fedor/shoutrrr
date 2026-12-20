package httpbody_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
)

// BenchmarkLimit measures limiting a reply's body and closing it, as every
// HTTP send does once per request.
//
// Many services answer a sent message with a reply without a body. Limiting
// that reply must not allocate.
func BenchmarkLimit(b *testing.B) {
	// replies lists a reply without a body and a short reply.
	replies := []struct {
		body   func() io.ReadCloser
		name   string
		length int64
	}{
		{name: "no body", body: func() io.ReadCloser { return http.NoBody }, length: 0},
		{name: "short body", body: func() io.ReadCloser { return io.NopCloser(strings.NewReader("ok")) }, length: 2},
	}

	for _, tc := range replies {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				body := tc.body()

				if err := httpbody.Limit(body, tc.length).Close(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

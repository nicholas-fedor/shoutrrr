package signal

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// acceptingClient answers every request with a successful send reply.
type acceptingClient struct{}

// Do returns a successful send reply without reading the request.
//
// Parameters:
//   - _: the request, unread.
//
// Returns:
//   - *http.Response: a 201 reply holding one send result.
//   - error: always nil.
func (acceptingClient) Do(_ *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusCreated,
		Body:       io.NopCloser(strings.NewReader(sentBody)),
	}, nil
}

// BenchmarkRecipients measures checking recipients, as reading a service URL
// does, and checking and batching them, as each send does.
func BenchmarkRecipients(b *testing.B) {
	// A send to two phone numbers, two groups, and a username.
	recipients := []string{
		"+15550000001",
		"+15550000002",
		"group.dGVzdGdyb3VwaWQx",
		"group.YWJjZGVmZ2hpams+bG1ub3A/cXI=",
		"u:alice.01",
	}

	b.Run("validate", func(b *testing.B) {
		b.ReportAllocs()

		for b.Loop() {
			if err := validateRecipients(recipients); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("batch", func(b *testing.B) {
		b.ReportAllocs()

		for b.Loop() {
			if _, err := batchRecipients(recipients); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// BenchmarkSend measures a send and its budget, as the router makes them,
// through a client that accepts every request.
func BenchmarkSend(b *testing.B) {
	// tests lists service URLs with recipients of one kind and of every kind.
	tests := []struct {
		name   string
		rawURL string
	}{
		{name: "one phone number", rawURL: testServiceURL},
		{
			name:   "five recipients",
			rawURL: testServiceURL + "/+15550000002/group.Z3JvdXAx/group.Z3JvdXAy/u:alice.01",
		},
	}

	for _, tt := range tests {
		b.Run(tt.name, func(b *testing.B) {
			service := newTestService(b, tt.rawURL)
			service.SetLogger(nil)
			service.SetHTTPClient(acceptingClient{})

			b.ReportAllocs()

			for b.Loop() {
				_ = service.ServiceTimeout(nil)

				if err := service.Send("message", nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

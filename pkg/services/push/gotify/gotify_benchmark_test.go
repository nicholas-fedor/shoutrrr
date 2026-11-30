package gotify

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// acceptingClient answers every request with HTTP 200 and a created message,
// without a network round trip.
type acceptingClient struct{}

// Do answers req with HTTP 200 and a created message.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: the reply.
//   - error: always nil.
func (acceptingClient) Do(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Status:     "200 OK",
		Body:       io.NopCloser(strings.NewReader(`{"id":1,"appid":1,"message":"Message"}`)),
		Request:    req,
	}, nil
}

// BenchmarkSend measures a send with the token in the X-Gotify-Key header and
// with the token in the query. The client accepts every message, and the
// logger discards records.
func BenchmarkSend(b *testing.B) {
	// sends lists the service URL of each case.
	sends := []struct {
		name   string
		rawURL string
	}{
		{name: "header", rawURL: testServiceURL},
		{name: "query", rawURL: testServiceURL + "?useheader=no"},
	}

	for _, tt := range sends {
		b.Run(tt.name, func(b *testing.B) {
			service := newTestService(b, tt.rawURL)
			service.SetHTTPClient(acceptingClient{})
			service.SetLogger(nil)

			b.ReportAllocs()

			for b.Loop() {
				if err := service.Send("Message", nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

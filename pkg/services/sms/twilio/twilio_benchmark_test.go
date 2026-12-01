package twilio

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// acceptingClient answers every request with HTTP 201 and a created message,
// without a network round trip.
type acceptingClient struct{}

// Do answers req with HTTP 201 and a created message.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: the reply.
//   - error: always nil.
func (acceptingClient) Do(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusCreated,
		Status:     "201 Created",
		Body:       io.NopCloser(strings.NewReader(messageBody)),
		Request:    req,
	}, nil
}

// BenchmarkSend measures a send to one recipient and to three recipients. The
// client accepts every message, and the logger discards records.
func BenchmarkSend(b *testing.B) {
	// sends lists the service URL of each case.
	sends := []struct {
		name   string
		rawURL string
	}{
		{name: "one recipient", rawURL: "twilio://" + testAccountSID + ":authToken@" + testFrom + "/" + testTo},
		{name: "three recipients", rawURL: testServiceURL + "/+15559876545"},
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

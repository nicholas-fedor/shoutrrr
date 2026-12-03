package ntfy

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// acceptingClient answers every request with HTTP 200 and a published
// message, without a network round trip.
type acceptingClient struct{}

// Do answers req with HTTP 200 and a published message.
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
		Body:       io.NopCloser(strings.NewReader(`{"id":"sPs6hUkrlLiH","event":"message"}`)),
		Request:    req,
	}, nil
}

// BenchmarkAPIURL measures building the topic URL of a prepared config, as
// each send does for its request. A host with a hostname is the usual case.
// An empty host takes the default server.
func BenchmarkAPIURL(b *testing.B) {
	// hosts lists a hostname and an empty host.
	hosts := []struct {
		name string
		host string
	}{
		{name: "hostname", host: "ntfy.example.com"},
		{name: "default", host: ""},
	}

	for _, tc := range hosts {
		config := &Config{Host: tc.host, Topic: "alerts"}
		if err := config.prepare(); err != nil {
			b.Fatal(err)
		}

		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				_ = config.apiURL(config.Topic)
			}
		})
	}
}

// BenchmarkPrepare measures checking a config before a send, as each send
// does.
func BenchmarkPrepare(b *testing.B) {
	config := &Config{Host: "ntfy.example.com", Topic: "alerts"}

	b.ReportAllocs()

	for b.Loop() {
		if err := config.prepare(); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkSend measures a send without options, a send with a username and
// password, and a send with an access token and a title. The client accepts
// every message, and the logger discards records.
func BenchmarkSend(b *testing.B) {
	// sends lists the service URL of each case.
	sends := []struct {
		name   string
		rawURL string
	}{
		{name: "plain", rawURL: testServiceURL},
		{name: "username and password", rawURL: "ntfy://user:pass@ntfy.sh/" + testTopic},
		{name: "token and title", rawURL: "ntfy://:" + testToken + "@ntfy.sh/" + testTopic + "?title=Alert"},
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

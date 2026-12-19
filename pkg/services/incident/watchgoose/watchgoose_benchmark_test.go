package watchgoose

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// acceptingClient answers every request with HTTP 200 and the reply
// Watchgoose gives an accepted ping, without a network round trip.
type acceptingClient struct{}

// Do answers the request with HTTP 200 and the body "OK".
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: the reply.
//   - error: always nil.
func (acceptingClient) Do(req *http.Request) (*http.Response, error) {
	return &http.Response{
		Status:     "200 OK",
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader("OK")),
		Request:    req,
	}, nil
}

// BenchmarkConfigPingURL measures checking a config and building its ping URL,
// which each send does once.
func BenchmarkConfigPingURL(b *testing.B) {
	// tests lists the configs to measure.
	tests := []struct {
		name   string
		config Config
	}{
		{name: "check UUID", config: Config{Key: testUUID}},
		{name: "check UUID with an exit status", config: Config{Key: testUUID, State: "3", RunID: testRunID}},
		{name: "ping key and slug", config: Config{Key: testPingKey, Slug: "database-backup", State: "fail", Create: true}},
	}

	for _, tt := range tests {
		b.Run(tt.name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				if _, err := tt.config.pingURL(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkSendContext measures a send with and without params. The client
// answers without the network. The result is the work the service does around
// the request.
func BenchmarkSendContext(b *testing.B) {
	// tests lists the sends to measure.
	tests := []struct {
		params *types.Params
		name   string
	}{
		{name: "no params", params: nil},
		{name: "state and run ID", params: &types.Params{"state": "0", "rid": testRunID}},
		{name: "error level", params: &types.Params{"level": "error"}},
	}

	for _, tt := range tests {
		b.Run(tt.name, func(b *testing.B) {
			service := newTestService(b, "watchgoose://"+testUUID+"?title=Nightly+backup")
			service.SetHTTPClient(acceptingClient{})

			b.ReportAllocs()

			for b.Loop() {
				if err := service.SendContext(b.Context(), "12 GB copied", tt.params); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

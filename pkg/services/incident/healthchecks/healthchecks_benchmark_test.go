package healthchecks

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// acceptingClient answers every request with HTTP 200 and the reply
// Healthchecks gives an accepted ping, without a network round trip.
type acceptingClient struct{}

// acceptedHeader is the header of the reply to an accepted ping. The service
// only reads it. Every reply can then share it.
var acceptedHeader = http.Header{"Content-Type": {plainUTF8}}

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
		Status:        "200 OK",
		StatusCode:    http.StatusOK,
		Header:        acceptedHeader,
		Body:          io.NopCloser(strings.NewReader("OK")),
		ContentLength: int64(len("OK")),
		Request:       req,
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
		{name: "check UUID", config: Config{Host: hostedHost, Path: "/" + testUUID}},
		{
			name:   "check UUID with an exit status",
			config: Config{Host: hostedHost, Path: "/" + testUUID, State: "3", RunID: testRunID},
		},
		{
			name:   "ping key and slug",
			config: Config{Host: hostedHost, Path: "/" + testPingKey + "/database-backup", State: "fail", Create: true},
		},
		{
			name:   "self-hosted server",
			config: Config{Host: "hc.example.com:8000", Path: "/ping/" + testUUID, DisableTLS: true},
		},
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
			service := newTestService(b, "healthchecks://hc-ping.com/"+testUUID+"?title=Nightly+backup")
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

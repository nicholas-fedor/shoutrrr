package fluxer

import (
	"net/http"
	"strings"
	"testing"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// acceptingClient answers every request with HTTP 204 and no body, as Fluxer
// answers a message it created, without a network round trip.
type acceptingClient struct{}

// Do answers the request with HTTP 204.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: the reply.
//   - error: always nil.
func (acceptingClient) Do(req *http.Request) (*http.Response, error) {
	return &http.Response{
		Status:        "204 No Content",
		StatusCode:    http.StatusNoContent,
		Body:          http.NoBody,
		ContentLength: 0,
		Request:       req,
	}, nil
}

// BenchmarkConfigPostURL measures checking a config and building the URL it
// posts to, which each send does once.
func BenchmarkConfigPostURL(b *testing.B) {
	// tests lists the configs to measure.
	tests := []struct {
		name   string
		config Config
	}{
		{name: "webhook", config: Config{Host: "fluxer.com", BasePath: "api", WebhookID: testWebhookID, Token: testToken}},
		{
			name:   "API version and thread",
			config: Config{Host: "fluxer.com", BasePath: "api/v1", WebhookID: testWebhookID, Token: testToken, ThreadID: testThreadID},
		},
		{
			name:   "self-hosted instance",
			config: Config{Host: "chat.example.com:8080", BasePath: "api", WebhookID: testWebhookID, Token: testToken, DisableTLS: true},
		},
	}

	for i := range tests {
		tt := &tests[i]

		b.Run(tt.name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				if _, err := tt.config.postURL(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkSendContext measures a send. The client answers without the
// network. The result is the work the service does around the request.
func BenchmarkSendContext(b *testing.B) {
	// tests lists the sends to measure.
	tests := []struct {
		params  *types.Params
		name    string
		message string
	}{
		{name: "short message", message: "12 GB copied"},
		{name: "title and name from params", message: "12 GB copied", params: &types.Params{"title": "Backup", "username": "Bot"}},
		{name: "message of one long part", message: strings.Repeat("word ", 600)},
		{name: "message of three parts", message: strings.Repeat("word ", 2000)},
	}

	for _, tt := range tests {
		b.Run(tt.name, func(b *testing.B) {
			service := newTestService(b, testServiceURL)
			service.SetHTTPClient(acceptingClient{})

			b.ReportAllocs()

			for b.Loop() {
				if err := service.SendContext(b.Context(), tt.message, tt.params); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

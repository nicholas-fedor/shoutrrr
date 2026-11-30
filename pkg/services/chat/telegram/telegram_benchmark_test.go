package telegram

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// acceptingClient answers every request with HTTP 200 and a sent message,
// without a network round trip.
type acceptingClient struct{}

// sentMessage is the Bot API's reply to a sendMessage request, as a bot
// posting to a supergroup gets it.
const sentMessage = `{"ok":true,"result":{"message_id":42,` +
	`"from":{"id":123456789,"is_bot":true,"first_name":"Alerts","username":"alerts_bot"},` +
	`"chat":{"id":-1001234567890,"title":"Operations","type":"supergroup"},` +
	`"date":1764500000,"text":"Message"}}`

// Do answers req with HTTP 200 and a sent message.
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
		Body:       io.NopCloser(strings.NewReader(sentMessage)),
		Request:    req,
	}, nil
}

// BenchmarkSend measures a send to one chat and to three chats. The client
// accepts every message, and the logger discards records.
func BenchmarkSend(b *testing.B) {
	// sends lists the service URL of each case.
	sends := []struct {
		name   string
		rawURL string
	}{
		{name: "one chat", rawURL: testServiceURL},
		{name: "three chats", rawURL: "telegram://12345:mock-token@telegram/?chats=channel-1,channel-2,channel-3"},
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

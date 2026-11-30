package telegram

import (
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestClientSendMessageURL verifies that a client sends a message to the
// sendMessage URL of its Bot API server, or of https://api.telegram.org when
// it has none.
func TestClientSendMessageURL(t *testing.T) {
	t.Parallel()

	// tests lists clients with the URL each should post to.
	tests := []struct {
		client  Client
		name    string
		wantURL string
	}{
		{name: "own server", client: Client{token: "12345:mock-token", apiURL: "https://bot.example.com"}, wantURL: "https://bot.example.com/bot12345:mock-token/sendMessage"},
		{name: "default server", client: Client{token: "12345:mock-token"}, wantURL: "https://api.telegram.org/bot12345:mock-token/sendMessage"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var gotURL string

			client := tt.client
			client.httpClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				gotURL = req.URL.String()

				return newResponse(req, http.StatusOK, `{"ok":true,"result":{"message_id":1}}`), nil
			})}

			message, err := client.SendMessageContext(t.Context(), &SendMessagePayload{ID: "channel-1", Text: "Message"})
			require.NoError(t, err)
			assert.Equal(t, int64(1), message.MessageID)
			assert.Equal(t, tt.wantURL, gotURL)
		})
	}
}

// TestClientGetUpdates verifies the getUpdates request body. Nil allowed
// updates leave the parameter out, which the Bot API reads as keeping the
// previous setting. An empty list is sent, because it asks for the default
// update types.
func TestClientGetUpdates(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		allowedUpdates []string
		wantBody       string
	}{
		{
			name:           "nil keeps the previous setting",
			allowedUpdates: nil,
			wantBody:       `{"offset":3,"limit":10,"timeout":5}`,
		},
		{
			name:           "empty list asks for the default types",
			allowedUpdates: []string{},
			wantBody:       `{"allowed_updates":[],"offset":3,"limit":10,"timeout":5}`,
		},
		{
			name:           "listed types",
			allowedUpdates: []string{"message"},
			wantBody:       `{"allowed_updates":["message"],"offset":3,"limit":10,"timeout":5}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var body string

			client := &Client{
				httpClient: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
					data, err := io.ReadAll(req.Body)
					if err != nil {
						return nil, err
					}

					body = string(data)

					return newResponse(req, http.StatusOK, `{"ok":true,"result":[]}`), nil
				})},
				token:  "12345:mock-token",
				apiURL: "",
			}

			updates, err := client.GetUpdates(3, 10, 5, tt.allowedUpdates)
			require.NoError(t, err)
			assert.Empty(t, updates)
			assert.JSONEq(t, tt.wantBody, body)
		})
	}
}

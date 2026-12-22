package telegram

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
)

// TestAPIClientGetUpdates verifies the getUpdates request body. Nil allowed
// updates leave the parameter out, which the Bot API reads as keeping the
// previous setting. An empty list is sent, because it asks for the default
// update types.
func TestAPIClientGetUpdates(t *testing.T) {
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

			client := &apiClient{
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

			updates, err := client.getUpdates(3, 10, 5, tt.allowedUpdates)
			require.NoError(t, err)
			assert.Empty(t, updates)
			assert.JSONEq(t, tt.wantBody, body)
		})
	}
}

// TestAPIClientCutOffReply verifies that a method whose result the caller needs
// fails when its success reply breaks off, unlike a send.
func TestAPIClientCutOffReply(t *testing.T) {
	t.Parallel()

	client := &apiClient{
		httpClient: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			res := newResponse(req, http.StatusOK, "")
			res.Body = io.NopCloser(io.MultiReader(strings.NewReader(`{"ok":true,"result":`), iotest.ErrReader(io.ErrUnexpectedEOF)))

			return res, nil
		})},
		token:  "12345:mock-token",
		apiURL: "",
	}

	user, err := client.getMe()
	require.ErrorIs(t, err, httpbody.ErrReadFailed)
	assert.Nil(t, user)

	updates, err := client.getUpdates(0, 1, 0, nil)
	require.ErrorIs(t, err, httpbody.ErrReadFailed)
	assert.Nil(t, updates)
}

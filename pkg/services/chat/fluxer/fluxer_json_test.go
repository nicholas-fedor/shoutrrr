package fluxer

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestWebhookPayloadEncode verifies the request body of a message. The name
// and the avatar are left out unless they are set. The webhook's own then
// apply.
func TestWebhookPayloadEncode(t *testing.T) {
	t.Parallel()

	// tests lists payloads with the JSON each one encodes to.
	tests := []struct {
		name    string
		want    string
		payload webhookPayload
	}{
		{name: "content alone", payload: webhookPayload{Content: "backup ok"}, want: `{"content":"backup ok"}`},
		{
			name:    "name and avatar",
			payload: webhookPayload{Content: "backup ok", Username: "Backup Bot", AvatarURL: "https://img.example.com/a.png"},
			want:    `{"content":"backup ok","username":"Backup Bot","avatar_url":"https://img.example.com/a.png"}`,
		},
		{
			name:    "characters that JSON escapes",
			payload: webhookPayload{Content: "a \"quoted\" line\nand <b>markup</b>"},
			want:    `{"content":"a \"quoted\" line\nand <b>markup</b>"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, string(tt.payload.encode()))
		})
	}
}

// TestStatusError verifies the error for a reply with an error status. It
// names the status, Fluxer's error code, and the fields that failed. It quotes
// no message, since Fluxer's messages follow the request's locale.
func TestStatusError(t *testing.T) {
	t.Parallel()

	// tests lists error replies with the error text each one gives.
	tests := []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{
			name:   "unknown webhook",
			status: http.StatusNotFound,
			body:   `{"code":"UNKNOWN_WEBHOOK","message":"Unknown webhook."}`,
			want:   "server returned unexpected status: 404 Not Found: UNKNOWN_WEBHOOK",
		},
		{
			name:   "one failed field",
			status: http.StatusBadRequest,
			body: `{"code":"INVALID_FORM_BODY","message":"Invalid form body.","errors":[` +
				`{"path":"content","message":"Text must not exceed 4,000 characters.","code":"CONTENT_EXCEEDS_MAX_LENGTH"}]}`,
			want: "server returned unexpected status: 400 Bad Request: INVALID_FORM_BODY (content: CONTENT_EXCEEDS_MAX_LENGTH)",
		},
		{
			name:   "two failed fields, one without a code",
			status: http.StatusBadRequest,
			body: `{"code":"INVALID_FORM_BODY","errors":[` +
				`{"path":"username","code":"WEBHOOK_NAME_LENGTH_INVALID"},{"path":"embeds.0.title","message":"Too long."}]}`,
			want: "server returned unexpected status: 400 Bad Request: " +
				"INVALID_FORM_BODY (username: WEBHOOK_NAME_LENGTH_INVALID, embeds.0.title)",
		},
		{
			name:   "more failed fields than an error names",
			status: http.StatusBadRequest,
			body: `{"code":"INVALID_FORM_BODY","errors":[{"path":"a","code":"A"},{"path":"b","code":"B"},` +
				`{"path":"c","code":"C"},{"path":"d","code":"D"},{"path":"e","code":"E"},{"path":"f","code":"F"}]}`,
			want: "server returned unexpected status: 400 Bad Request: INVALID_FORM_BODY (a: A, b: B, c: C, d: D, e: E)",
		},
		{
			name:   "rate limited",
			status: http.StatusTooManyRequests,
			body:   `{"code":"RATE_LIMITED","message":"You're being rate limited.","global":false,"retry_after":0.428}`,
			want:   "server returned unexpected status: 429 Too Many Requests: RATE_LIMITED",
		},
		{
			name:   "failed fields without a code",
			status: http.StatusBadRequest,
			body:   `{"errors":[{"path":"content","code":"CONTENT_EXCEEDS_MAX_LENGTH"}]}`,
			want:   "server returned unexpected status: 400 Bad Request: (content: CONTENT_EXCEEDS_MAX_LENGTH)",
		},
		{
			name:   "malformed entries among failed fields",
			status: http.StatusBadRequest,
			body: `{"code":"INVALID_FORM_BODY","errors":[5,{"path":"content","code":"CONTENT_EXCEEDS_MAX_LENGTH"},` +
				`{"path":7},"text",{"path":"username","code":"WEBHOOK_NAME_LENGTH_INVALID"}]}`,
			want: "server returned unexpected status: 400 Bad Request: " +
				"INVALID_FORM_BODY (content: CONTENT_EXCEEDS_MAX_LENGTH, username: WEBHOOK_NAME_LENGTH_INVALID)",
		},
		{
			name:   "errors of another shape",
			status: http.StatusBadRequest,
			body:   `{"code":"INVALID_FORM_BODY","errors":{"content":{"_errors":[{"code":"BASE_TYPE_MAX_LENGTH"}]}}}`,
			want:   "server returned unexpected status: 400 Bad Request: INVALID_FORM_BODY",
		},
		{
			name:   "code that is not a name",
			status: http.StatusBadRequest,
			body:   `{"code":"<script>alert(1)</script>","errors":[{"path":"a b","code":"A"},{"path":"content","code":"line\nbreak"}]}`,
			want:   "server returned unexpected status: 400 Bad Request: (content)",
		},
		{
			name:   "code longer than an error quotes",
			status: http.StatusBadRequest,
			body:   `{"code":"` + strings.Repeat("A", maxNameLength+1) + `"}`,
			want:   "server returned unexpected status: 400 Bad Request",
		},
		{
			name:   "code of the longest length",
			status: http.StatusBadRequest,
			body:   `{"code":"` + strings.Repeat("A", maxNameLength) + `"}`,
			want:   "server returned unexpected status: 400 Bad Request: " + strings.Repeat("A", maxNameLength),
		},
		{
			name:   "JSON without a code",
			status: http.StatusInternalServerError,
			body:   `{"message":"SECRET details"}`,
			want:   "server returned unexpected status: 500 Internal Server Error",
		},
		{
			name:   "error page",
			status: http.StatusBadGateway,
			body:   "<html><body>Bad Gateway</body></html>",
			want:   "server returned unexpected status: 502 Bad Gateway",
		},
		{
			name:   "empty body",
			status: http.StatusServiceUnavailable,
			body:   "",
			want:   "server returned unexpected status: 503 Service Unavailable",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, testPostURL, http.NoBody)
			err := statusError(req, &http.Response{StatusCode: tt.status, Body: io.NopCloser(strings.NewReader(tt.body))}, &Config{})

			require.ErrorIs(t, err, ErrUnexpectedStatus)
			assert.EqualError(t, err, tt.want)
		})
	}
}

// TestStatusErrorUnreadableReply verifies that the error of a reply that breaks
// off names the status and wraps the read error. It leaves out the code that was
// read before the break.
func TestStatusErrorUnreadableReply(t *testing.T) {
	t.Parallel()

	body := io.MultiReader(strings.NewReader(`{"code":"UNKNOWN_WEBHOOK"`), iotest.ErrReader(errTransport))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, testPostURL, http.NoBody)
	err := statusError(req, &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(body)}, &Config{})

	require.ErrorIs(t, err, ErrUnexpectedStatus)
	require.ErrorIs(t, err, errTransport)
	require.ErrorContains(t, err, "server returned unexpected status: 404 Not Found: ")
	assert.NotContains(t, err.Error(), "UNKNOWN_WEBHOOK")
}

// TestIsName verifies which texts from a reply an error may quote.
func TestIsName(t *testing.T) {
	t.Parallel()

	// tests lists texts with whether each may be quoted.
	tests := map[string]bool{
		"UNKNOWN_WEBHOOK": true, "embeds.0.title": true, "content": true, "root": true, "a-b": true,
		"": false, "a b": false, "a\nb": false, "a:b": false, "<b>": false, "ä": false, "a/b": false, "a,b": false,
		strings.Repeat("a", maxNameLength):   true,
		strings.Repeat("a", maxNameLength+1): false,
	}

	for text, want := range tests {
		assert.Equal(t, want, isName(text), text)
	}
}

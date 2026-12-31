package discord

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/chat/discord/mocks"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// roundTripFunc adapts a function to [http.RoundTripper].
type roundTripFunc func(*http.Request) (*http.Response, error)

// mockTemporaryError is a [net.Error] that reports itself as temporary.
type mockTemporaryError struct{}

// mockTimeoutError is a [net.Error] that reports itself as a timeout.
type mockTimeoutError struct{}

// trackedBody is a response body that records whether it was read to its end
// before it was closed, and how often it was closed.
type trackedBody struct {
	// Reader supplies the body.
	*strings.Reader

	// drainedAtClose is true when Close found nothing left to read.
	drainedAtClose bool
	// closes counts the calls of Close.
	closes int
}

// slowCloseBody is a response body that takes a while to close.
type slowCloseBody struct {
	// Reader supplies the body.
	io.Reader

	// delay is how long Close takes.
	delay time.Duration
}

// formPart is one part of a multipart form, with its headers and content.
type formPart struct {
	// header holds the part's headers.
	header textproto.MIMEHeader
	// body is the part's content.
	body string
}

// RoundTrip calls f with the request.
//
// Parameters:
//   - req: the outgoing request.
//
// Returns:
//   - *http.Response: the response f returns.
//   - error: the transport error f returns.
func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// Error returns the error message.
//
// Returns:
//   - string: the message.
func (m *mockTemporaryError) Error() string { return "temporary error" }

// Temporary reports that the error is temporary.
//
// Returns:
//   - bool: true.
func (m *mockTemporaryError) Temporary() bool { return true }

// Timeout reports that the error is not a timeout.
//
// Returns:
//   - bool: false.
func (m *mockTemporaryError) Timeout() bool { return false }

// Error returns the error message.
//
// Returns:
//   - string: the message.
func (m *mockTimeoutError) Error() string { return "timeout error" }

// Temporary reports that the error is not temporary.
//
// Returns:
//   - bool: false.
func (m *mockTimeoutError) Temporary() bool { return false }

// Timeout reports that the error is a timeout.
//
// Returns:
//   - bool: true.
func (m *mockTimeoutError) Timeout() bool { return true }

// Close records the call and whether the body was read to its end first.
//
// Returns:
//   - error: always nil.
func (b *trackedBody) Close() error {
	b.drainedAtClose = b.Len() == 0
	b.closes++

	return nil
}

// Close waits for the body's delay.
//
// Returns:
//   - error: always nil.
func (b slowCloseBody) Close() error {
	time.Sleep(b.delay)

	return nil
}

// statusResponse returns a response with the given status, headers, and an
// empty body.
//
// Parameters:
//   - status: the HTTP status code.
//   - header: the response headers, or nil for none.
//
// Returns:
//   - *http.Response: the response.
func statusResponse(status int, header http.Header) *http.Response {
	if header == nil {
		header = http.Header{}
	}

	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Header:     header,
		Body:       io.NopCloser(strings.NewReader("")),
	}
}

// stalledResponse returns a response whose body never arrives. A read of the
// body ends only with the request's context, since a client may leave a read
// blocked when the body is closed.
//
// Parameters:
//   - req: the request that the response answers.
//   - status: the HTTP status code.
//   - length: the body length that the response declares, or -1 for none.
//
// Returns:
//   - *http.Response: the response.
func stalledResponse(req *http.Request, status int, length int64) *http.Response {
	body, writer := io.Pipe()

	context.AfterFunc(req.Context(), func() { _ = writer.CloseWithError(req.Context().Err()) })

	res := statusResponse(status, nil)
	res.Body = io.NopCloser(body)
	res.ContentLength = length

	return res
}

// newJSONRequest returns a JSON POST to a webhook with a small payload, whose body a
// retry can replay. The webhook token is SECRETtoken.
//
// Parameters:
//   - tb: the test that owns the request.
//   - ctx: the context of the request.
//
// Returns:
//   - *http.Request: the request.
func newJSONRequest(tb testing.TB, ctx context.Context) *http.Request {
	tb.Helper()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, HooksBaseURL+"/123456789/SECRETtoken?wait=true", strings.NewReader(`{"content":"test"}`))
	require.NoError(tb, err)

	return req
}

// newRecordingSleeper returns a mock sleeper that expects exactly calls waits
// and records their durations in order.
//
// Parameters:
//   - t: the test that owns the mock.
//   - calls: the number of waits to expect.
//
// Returns:
//   - *mocks.MockSleeper: the sleeper.
//   - *[]time.Duration: the recorded waits, in order.
func newRecordingSleeper(t *testing.T, calls int) (*mocks.MockSleeper, *[]time.Duration) {
	t.Helper()

	var waits []time.Duration

	sleeper := mocks.NewMockSleeper(t)
	sleeper.EXPECT().Sleep(mock.Anything).Run(func(d time.Duration) {
		waits = append(waits, d)
	}).Return().Times(calls)

	return sleeper, &waits
}

// TestNewDefaultHTTPClient verifies the default client's timeout.
func TestNewDefaultHTTPClient(t *testing.T) {
	t.Parallel()

	client := NewDefaultHTTPClient()

	require.NotNil(t, client.client)
	assert.Equal(t, 30*time.Second, client.client.Timeout)
}

// TestDefaultHTTPClientDo verifies that the default client returns the response
// and wraps a transport error.
func TestDefaultHTTPClientDo(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		client := NewDefaultHTTPClient()
		client.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("success"))}, nil
		})

		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", http.NoBody)
		require.NoError(t, err)

		resp, err := client.Do(req)
		require.NoError(t, err)

		defer func() { _ = resp.Body.Close() }()

		assert.Equal(t, http.StatusOK, resp.StatusCode)

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Equal(t, "success", string(body))
	})

	t.Run("transport error", func(t *testing.T) {
		t.Parallel()

		errNetwork := errors.New("network error")

		client := NewDefaultHTTPClient()
		client.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, errNetwork
		})

		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", http.NoBody)
		require.NoError(t, err)

		_, err = client.Do(req)
		require.ErrorIs(t, err, errNetwork)
		assert.Contains(t, err.Error(), "performing HTTP request")
	})

	t.Run("zero value", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://example.com", http.NoBody)
		require.NoError(t, err)

		_, err = (&DefaultHTTPClient{}).Do(req)
		require.ErrorIs(t, err, context.Canceled)
	})
}

// TestNewMultipartRequest verifies that the multipart request is a POST
// whose form holds the payload as its first part and then a part for each
// file, in order, with the exact headers and content of each part. The body's
// length is set on the request.
func TestNewMultipartRequest(t *testing.T) {
	t.Parallel()

	payloadPart := formPart{
		header: textproto.MIMEHeader{"Content-Disposition": {`form-data; name="payload_json"`}},
		body:   `{"content":"test message"}`,
	}

	// filePart returns the form part of a file at an index.
	filePart := func(index int, name, body string) formPart {
		return formPart{
			header: textproto.MIMEHeader{
				"Content-Disposition": {fmt.Sprintf(`form-data; name="files[%d]"; filename=%q`, index, name)},
				"Content-Type":        {"application/octet-stream"},
			},
			body: body,
		}
	}

	// tests lists files with the form parts the body should hold.
	tests := []struct {
		name  string
		files []types.File
		want  []formPart
	}{
		{
			name:  "with two files",
			files: []types.File{{Name: "a.txt", Data: []byte("first")}, {Name: "b.log", Data: []byte("second")}},
			want:  []formPart{payloadPart, filePart(0, "a.txt", "first"), filePart(1, "b.log", "second")},
		},
		{name: "without files", files: []types.File{}, want: []formPart{payloadPart}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req, err := newMultipartRequest(t.Context(), testWebhookURL, &webhookPayload{Content: "test message"}, tt.files)
			require.NoError(t, err)

			assert.Equal(t, http.MethodPost, req.Method)
			assert.Equal(t, testWebhookURL, req.URL.String())

			mediaType, params, err := mime.ParseMediaType(req.Header.Get("Content-Type"))
			require.NoError(t, err)
			assert.Equal(t, "multipart/form-data", mediaType)

			body, err := io.ReadAll(req.Body)
			require.NoError(t, err)
			assert.Equal(t, int64(len(body)), req.ContentLength)

			assert.Equal(t, tt.want, readFormParts(t, body, params["boundary"]))
		})
	}
}

// readFormParts reads every part of a multipart form in order.
//
// Parameters:
//   - t: the test.
//   - body: the form.
//   - boundary: the form's boundary.
//
// Returns:
//   - []formPart: the parts.
func readFormParts(t *testing.T, body []byte, boundary string) []formPart {
	t.Helper()

	reader := multipart.NewReader(bytes.NewReader(body), boundary)

	var parts []formPart

	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			return parts
		}

		require.NoError(t, err)

		content, err := io.ReadAll(part)
		require.NoError(t, err)

		parts = append(parts, formPart{header: part.Header, body: string(content)})
	}
}

// TestSendWithRetryResults verifies the result of a single attempt for
// success, error status, nil response, and transport error.
func TestSendWithRetryResults(t *testing.T) {
	t.Parallel()

	// tests lists the client's single reply with the error the send should
	// produce. wantText is checked when set.
	tests := []struct {
		name     string
		resp     *http.Response
		err      error
		wantErr  error
		wantText string
	}{
		{name: "no content", resp: statusResponse(http.StatusNoContent, nil)},
		{name: "OK", resp: statusResponse(http.StatusOK, nil)},
		{name: "bad request", resp: statusResponse(http.StatusBadRequest, nil), wantText: "unexpected response status code"},
		{name: "nil response", wantErr: ErrUnknownAPIError},
		{name: "transport error", err: http.ErrHandlerTimeout, wantErr: http.ErrHandlerTimeout, wantText: "making HTTP POST request"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := mocks.NewMockHTTPClient(t)
			client.EXPECT().Do(mock.Anything).Return(tt.resp, tt.err).Once()

			_, err := sendWithRetry(t.Context(), newJSONRequest(t, t.Context()), client, mocks.NewMockSleeper(t), nil)

			if tt.wantErr == nil && tt.wantText == "" {
				require.NoError(t, err)

				return
			}

			require.Error(t, err)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			}

			if tt.wantText != "" {
				assert.Contains(t, err.Error(), tt.wantText)
			}
		})
	}
}

// TestSendWithRetryReadsReply verifies that a successful reply's body, the
// message Discord created, is read to its end before it is closed, so the
// connection can carry the next batch.
func TestSendWithRetryReadsReply(t *testing.T) {
	t.Parallel()

	body := &trackedBody{Reader: strings.NewReader(`{"id":"1","content":"Test message"}`), drainedAtClose: false}
	client := mocks.NewMockHTTPClient(t)
	client.EXPECT().Do(mock.Anything).Return(&http.Response{
		StatusCode: http.StatusOK,
		Status:     "200 OK",
		Body:       body,
	}, nil).Once()

	_, err := sendWithRetry(t.Context(), newJSONRequest(t, t.Context()), client, mocks.NewMockSleeper(t), nil)
	require.NoError(t, err)

	assert.True(t, body.drainedAtClose, "the body is read to its end before it is closed")
}

// TestSendWithRetryReadsRetriedReply verifies that a rate-limited or failed
// reply's body is read to its end and closed without waiting for the retry, so
// the retry can reuse the connection.
func TestSendWithRetryReadsRetriedReply(t *testing.T) {
	t.Parallel()

	// tests lists the retried statuses with a body each.
	tests := []struct {
		name   string
		body   string
		status int
	}{
		{name: "rate limited", status: http.StatusTooManyRequests, body: `{"message":"You are being rate limited.","retry_after":0.5,"global":false}`},
		{name: "server error", status: http.StatusBadGateway, body: "<html>Bad Gateway</html>"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				body := &trackedBody{Reader: strings.NewReader(tt.body), drainedAtClose: false}
				client := mocks.NewMockHTTPClient(t)
				client.EXPECT().Do(mock.Anything).Return(&http.Response{
					StatusCode: tt.status,
					Status:     http.StatusText(tt.status),
					Header:     http.Header{},
					Body:       body,
				}, nil).Once()
				client.EXPECT().Do(mock.Anything).Return(statusResponse(http.StatusNoContent, nil), nil).Once()

				sleeper := mocks.NewMockSleeper(t)
				sleeper.EXPECT().Sleep(mock.Anything).Run(func(time.Duration) {
					synctest.Wait()
					assert.True(t, body.drainedAtClose, "the body is read to its end and closed during the wait")
				}).Return().Once()

				_, err := sendWithRetry(t.Context(), newJSONRequest(t, t.Context()), client, sleeper, nil)
				require.NoError(t, err)
			})
		})
	}
}

// TestSendWithRetryMayHaveCreated verifies when a send reports that its
// request may have created a message.
//
// A success, a transport failure after the dial, and a client that answers
// with neither a response nor an error may have. So may any attempt that got
// a server error other than 502, even when a later attempt fails otherwise.
// An error status, 502s until the retries run out, a rate limit that cannot
// be waited out, a failed dial, and a request that cannot be built created
// nothing.
func TestSendWithRetryMayHaveCreated(t *testing.T) {
	t.Parallel()

	refused := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connect: connection refused")}

	// respond answers every request with a fresh response of status.
	respond := func(status int, header http.Header) func(*http.Request) (*http.Response, error) {
		return func(*http.Request) (*http.Response, error) {
			return statusResponse(status, header), nil
		}
	}

	// tests lists the client's answers with the sleeps they need and the
	// result to expect.
	tests := []struct {
		name   string
		expect func(client *mocks.MockHTTPClient)
		sleeps int
		want   bool
	}{
		{
			name: "success",
			expect: func(c *mocks.MockHTTPClient) {
				c.EXPECT().Do(mock.Anything).RunAndReturn(respond(http.StatusNoContent, nil)).Once()
			},
			want: true,
		},
		{
			name: "transport failure after the dial",
			expect: func(c *mocks.MockHTTPClient) {
				c.EXPECT().Do(mock.Anything).Return(nil, errors.New("connection lost")).Once()
			},
			want: true,
		},
		{
			name: "client without a response or an error",
			expect: func(c *mocks.MockHTTPClient) {
				c.EXPECT().Do(mock.Anything).Return(nil, nil).Once()
			},
			want: true,
		},
		{
			name: "error status",
			expect: func(c *mocks.MockHTTPClient) {
				c.EXPECT().Do(mock.Anything).RunAndReturn(respond(http.StatusBadRequest, nil)).Once()
			},
		},
		{
			name: "rate limit that cannot be waited out",
			expect: func(c *mocks.MockHTTPClient) {
				c.EXPECT().Do(mock.Anything).RunAndReturn(respond(http.StatusTooManyRequests, http.Header{"Retry-After": {"600"}})).Once()
			},
		},
		{
			name: "server errors until the retries run out",
			expect: func(c *mocks.MockHTTPClient) {
				c.EXPECT().Do(mock.Anything).RunAndReturn(respond(http.StatusServiceUnavailable, nil)).Times(maxRetries + 1)
			},
			sleeps: maxRetries,
			want:   true,
		},
		{
			name: "no gateway until the retries run out",
			expect: func(c *mocks.MockHTTPClient) {
				c.EXPECT().Do(mock.Anything).RunAndReturn(respond(http.StatusBadGateway, nil)).Times(maxRetries + 1)
			},
			sleeps: maxRetries,
		},
		{
			name: "server error, then an error status",
			expect: func(c *mocks.MockHTTPClient) {
				c.EXPECT().Do(mock.Anything).RunAndReturn(respond(http.StatusInternalServerError, nil)).Once()
				c.EXPECT().Do(mock.Anything).RunAndReturn(respond(http.StatusBadRequest, nil)).Once()
			},
			sleeps: 1,
			want:   true,
		},
		{
			name: "server error, then a failed dial",
			expect: func(c *mocks.MockHTTPClient) {
				c.EXPECT().Do(mock.Anything).RunAndReturn(respond(http.StatusInternalServerError, nil)).Once()
				c.EXPECT().Do(mock.Anything).Return(nil, refused).Times(4)
			},
			sleeps: 4,
			want:   true,
		},
		{
			name: "server error, then a rate limit that cannot be waited out",
			expect: func(c *mocks.MockHTTPClient) {
				c.EXPECT().Do(mock.Anything).RunAndReturn(respond(http.StatusInternalServerError, nil)).Once()
				c.EXPECT().Do(mock.Anything).RunAndReturn(respond(http.StatusTooManyRequests, http.Header{"Retry-After": {"600"}})).Once()
			},
			sleeps: 1,
			want:   true,
		},
		{
			name: "no gateway, then an error status",
			expect: func(c *mocks.MockHTTPClient) {
				c.EXPECT().Do(mock.Anything).RunAndReturn(respond(http.StatusBadGateway, nil)).Once()
				c.EXPECT().Do(mock.Anything).RunAndReturn(respond(http.StatusBadRequest, nil)).Once()
			},
			sleeps: 1,
		},
		{
			name:   "failed dial",
			expect: func(c *mocks.MockHTTPClient) { c.EXPECT().Do(mock.Anything).Return(nil, refused).Times(4) },
			sleeps: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := mocks.NewMockHTTPClient(t)
			tt.expect(client)

			sleeper := mocks.NewMockSleeper(t)
			if tt.sleeps > 0 {
				sleeper.EXPECT().Sleep(mock.Anything).Return().Times(tt.sleeps)
			}

			mayHaveCreated, _ := sendWithRetry(t.Context(), newJSONRequest(t, t.Context()), client, sleeper, nil)
			assert.Equal(t, tt.want, mayHaveCreated)
		})
	}
}

// TestErrorBodyReason verifies that Discord's error message is quoted on one line
// without the webhook token. A message with nothing printable gives no reason.
func TestErrorBodyReason(t *testing.T) {
	t.Parallel()

	// tests lists messages with the reason each gives.
	tests := []struct {
		name    string
		message string
		want    string
	}{
		{name: "plain", message: "Unknown Webhook", want: "Unknown Webhook"},
		{name: "empty", message: "", want: ""},
		{name: "only spaces and control characters", message: " \n\t\x07 ", want: ""},
		{name: "webhook token", message: "Unknown Webhook SECRETtoken", want: "Unknown Webhook [redacted]"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, errorBody{RetryAfter: nil, Errors: nil, Code: nil, Message: tt.message}.reason(newJSONRequest(t, t.Context())))
		})
	}
}

// TestErrorBodyReasonFields verifies that a reason names the invalid fields of
// a Discord errors object after the message and code.
//
// The first three cases are the array, object, and request errors from
// Discord's Error Messages reference. The others cover several errors, the
// limit of five, and parts of the object that do not have Discord's shape,
// which are skipped while the rest is kept. Invalid UTF-8, which the body
// allows, ends the list after the fields before it. Discord's per-field
// messages are never quoted.
func TestErrorBodyReasonFields(t *testing.T) {
	t.Parallel()

	const invalid = "Invalid Form Body (code 50035)"

	// tests lists error bodies with the reason each gives.
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "array error",
			body: `{"code": 50035, "errors": {"activities": {"0": {"platform": {"_errors": [{"code": "BASE_TYPE_CHOICES", "message": "Value must be one of ('desktop', 'android', 'ios')."}]}, "type": {"_errors": [{"code": "BASE_TYPE_CHOICES", "message": "Value must be one of (0, 1, 2, 3, 4, 5)."}]}}}}, "message": "Invalid Form Body"}`,
			want: invalid + ": activities.0.platform: BASE_TYPE_CHOICES, activities.0.type: BASE_TYPE_CHOICES",
		},
		{
			name: "object error",
			body: `{"code": 50035, "errors": {"access_token": {"_errors": [{"code": "BASE_TYPE_REQUIRED", "message": "This field is required"}]}}, "message": "Invalid Form Body"}`,
			want: invalid + ": access_token: BASE_TYPE_REQUIRED",
		},
		{
			name: "request error",
			body: `{"code": 50035, "message": "Invalid Form Body", "errors": {"_errors": [{"code": "APPLICATION_COMMAND_TOO_LARGE", "message": "Command exceeds maximum size (8000)"}]}}`,
			want: invalid + ": APPLICATION_COMMAND_TOO_LARGE",
		},
		{
			name: "several errors for one field",
			body: `{"code": 50035, "message": "Invalid Form Body", "errors": {"content": {"_errors": [{"code": "A"}, {"code": "B"}]}}}`,
			want: invalid + ": content: A, content: B",
		},
		{
			name: "more than five errors",
			body: `{"code": 50035, "message": "Invalid Form Body", "errors": {"a": {"_errors": [{"code": "A1"}, {"code": "A2"}, {"code": "A3"}]}, "b": {"_errors": [{"code": "B1"}, {"code": "B2"}, {"code": "B3"}]}}}`,
			want: invalid + ": a: A1, a: A2, a: A3, b: B1, b: B2",
		},
		{
			name: "errors that are null",
			body: `{"code": 50035, "message": "Invalid Form Body", "errors": null}`,
			want: invalid,
		},
		{
			name: "errors that are a list",
			body: `{"code": 50035, "message": "Invalid Form Body", "errors": [{"code": "A"}]}`,
			want: invalid,
		},
		{
			name: "member that is not an object",
			body: `{"code": 50035, "message": "Invalid Form Body", "errors": {"content": 5, "embeds": {"0": {"title": {"_errors": [{"code": "BASE_TYPE_REQUIRED"}]}}}}}`,
			want: invalid + ": embeds.0.title: BASE_TYPE_REQUIRED",
		},
		{
			name: "_errors that is not a list of objects",
			body: `{"code": 50035, "message": "Invalid Form Body", "errors": {"content": {"_errors": "x"}, "username": {"_errors": [{"code": 5}]}, "embeds": {"_errors": [{"code": "MAX_EMBEDS"}]}}}`,
			want: invalid + ": embeds: MAX_EMBEDS",
		},
		{
			name: "invalid UTF-8 ends the list",
			body: `{"code": 50035, "message": "Invalid Form Body", "errors": {"a": {"_errors": [{"code": "A"}]}, "b` + "\xff" + `": {"_errors": [{"code": "B"}]}}}`,
			want: invalid + ": a: A",
		},
		{
			name: "malformed entries among valid ones",
			body: `{"code": 50035, "message": "Invalid Form Body", "errors": {"content": {"_errors": [{"code": 5}, {"code": "BASE_TYPE_REQUIRED"}, "x", {"code": "BASE_TYPE_MAX_LENGTH"}]}}}`,
			want: invalid + ": content: BASE_TYPE_REQUIRED, content: BASE_TYPE_MAX_LENGTH",
		},
		{
			name: "entry without a code",
			body: `{"code": 50035, "message": "Invalid Form Body", "errors": {"content": {"_errors": [{"message": "Must be 2000 or fewer in length."}, {"code": "BASE_TYPE_MAX_LENGTH"}]}}}`,
			want: invalid + ": content: BASE_TYPE_MAX_LENGTH",
		},
		{
			name: "path and code with characters that are not printable",
			body: `{"code": 50035, "message": "Invalid Form Body", "errors": {"con\ntent": {"_errors": [{"code": "BASE\tTYPE"}]}}}`,
			want: invalid + ": con tent: BASE TYPE",
		},
		{
			name: "long list",
			body: `{"code": 50035, "message": "Invalid Form Body", "errors": {"` + strings.Repeat("p", 600) + `": {"_errors": [{"code": "X"}]}}}`,
			want: invalid + ": " + strings.Repeat("p", 494) + " [...]",
		},
		{
			name: "webhook token as a field",
			body: `{"message": "Invalid Form Body", "code": 50035, "errors": {"SECRETtoken": {"_errors": [{"code": "UNKNOWN_FIELD"}]}}}`,
			want: "Invalid Form Body (code 50035): [redacted]: UNKNOWN_FIELD",
		},
		{
			name: "no code",
			body: `{"message": "Invalid Form Body", "errors": {"content": {"_errors": [{"code": "BASE_TYPE_REQUIRED"}]}}}`,
			want: "Invalid Form Body: content: BASE_TYPE_REQUIRED",
		},
		{
			name: "errors without a message",
			body: `{"code": 50035, "errors": {"content": {"_errors": [{"code": "BASE_TYPE_REQUIRED"}]}}}`,
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var body errorBody

			require.NoError(t, httpbody.DecodeJSON(strings.NewReader(tt.body), &body), "the body decodes")

			assert.Equal(t, tt.want, body.reason(newJSONRequest(t, t.Context())))
		})
	}
}

// TestSendWithRetryRateLimitRetryAfter verifies that a 429 with Retry-After
// waits that long and then retries successfully.
func TestSendWithRetryRateLimitRetryAfter(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		client := mocks.NewMockHTTPClient(t)
		client.EXPECT().Do(mock.Anything).Return(statusResponse(http.StatusTooManyRequests, http.Header{"Retry-After": []string{"1"}}), nil).Once()
		client.EXPECT().Do(mock.Anything).Return(statusResponse(http.StatusNoContent, nil), nil).Once()

		sleeper := mocks.NewMockSleeper(t)
		sleeper.EXPECT().Sleep(time.Second).Return().Once()

		_, err := sendWithRetry(t.Context(), newJSONRequest(t, t.Context()), client, sleeper, nil)
		require.NoError(t, err)
	})
}

// TestSendWithRetryUntilMaxRetries verifies that persistent rate limits and
// server errors are retried with exponential backoff until ErrMaxRetries, with
// no wait after the last attempt.
func TestSendWithRetryUntilMaxRetries(t *testing.T) {
	t.Parallel()

	for _, status := range []int{http.StatusTooManyRequests, http.StatusInternalServerError} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				client := mocks.NewMockHTTPClient(t)
				client.EXPECT().Do(mock.Anything).RunAndReturn(func(*http.Request) (*http.Response, error) {
					return statusResponse(status, nil), nil
				}).Times(maxRetries + 1)

				sleeper, waits := newRecordingSleeper(t, maxRetries)

				_, err := sendWithRetry(t.Context(), newJSONRequest(t, t.Context()), client, sleeper, nil)
				require.ErrorIs(t, err, ErrMaxRetries)
				assert.Equal(t, []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}, *waits)
			})
		})
	}
}

// TestSendWithRetryRateLimitTooLong verifies that a Retry-After beyond the
// retry limit or the send deadline stops retrying with ErrRateLimited.
func TestSendWithRetryRateLimitTooLong(t *testing.T) {
	t.Parallel()

	// tests lists Retry-After values and send deadlines that the wait cannot
	// fit.
	tests := []struct {
		name       string
		retryAfter string
		deadline   time.Duration
	}{
		{name: "beyond the retry limit", retryAfter: "400"},
		{name: "beyond the send deadline", retryAfter: "65", deadline: 5 * time.Second},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				ctx := t.Context()

				if tt.deadline > 0 {
					var cancel context.CancelFunc

					ctx, cancel = context.WithTimeout(ctx, tt.deadline)
					defer cancel()
				}

				client := mocks.NewMockHTTPClient(t)
				client.EXPECT().Do(mock.Anything).Return(statusResponse(http.StatusTooManyRequests, http.Header{"Retry-After": []string{tt.retryAfter}}), nil).Once()

				// The sleeper has no expectations, so a wait fails the test.
				_, err := sendWithRetry(ctx, newJSONRequest(t, ctx), client, mocks.NewMockSleeper(t), nil)

				require.ErrorIs(t, err, ErrRateLimited)
				assert.Contains(t, err.Error(), "rate limited by Discord")
			})
		})
	}
}

// TestCheckRetry verifies that a retry may go ahead when attempts are left and
// its wait fits the retry limit and the context's deadline. Otherwise the error
// names the reason.
func TestCheckRetry(t *testing.T) {
	t.Parallel()

	// tests lists waits, attempts, and contexts with the error to expect, or nil
	// when the retry may go ahead.
	tests := []struct {
		name     string
		wait     time.Duration
		attempt  int
		context  func(context.Context) (context.Context, context.CancelFunc)
		wantErr  error
		wantText string
	}{
		{name: "normal wait", wait: time.Second},
		{name: "zero wait", wait: 0},
		{name: "last retry", wait: time.Second, attempt: maxRetries - 1},
		{name: "no attempts left", wait: time.Second, attempt: maxRetries, wantErr: ErrMaxRetries},
		{
			name: "wait within the deadline",
			wait: time.Second,
			context: func(ctx context.Context) (context.Context, context.CancelFunc) {
				return context.WithTimeout(ctx, time.Minute)
			},
		},
		{name: "wait beyond the retry limit", wait: 6 * time.Minute, wantErr: errRetryTooLate, wantText: "max retry timeout"},
		{
			name: "wait beyond the deadline",
			wait: 65 * time.Second,
			context: func(ctx context.Context) (context.Context, context.CancelFunc) {
				return context.WithTimeout(ctx, 5*time.Second)
			},
			wantErr:  errRetryTooLate,
			wantText: "send deadline",
		},
		{
			name: "expired context",
			wait: time.Second,
			context: func(ctx context.Context) (context.Context, context.CancelFunc) {
				return context.WithDeadline(ctx, time.Now().Add(-time.Second))
			},
			wantErr: context.DeadlineExceeded,
		},
		{
			name: "canceled context",
			wait: time.Second,
			context: func(ctx context.Context) (context.Context, context.CancelFunc) {
				ctx, cancel := context.WithCancel(ctx)
				cancel()

				return ctx, cancel
			},
			wantErr: context.Canceled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				ctx := t.Context()

				if tt.context != nil {
					var cancel context.CancelFunc

					ctx, cancel = tt.context(ctx)
					defer cancel()
				}

				err := checkRetry(ctx, tt.wait, tt.attempt, time.Now())

				require.ErrorIs(t, err, tt.wantErr)

				if tt.wantText != "" {
					assert.Contains(t, err.Error(), tt.wantText)
				}
			})
		})
	}
}

// TestSleepContext verifies that a context-aware sleeper stops when the context
// is canceled and that other sleepers are called with Sleep.
func TestSleepContext(t *testing.T) {
	t.Parallel()

	t.Run("real sleeper stops on cancel", func(t *testing.T) {
		t.Parallel()

		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			time.AfterFunc(10*time.Millisecond, cancel)

			start := time.Now()

			require.ErrorIs(t, sleepContext(ctx, RealSleeper{}, time.Minute), context.Canceled)
			assert.Equal(t, 10*time.Millisecond, time.Since(start))
		})
	})

	t.Run("sleeper without SleepContext", func(t *testing.T) {
		t.Parallel()

		sleeper := mocks.NewMockSleeper(t)
		sleeper.EXPECT().Sleep(time.Second).Return().Once()

		require.NoError(t, sleepContext(t.Context(), sleeper, time.Second))
	})
}

// TestWaitForRetry verifies the wait after a 429 or a server error. For a 429,
// Retry-After in whole seconds sets it. The body's retry_after in seconds sets
// it when the header is absent or invalid, such as a fraction. Exponential
// backoff applies when the body has no usable retry_after either, and to every
// server error. A wait beyond the retry limit and the last attempt fail
// without waiting.
func TestWaitForRetry(t *testing.T) {
	t.Parallel()

	const (
		limited     = http.StatusTooManyRequests
		serverError = http.StatusInternalServerError
	)

	// tests lists statuses, Retry-After values, bodies, and attempts with the
	// wait to expect, or the error when no wait should happen.
	tests := []struct {
		wantErr    error
		name       string
		retryAfter string
		body       string
		status     int
		attempt    int
		wantWait   time.Duration
	}{
		{name: "Retry-After", status: limited, retryAfter: "2", wantWait: 2 * time.Second},
		{name: "invalid Retry-After", status: limited, retryAfter: "invalid", wantWait: time.Second},
		{name: "fractional Retry-After", status: limited, retryAfter: "1.5", wantWait: time.Second},
		{name: "body retry_after", status: limited, body: `{"message":"You are being rate limited.","retry_after":2.5}`, wantWait: 2500 * time.Millisecond},
		{name: "header wins over body", status: limited, retryAfter: "1", body: `{"retry_after":2.5}`, wantWait: time.Second},
		{name: "fractional header falls back to body", status: limited, retryAfter: "1.5", body: `{"retry_after":3}`, wantWait: 3 * time.Second},
		{name: "zero body retry_after", status: limited, body: `{"retry_after":0}`},
		{name: "body without retry_after", status: limited, body: `{"message":"You are being rate limited."}`, wantWait: time.Second},
		{name: "null body retry_after", status: limited, body: `{"retry_after":null}`, wantWait: time.Second},
		{name: "negative body retry_after", status: limited, body: `{"retry_after":-1}`, wantWait: time.Second},
		{name: "invalid body", status: limited, body: "not json", wantWait: time.Second},
		{name: "body retry_after beyond the retry limit", status: limited, body: `{"retry_after":1e30}`, wantErr: ErrRateLimited},
		{name: "Retry-After beyond the retry limit", status: limited, retryAfter: "400", wantErr: ErrRateLimited},
		{name: "rate limit backoff", status: limited, attempt: 2, wantWait: 4 * time.Second},
		{name: "last rate limited attempt", status: limited, attempt: maxRetries, wantErr: ErrMaxRetries},
		{name: "server error", status: serverError, wantWait: time.Second},
		{name: "server error backoff", status: http.StatusBadGateway, attempt: 4, wantWait: 16 * time.Second},
		{name: "server error ignores Retry-After", status: serverError, retryAfter: "30", wantWait: time.Second},
		{name: "last server error attempt", status: serverError, attempt: maxRetries, wantErr: ErrMaxRetries},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			header := http.Header{}
			if tt.retryAfter != "" {
				header.Set("Retry-After", tt.retryAfter)
			}

			sleeper := mocks.NewMockSleeper(t)
			if tt.wantErr == nil {
				sleeper.EXPECT().Sleep(tt.wantWait).Return().Once()
			}

			res := statusResponse(tt.status, header)
			res.Body = io.NopCloser(strings.NewReader(tt.body))

			require.ErrorIs(t, waitForRetry(t.Context(), newJSONRequest(t, t.Context()), res, tt.attempt, time.Now(), sleeper), tt.wantErr)
		})
	}
}

// TestWaitForRetryLeavesBodyUnread verifies that a retry does not read a body of
// unknown length that it does not need, since a server could stall while sending
// it.
func TestWaitForRetryLeavesBodyUnread(t *testing.T) {
	t.Parallel()

	// tests lists replies whose wait does not depend on their body.
	tests := []struct {
		name   string
		status int
		header http.Header
	}{
		{name: "server error", status: http.StatusInternalServerError},
		{name: "rate limit with Retry-After", status: http.StatusTooManyRequests, header: http.Header{"Retry-After": {"1"}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			body := strings.NewReader(`{"message":"Try again"}`)
			res := statusResponse(tt.status, tt.header)
			res.Body = io.NopCloser(body)
			res.ContentLength = -1

			sleeper := mocks.NewMockSleeper(t)
			sleeper.EXPECT().Sleep(time.Second).Return().Once()

			require.NoError(t, waitForRetry(t.Context(), newJSONRequest(t, t.Context()), res, 0, time.Now(), sleeper))
			assert.Equal(t, body.Size(), int64(body.Len()), "the body was read")
		})
	}
}

// TestWaitForRetryClosesBodyOnce verifies that the body of a reply is closed
// once, whether it is read for the wait, read for the error, or not read.
func TestWaitForRetryClosesBodyOnce(t *testing.T) {
	t.Parallel()

	// tests lists replies and attempts with whether a retry follows.
	tests := []struct {
		name    string
		status  int
		header  http.Header
		attempt int
		retried bool
	}{
		{name: "server error", status: http.StatusInternalServerError, retried: true},
		{name: "last server error", status: http.StatusInternalServerError, attempt: maxRetries},
		{name: "rate limit with a wait in the body", status: http.StatusTooManyRequests, retried: true},
		{name: "last rate limit with a wait in the body", status: http.StatusTooManyRequests, attempt: maxRetries},
		{
			name:    "rate limit with Retry-After",
			status:  http.StatusTooManyRequests,
			header:  http.Header{"Retry-After": {"1"}},
			retried: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				body := &trackedBody{Reader: strings.NewReader(`{"message":"Try again","retry_after":1}`)}
				res := statusResponse(tt.status, tt.header)
				res.Body = body
				res.ContentLength = body.Size()

				sleeper := mocks.NewMockSleeper(t)
				if tt.retried {
					sleeper.EXPECT().Sleep(time.Second).Return().Once()
				}

				err := waitForRetry(t.Context(), newJSONRequest(t, t.Context()), res, tt.attempt, time.Now(), sleeper)
				assert.Equal(t, tt.retried, err == nil)

				synctest.Wait()
				assert.Equal(t, 1, body.closes)
				assert.True(t, body.drainedAtClose, "the connection cannot be reused")
			})
		})
	}
}

// TestWaitForRetryBrokenBody verifies that a rate limit whose body breaks off
// waits the backoff, as one that names no wait does.
func TestWaitForRetryBrokenBody(t *testing.T) {
	t.Parallel()

	res := statusResponse(http.StatusTooManyRequests, nil)
	res.Body = io.NopCloser(iotest.ErrReader(io.ErrUnexpectedEOF))
	res.ContentLength = -1

	sleeper := mocks.NewMockSleeper(t)
	sleeper.EXPECT().Sleep(time.Second).Return().Once()

	require.NoError(t, waitForRetry(t.Context(), newJSONRequest(t, t.Context()), res, 0, time.Now(), sleeper))
}

// TestWaitForRetrySlowClose verifies that a body that takes 6 seconds to close
// holds up a retry for 50 milliseconds at most and an error not at all. The send
// still uses what the body says.
func TestWaitForRetrySlowClose(t *testing.T) {
	t.Parallel()

	// tests lists replies and attempts with the total wait to expect, and the end
	// of the error's text when no retry follows.
	tests := []struct {
		name     string
		status   int
		attempt  int
		wantWait time.Duration
		wantText string
	}{
		{name: "server error", status: http.StatusInternalServerError, wantWait: 1050 * time.Millisecond},
		{name: "last server error", status: http.StatusInternalServerError, attempt: maxRetries, wantText: ": Try again"},
		{name: "rate limit with a wait in the body", status: http.StatusTooManyRequests, wantWait: 2 * time.Second},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				res := statusResponse(tt.status, nil)
				res.Body = slowCloseBody{Reader: strings.NewReader(`{"message":"Try again","retry_after":2}`), delay: 6 * time.Second}

				start := time.Now()
				err := waitForRetry(t.Context(), newJSONRequest(t, t.Context()), res, tt.attempt, start, nil)

				assert.Equal(t, tt.wantWait, time.Since(start))

				if tt.wantText == "" {
					require.NoError(t, err)
				} else {
					require.ErrorContains(t, err, tt.wantText)
				}

				// The close ends inside the test's fake clock.
				time.Sleep(6 * time.Second)
			})
		})
	}
}

// TestWaitForRetryChecksTimeAfterClose verifies that a wait that no longer fits
// once the body is closed is not started.
func TestWaitForRetryChecksTimeAfterClose(t *testing.T) {
	t.Parallel()

	// tests lists replies that ask for a wait of 1 second, with the error to
	// expect for each status.
	tests := []struct {
		name    string
		status  int
		header  http.Header
		wantErr error
	}{
		{name: "server error", status: http.StatusInternalServerError, wantErr: ErrUnexpectedStatus},
		{name: "rate limit", status: http.StatusTooManyRequests, header: http.Header{"Retry-After": {"1"}}, wantErr: ErrRateLimited},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				res := statusResponse(tt.status, tt.header)
				res.Body = slowCloseBody{Reader: strings.NewReader(""), delay: 40 * time.Millisecond}

				// The wait fits the 1020 milliseconds that are left, but not the 980
				// that are left after the close.
				start := time.Now()
				startTime := start.Add(1020*time.Millisecond - maxRetryTimeout)

				err := waitForRetry(t.Context(), newJSONRequest(t, t.Context()), res, 0, startTime, nil)
				require.ErrorIs(t, err, errRetryTooLate)
				require.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, 40*time.Millisecond, time.Since(start))
			})
		})
	}
}

// TestWaitForRetryLateBody verifies that a rate limit without Retry-After waits
// for a body that takes 20 seconds to arrive, then as long as the body asks.
func TestWaitForRetryLateBody(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		body, writer := io.Pipe()

		go func() {
			time.Sleep(20 * time.Second)

			_, _ = io.WriteString(writer, `{"retry_after":3}`)
			_ = writer.Close()
		}()

		res := statusResponse(http.StatusTooManyRequests, nil)
		res.Body = body
		res.ContentLength = -1

		start := time.Now()

		require.NoError(t, waitForRetry(t.Context(), newJSONRequest(t, t.Context()), res, 0, start, nil))
		assert.Equal(t, 23*time.Second, time.Since(start))
	})
}

// TestWaitForRetryCanceledDuringPlainSleep verifies that a context canceled
// while a sleeper that ignores it waits stops the retry, with an error that
// names the status.
func TestWaitForRetryCanceledDuringPlainSleep(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	sleeper := mocks.NewMockSleeper(t)
	sleeper.EXPECT().Sleep(time.Second).Run(func(time.Duration) { cancel() }).Return().Once()

	res := statusResponse(http.StatusTooManyRequests, http.Header{"Retry-After": {"1"}})

	err := waitForRetry(ctx, newJSONRequest(t, ctx), res, 0, time.Now(), sleeper)
	require.ErrorIs(t, err, context.Canceled)
	require.ErrorIs(t, err, ErrRateLimited)
}

// TestSendWithRetryEndsAttemptBeforeRetry verifies that the context of an attempt
// ends before the next attempt starts. A body that stalls while it is closed then
// gives up its connection, which the retry may need.
func TestSendWithRetryEndsAttemptBeforeRetry(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		// previousErr returns the error of the previous attempt's context.
		var previousErr func() error

		client := mocks.NewMockHTTPClient(t)
		client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
			if previousErr != nil {
				require.Error(t, previousErr(), "the previous attempt still holds its connection")
			}

			previousErr = req.Context().Err

			return stalledResponse(req, http.StatusInternalServerError, 100), nil
		}).Times(maxRetries + 1)

		_, err := sendWithRetry(t.Context(), newJSONRequest(t, t.Context()), client, nil, nil)
		require.ErrorIs(t, err, ErrMaxRetries)
	})
}

// TestSendWithRetryStalledErrorBody verifies that a server that stalls while
// sending the body of an error holds up the send for 5 seconds at most, and for
// half of the time left before the send's deadline at most. The error then names
// the status alone. A rate limit that gives its wait only in the body is waited
// for until the deadline, since a retry must not start before Discord allows it.
func TestSendWithRetryStalledErrorBody(t *testing.T) {
	t.Parallel()

	// tests lists error statuses and send deadlines with the number of requests,
	// the total time, and the errors to expect. A 500 waits 31 seconds between
	// its attempts, and only its last body is read for the error. Closing each
	// earlier body of declared length takes 50 milliseconds.
	tests := []struct {
		name         string
		status       int
		length       int64
		deadline     time.Duration
		wantRequests int
		wantElapsed  time.Duration
		wantErrs     []error
	}{
		{
			name:         "rejected",
			status:       http.StatusBadRequest,
			length:       -1,
			deadline:     time.Minute,
			wantRequests: 1,
			wantElapsed:  5 * time.Second,
			wantErrs:     []error{ErrUnexpectedStatus},
		},
		{
			name:         "rejected close to the deadline",
			status:       http.StatusBadRequest,
			length:       -1,
			deadline:     4 * time.Second,
			wantRequests: 1,
			wantElapsed:  2 * time.Second,
			wantErrs:     []error{ErrUnexpectedStatus},
		},
		{
			name:         "server error",
			status:       http.StatusInternalServerError,
			length:       -1,
			deadline:     2 * time.Minute,
			wantRequests: maxRetries + 1,
			wantElapsed:  36 * time.Second,
			wantErrs:     []error{ErrMaxRetries, ErrUnexpectedStatus},
		},
		{
			name:         "server error close to the deadline",
			status:       http.StatusInternalServerError,
			length:       -1,
			deadline:     2 * time.Second,
			wantRequests: 2,
			wantElapsed:  1500 * time.Millisecond,
			wantErrs:     []error{errRetryTooLate, ErrUnexpectedStatus},
		},
		{
			name:         "server error of declared length",
			status:       http.StatusInternalServerError,
			length:       100,
			deadline:     2 * time.Minute,
			wantRequests: maxRetries + 1,
			wantElapsed:  36250 * time.Millisecond,
			wantErrs:     []error{ErrMaxRetries, ErrUnexpectedStatus},
		},
		{
			name:         "rate limit whose wait never arrives",
			status:       http.StatusTooManyRequests,
			length:       -1,
			deadline:     time.Minute,
			wantRequests: 1,
			wantElapsed:  time.Minute,
			wantErrs:     []error{context.DeadlineExceeded, ErrRateLimited},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), tt.deadline)
				defer cancel()

				client := mocks.NewMockHTTPClient(t)
				client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
					return stalledResponse(req, tt.status, tt.length), nil
				}).Times(tt.wantRequests)

				start := time.Now()

				_, err := sendWithRetry(ctx, newJSONRequest(t, ctx), client, nil, nil)
				assert.Equal(t, tt.wantElapsed, time.Since(start))
				require.ErrorContains(t, err, http.StatusText(tt.status))

				for _, wantErr := range tt.wantErrs {
					require.ErrorIs(t, err, wantErr)
				}
			})
		})
	}
}

// TestSendWithRetryUnreadErrorBody verifies that the error of a refused send names
// the status and wraps the read error when the body of the reply breaks off, or
// when the caller cancels the send during the read. It wraps none when the send
// stops waiting for the body by itself.
func TestSendWithRetryUnreadErrorBody(t *testing.T) {
	t.Parallel()

	// tests lists what ends the read, with the read error to expect or none.
	tests := []struct {
		name        string
		breaksOff   bool
		cancelAfter time.Duration
		wantErr     error
	}{
		{name: "body that breaks off", breaksOff: true, cancelAfter: time.Minute, wantErr: io.ErrUnexpectedEOF},
		{name: "send canceled during the read", cancelAfter: time.Second, wantErr: context.Canceled},
		{name: "body that takes over 5 seconds", cancelAfter: time.Minute, wantErr: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()

				time.AfterFunc(tt.cancelAfter, cancel)

				client := mocks.NewMockHTTPClient(t)
				client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
					res := stalledResponse(req, http.StatusBadRequest, -1)
					if tt.breaksOff {
						res.Body = io.NopCloser(io.MultiReader(strings.NewReader(`{"code":`), iotest.ErrReader(io.ErrUnexpectedEOF)))
					}

					return res, nil
				}).Once()

				_, err := sendWithRetry(ctx, newJSONRequest(t, ctx), client, nil, nil)
				require.ErrorIs(t, err, ErrUnexpectedStatus)

				if tt.wantErr == nil {
					require.NotErrorIs(t, err, httpbody.ErrReadFailed)
					assert.ErrorContains(t, err, ": 400 Bad Request")

					return
				}

				require.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, ": 400 Bad Request: ")
			})
		})
	}
}

// TestWaitForRetryLateWakeUp verifies that a wait that ends past the 5 minutes
// a send may keep retrying stops the retry with ErrMaxRetries. The error still
// names the status. It also matches the context's error when the context ended
// during the wait.
func TestWaitForRetryLateWakeUp(t *testing.T) {
	t.Parallel()

	// tests lists replies that ask for a wait of 1 second, with the error to
	// expect for each status.
	tests := []struct {
		name     string
		status   int
		header   http.Header
		canceled bool
		wantErr  error
	}{
		{name: "server error", status: http.StatusInternalServerError, wantErr: ErrUnexpectedStatus},
		{name: "rate limit", status: http.StatusTooManyRequests, header: http.Header{"Retry-After": {"1"}}, wantErr: ErrRateLimited},
		{name: "canceled as well", status: http.StatusInternalServerError, canceled: true, wantErr: ErrUnexpectedStatus},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()

				// The wait takes 3 seconds of the 2 that are left.
				sleeper := mocks.NewMockSleeper(t)
				sleeper.EXPECT().Sleep(time.Second).Run(func(time.Duration) {
					time.Sleep(3 * time.Second)

					if tt.canceled {
						cancel()
					}
				}).Return().Once()

				startTime := time.Now().Add(2*time.Second - maxRetryTimeout)

				err := waitForRetry(ctx, newJSONRequest(t, ctx), statusResponse(tt.status, tt.header), 0, startTime, sleeper)
				require.ErrorIs(t, err, ErrMaxRetries)
				require.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, tt.canceled, errors.Is(err, context.Canceled))
			})
		})
	}
}

// TestWaitForRetryRateLimitDate verifies that a Retry-After holding an HTTP
// date waits until that date.
func TestWaitForRetryRateLimitDate(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		header := http.Header{"Retry-After": []string{time.Now().Add(3 * time.Second).UTC().Format(http.TimeFormat)}}

		sleeper := mocks.NewMockSleeper(t)
		sleeper.EXPECT().Sleep(3 * time.Second).Return().Once()

		require.NoError(t, waitForRetry(t.Context(), newJSONRequest(t, t.Context()), statusResponse(http.StatusTooManyRequests, header), 0, time.Now(), sleeper))
	})
}

// TestBackoff verifies that the backoff doubles from 1 second with each attempt
// and stops at 64 seconds.
func TestBackoff(t *testing.T) {
	t.Parallel()

	// tests lists attempts with the backoff each should give.
	tests := []struct {
		attempt int
		want    time.Duration
	}{
		{attempt: 0, want: time.Second},
		{attempt: 1, want: 2 * time.Second},
		{attempt: 4, want: 16 * time.Second},
		{attempt: 6, want: 64 * time.Second},
		{attempt: 10, want: 64 * time.Second},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, backoff(tt.attempt), "attempt %d", tt.attempt)
	}
}

// TestIsTransientError verifies which errors count as transient.
func TestIsTransientError(t *testing.T) {
	t.Parallel()

	// tests lists errors with whether they are transient.
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{name: "context canceled", err: context.Canceled, expected: false},
		{name: "context deadline exceeded", err: context.DeadlineExceeded, expected: false},
		{name: "timeout network error", err: &mockTimeoutError{}, expected: false},
		{name: "temporary network error that is not a timeout", err: &mockTemporaryError{}, expected: false},
		{name: "refused connection named only in text", err: errors.New("dial tcp 127.0.0.1:8080: connect: connection refused"), expected: false},
		{name: "reset connection named only in text", err: errors.New("read tcp 127.0.0.1:8080: connection reset by peer"), expected: false},
		{name: "deadline in a request error", err: &url.Error{Op: "Post", URL: "http://example.com", Err: context.DeadlineExceeded}, expected: false},
		{
			name: "dial timeout in a request error",
			err: &url.Error{Op: "Post", URL: "http://example.com", Err: &net.OpError{
				Op: "dial", Net: "tcp", Err: &mockTimeoutError{},
			}},
			expected: true,
		},
		{
			name: "read timeout in a request error",
			err: &url.Error{Op: "Post", URL: "http://example.com", Err: &net.OpError{
				Op: "read", Net: "tcp", Err: &mockTimeoutError{},
			}},
			expected: false,
		},
		{
			name: "refused dial in a request error",
			err: &url.Error{Op: "Post", URL: "http://example.com", Err: &net.OpError{
				Op: "dial", Net: "tcp", Err: errors.New("connect: connection refused"),
			}},
			expected: true,
		},
		{
			name: "reset read in a request error",
			err: &url.Error{Op: "Post", URL: "http://example.com", Err: &net.OpError{
				Op: "read", Net: "tcp", Err: errors.New("connection reset by peer"),
			}},
			expected: false,
		},
		{
			name: "broken write in a request error",
			err: &url.Error{Op: "Post", URL: "http://example.com", Err: &net.OpError{
				Op: "write", Net: "tcp", Err: errors.New("broken pipe"),
			}},
			expected: false,
		},
		{
			name: "canceled dial in a request error",
			err: &url.Error{Op: "Post", URL: "http://example.com", Err: &net.OpError{
				Op: "dial", Net: "tcp", Err: fmt.Errorf("dialing: %w", context.Canceled),
			}},
			expected: false,
		},
		{
			name: "TLS alert in a request error",
			err: &url.Error{Op: "Post", URL: "http://example.com", Err: &net.OpError{
				Op: "remote error", Err: errors.New("tls: handshake failure"),
			}},
			expected: false,
		},
		{name: "other request error", err: &url.Error{Op: "Post", URL: "http://example.com", Err: errors.New("bad gateway")}, expected: false},
		{name: "generic error", err: errors.New("some other error"), expected: false},
		{name: "nil error", err: nil, expected: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.expected, isTransientError(tt.err))
		})
	}
}

// TestIsTransientErrorConnections verifies on loopback, whatever errors the
// operating system running the test reports, that a refused dial is
// transient. A canceled dial and a reset read are not, since the webhook POST
// may have reached Discord before a read failed.
func TestIsTransientErrorConnections(t *testing.T) {
	t.Parallel()

	// The dial goes to a port whose listener was closed. Another test can take
	// the freed port before the dial and accept it, so the dial is tried on a
	// new port each time it connects, up to 10 times.
	t.Run("refused dial", func(t *testing.T) {
		t.Parallel()

		var err error

		for range 10 {
			listener, listenErr := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
			require.NoError(t, listenErr)

			addr := listener.Addr().String()
			require.NoError(t, listener.Close())

			var conn net.Conn

			conn, err = (&net.Dialer{}).DialContext(t.Context(), "tcp", addr)
			if err != nil {
				break
			}

			_ = conn.Close()
		}

		require.Error(t, err, "nothing listens on the port")
		assert.True(t, isTransientError(err), "%v is transient", err)
	})

	t.Run("canceled dial", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", "127.0.0.1:1")
		if conn != nil {
			_ = conn.Close()
		}

		require.Error(t, err, "the dial's context is canceled")
		assert.False(t, isTransientError(err), "%v is not transient", err)
	})

	t.Run("reset read", func(t *testing.T) {
		t.Parallel()

		listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
		require.NoError(t, err)

		defer func() { _ = listener.Close() }()

		accepted := make(chan net.Conn, 1)

		go func() {
			conn, err := listener.Accept()
			if err != nil {
				close(accepted)

				return
			}

			accepted <- conn
		}()

		client, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", listener.Addr().String())
		require.NoError(t, err)

		defer func() { _ = client.Close() }()

		server, ok := (<-accepted).(*net.TCPConn)
		require.True(t, ok, "the listener accepts the connection")

		// Closing with a linger of zero sends a reset instead of a close.
		require.NoError(t, server.SetLinger(0))
		require.NoError(t, server.Close())

		_, err = client.Read(make([]byte, 1))

		require.Error(t, err, "the server reset the connection")
		assert.False(t, isTransientError(err), "%v is not transient", err)
	})
}

// TestExecuteWithTransportRetry verifies that transient transport errors are
// retried with exponential backoff, that the last error is returned once the
// retries run out, and that a context canceled before the first request stops
// the retry at the pre-wait check. TestExecuteWithTransportRetryStopsOnCancel
// covers a cancel during the backoff.
func TestExecuteWithTransportRetry(t *testing.T) {
	t.Parallel()

	refused := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connect: connection refused")}

	// tests lists the client's replies with the backoff waits and error to
	// expect.
	tests := []struct {
		name          string
		replies       []error
		cancelContext bool
		wantSleeps    []time.Duration
		wantErr       error
	}{
		{name: "success on the first attempt", replies: []error{nil}},
		{name: "success after a refused dial", replies: []error{refused, nil}, wantSleeps: []time.Duration{time.Second}},
		{
			name:       "refused dials until the retries run out",
			replies:    []error{refused, refused, refused, refused},
			wantSleeps: []time.Duration{time.Second, 2 * time.Second, 4 * time.Second},
			wantErr:    refused,
		},
		{name: "deadline not retried", replies: []error{context.DeadlineExceeded}, wantErr: context.DeadlineExceeded},
		{name: "context canceled before the first request", replies: []error{refused}, cancelContext: true, wantErr: context.Canceled},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				client := mocks.NewMockHTTPClient(t)

				for _, reply := range tt.replies {
					if reply == nil {
						client.EXPECT().Do(mock.Anything).Return(statusResponse(http.StatusOK, nil), nil).Once()
					} else {
						client.EXPECT().Do(mock.Anything).Return(nil, reply).Once()
					}
				}

				sleeper := mocks.NewMockSleeper(t)
				for _, wait := range tt.wantSleeps {
					sleeper.EXPECT().Sleep(wait).Return().Once()
				}

				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()

				if tt.cancelContext {
					cancel()
				}

				req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://example.com", strings.NewReader("test"))
				require.NoError(t, err)

				resp, err := executeWithTransportRetry(ctx, client, req, sleeper)
				if resp != nil {
					_ = resp.Body.Close()
				}

				if tt.wantErr == nil {
					require.NoError(t, err)

					return
				}

				require.ErrorIs(t, err, tt.wantErr)
			})
		})
	}
}

// TestExecuteWithTransportRetryStopsOnCancel verifies that a real backoff wait
// ends as soon as the context is canceled.
func TestExecuteWithTransportRetryStopsOnCancel(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		client := mocks.NewMockHTTPClient(t)
		client.EXPECT().Do(mock.Anything).Return(nil, &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connect: connection refused")}).Once()

		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(10*time.Millisecond, cancel)

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://example.com", http.NoBody)
		require.NoError(t, err)

		start := time.Now()

		_, err = executeWithTransportRetry(ctx, client, req, RealSleeper{})

		require.ErrorIs(t, err, context.Canceled)
		assert.Equal(t, 10*time.Millisecond, time.Since(start), "the one second backoff ends at the cancel")
	})
}

// TestExecuteWithTransportRetryCanceledDial verifies that a dial its own
// context canceled is not retried while the send's context is still active.
func TestExecuteWithTransportRetryCanceledDial(t *testing.T) {
	t.Parallel()

	canceled := &url.Error{Op: "Post", URL: "http://example.com", Err: &net.OpError{
		Op: "dial", Net: "tcp", Err: fmt.Errorf("dialing: %w", context.Canceled),
	}}

	client := mocks.NewMockHTTPClient(t)
	client.EXPECT().Do(mock.Anything).Return(nil, canceled).Once()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://example.com", http.NoBody)
	require.NoError(t, err)

	// The sleeper has no expectations, so a retry's wait fails the test.
	_, err = executeWithTransportRetry(t.Context(), client, req, mocks.NewMockSleeper(t))

	require.ErrorIs(t, err, context.Canceled)
	require.NoError(t, t.Context().Err(), "the send's context is still active")
}

// TestExecuteWithTransportRetryClientTimeout verifies that a client's own
// timeout while it awaits Discord's answer is not retried, since the webhook
// POST already reached the server.
func TestExecuteWithTransportRetryClientTimeout(t *testing.T) {
	t.Parallel()

	var requests atomic.Int32

	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		<-release
		w.WriteHeader(http.StatusNoContent)
	}))

	defer server.Close()
	defer close(release)

	// The timeout leaves the request ample time to reach the server, even
	// under the load of the whole suite, before the client gives up.
	client := &http.Client{Timeout: time.Second}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL, strings.NewReader("test"))
	require.NoError(t, err)

	// The sleeper has no expectations, so a retry's wait fails the test.
	resp, err := executeWithTransportRetry(t.Context(), client, req, mocks.NewMockSleeper(t))
	if resp != nil {
		_ = resp.Body.Close()
	}

	require.ErrorIs(t, err, context.DeadlineExceeded, "the client's timeout ends the request")
	assert.Equal(t, int32(1), requests.Load(), "the POST reached the server once")
}

// TestRetryRequest verifies that a retry gets a copy of the request with the
// same URL and headers and a fresh body. A request without a body to replay
// keeps the body it has, and a failed replay ends the retry with its error.
func TestRetryRequest(t *testing.T) {
	t.Parallel()

	t.Run("fresh body", func(t *testing.T) {
		t.Parallel()

		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, testWebhookURL, strings.NewReader("payload"))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")

		_, err = io.ReadAll(req.Body)
		require.NoError(t, err)

		next, err := retryRequest(t.Context(), req)
		require.NoError(t, err)
		assert.NotSame(t, req, next)
		assert.Equal(t, testWebhookURL, next.URL.String())
		assert.Equal(t, "application/json", next.Header.Get("Content-Type"))

		body, err := io.ReadAll(next.Body)
		require.NoError(t, err)
		assert.Equal(t, "payload", string(body))
	})

	t.Run("no body to replay", func(t *testing.T) {
		t.Parallel()

		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, testWebhookURL, http.NoBody)
		require.NoError(t, err)

		req.GetBody = nil

		next, err := retryRequest(t.Context(), req)
		require.NoError(t, err)
		assert.Equal(t, http.NoBody, next.Body)
	})

	t.Run("body that cannot be replayed", func(t *testing.T) {
		t.Parallel()

		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, testWebhookURL, strings.NewReader("payload"))
		require.NoError(t, err)

		errReplay := errors.New("replay failed")
		req.GetBody = func() (io.ReadCloser, error) { return nil, errReplay }

		_, err = retryRequest(t.Context(), req)
		require.ErrorIs(t, err, errReplay)
	})
}

// TestNewMultipartRequestRedactsUnparsableURL verifies that the multipart
// request reports an unparsable webhook URL without the token in the error.
func TestNewMultipartRequestRedactsUnparsableURL(t *testing.T) {
	t.Parallel()

	_, err := newMultipartRequest(t.Context(), testHooksBaseURL+"/123/SECRETtoken%zz", &webhookPayload{Content: "message"}, nil)

	_, isURLErr := errors.AsType[*url.Error](err)
	require.True(t, isURLErr, "error %v is not a *url.Error", err)
	assert.NotContains(t, err.Error(), "SECRETtoken")
}

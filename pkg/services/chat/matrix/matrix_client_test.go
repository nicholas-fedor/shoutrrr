package matrix

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"log"
	"maps"
	"math"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/standard"
)

// failingTransport is a transport whose requests fail with err.
type failingTransport struct {
	// err is the error every request fails with.
	err error
}

// reply is one scripted answer of a scriptedHTTPClient.
type reply struct {
	// status is the HTTP status code of the response.
	status int
	// body is the response body.
	body string
	// rawBody, when set, is used as the response body instead of body.
	rawBody io.ReadCloser
	// err, when set, is returned as the transport error instead of a response.
	err error
	// header, when set, holds response headers besides the JSON Content-Type.
	header http.Header
}

// scriptedHTTPClient answers requests with scripted replies, in order, and
// records each request with its body.
type scriptedHTTPClient struct {
	// t is the test that owns the client.
	t *testing.T
	// mu guards the fields below.
	mu sync.Mutex
	// replies holds the replies not yet used.
	replies []reply
	// requests records each request received.
	requests []*http.Request
	// bodies records the body of each request received.
	bodies []string
}

// errorReadCloser is a response body whose reads fail.
type errorReadCloser struct{}

// Test replies and errors shared by the client and service tests.
var (
	// errUnexpectedRequest answers a request after the scripted replies run out.
	errUnexpectedRequest = errors.New("unexpected request")
	// unknownToken is the reply of a homeserver that does not recognize the
	// request's access token.
	unknownToken = reply{
		status: http.StatusUnauthorized,
		body:   `{"errcode":"` + errCodeUnknownToken + `","error":"Unrecognized access token","soft_logout":false}`,
	}
	// testEvent is the encoded message event the send tests pass. The
	// requests only read it, so the tests share it.
	testEvent = []byte(`{"msgtype":"m.text","body":"test message"}`)
)

// Do answers req with the next scripted reply. A request whose context has
// ended uses up its reply and returns the context's error.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: the scripted response.
//   - error: the scripted transport error or the context's error.
func (s *scriptedHTTPClient) Do(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		body, _ = io.ReadAll(req.Body)
		_ = req.Body.Close()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.requests = append(s.requests, req)
	s.bodies = append(s.bodies, string(body))

	if len(s.replies) == 0 {
		s.t.Errorf("unexpected request: %s %s", req.Method, req.URL.Path)

		return nil, errUnexpectedRequest
	}

	next := s.replies[0]
	s.replies = s.replies[1:]

	if err := req.Context().Err(); err != nil {
		return nil, err
	}

	if next.err != nil {
		return nil, next.err
	}

	responseBody := next.rawBody
	if responseBody == nil {
		responseBody = io.NopCloser(strings.NewReader(next.body))
	}

	header := http.Header{"Content-Type": []string{"application/json"}}
	maps.Copy(header, next.header)

	return &http.Response{
		StatusCode: next.status,
		Status:     http.StatusText(next.status),
		Header:     header,
		Body:       responseBody,
	}, nil
}

// requestCount returns the number of requests received.
//
// Returns:
//   - int: the number of requests.
func (s *scriptedHTTPClient) requestCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.requests)
}

// Close does nothing.
//
// Returns:
//   - error: nil.
func (errorReadCloser) Close() error {
	return nil
}

// Read always fails.
//
// Parameters:
//   - []byte: unused.
//
// Returns:
//   - int: zero.
//   - error: [io.ErrUnexpectedEOF], as for a connection that drops.
func (errorReadCloser) Read([]byte) (int, error) {
	return 0, io.ErrUnexpectedEOF
}

// ok returns a successful reply with body.
//
// Parameters:
//   - body: the response body.
//
// Returns:
//   - reply: the reply.
func ok(body string) reply {
	return reply{status: http.StatusOK, body: body}
}

// failed returns a reply whose request fails with a transport error.
//
// Parameters:
//   - message: the transport error message.
//
// Returns:
//   - reply: the reply.
func failed(message string) reply {
	return reply{err: errors.New(message)}
}

// newScriptedClient returns a client for matrix.example.com whose requests get
// replies in order. The test fails if a request arrives after the replies run
// out or if any reply is left unused.
//
// Parameters:
//   - t: the test.
//   - replies: the replies, in the order requests should receive them.
//
// Returns:
//   - *client: the client.
//   - *scriptedHTTPClient: the HTTP client, for inspecting requests.
func newScriptedClient(t *testing.T, replies ...reply) (*client, *scriptedHTTPClient) {
	t.Helper()

	httpClient := &scriptedHTTPClient{t: t, replies: replies}

	t.Cleanup(func() {
		httpClient.mu.Lock()
		defer httpClient.mu.Unlock()

		if len(httpClient.replies) > 0 {
			t.Errorf("%d scripted replies were not used", len(httpClient.replies))
		}
	})

	logger := &standard.Logger{}
	logger.SetLogger(log.New(t.Output(), "", 0))

	return &client{
		baseURL:    "https://matrix.example.com",
		host:       "matrix.example.com",
		httpClient: httpClient,
		logger:     logger,
	}, httpClient
}

// loginRequest returns the login request the client sent, after checking that
// it was the only request and went to the login endpoint.
//
// Parameters:
//   - t: the test.
//   - httpClient: the HTTP client that recorded the request.
//
// Returns:
//   - apiReqLogin: the decoded login request.
func loginRequest(t *testing.T, httpClient *scriptedHTTPClient) apiReqLogin {
	t.Helper()

	require.Len(t, httpClient.requests, 1)
	assert.Equal(t, http.MethodPost, httpClient.requests[0].Method)
	assert.Equal(t, apiLogin, httpClient.requests[0].URL.Path)

	var request apiReqLogin
	require.NoError(t, json.Unmarshal([]byte(httpClient.bodies[0]), &request))

	return request
}

// TestNewClient verifies that the client sends to the host with the given
// scheme through the given HTTP client, and that a nil logger is replaced.
func TestNewClient(t *testing.T) {
	t.Parallel()

	httpClient := &scriptedHTTPClient{t: t}
	c := newClient("matrix.example.com", "http", httpClient, nil)

	assert.Equal(t, "http://matrix.example.com", c.baseURL)
	assert.Equal(t, "matrix.example.com", c.host)
	assert.Same(t, httpClient, c.httpClient)
	assert.NotNil(t, c.logger)
	assert.Empty(t, c.accessToken)
}

// TestAPIRequestFailures verifies that requests with and without a body report
// transport errors, Matrix API errors, error statuses without a Matrix error,
// invalid JSON, and unreadable bodies. A body over [httpbody.MaxSize] still yields the
// Matrix API error of an error status, and fails a success status as too large.
// A redirect fails as an error status without a Matrix error, whatever its
// body holds. So does a JSON error body without an error code.
func TestAPIRequestFailures(t *testing.T) {
	t.Parallel()

	// tests lists replies with the error each should produce. wantMessage is
	// the Matrix API error message when the reply carries one.
	tests := []struct {
		name        string
		reply       reply
		wantErr     error
		wantText    string
		wantMessage string
	}{
		{name: "transport error", reply: failed("mock error"), wantText: "executing"},
		{
			name:        "Matrix API error",
			reply:       reply{status: http.StatusBadRequest, body: `{"error":"invalid request","errcode":"M_INVALID_PARAM"}`},
			wantText:    "400 Bad Request: M_INVALID_PARAM: invalid request",
			wantMessage: "invalid request",
		},
		{
			name:     "Matrix API error without a message",
			reply:    reply{status: http.StatusForbidden, body: `{"errcode":"M_FORBIDDEN"}`},
			wantText: "403 Forbidden: M_FORBIDDEN",
		},
		{name: "error status without a Matrix error", reply: reply{status: http.StatusInternalServerError, body: "internal server error"}, wantErr: ErrUnexpectedStatus},
		{name: "error status with JSON but no error code", reply: reply{status: http.StatusBadGateway, body: `{"error":"bad gateway"}`}, wantErr: ErrUnexpectedStatus},
		{name: "redirect with a success body", reply: reply{status: http.StatusTemporaryRedirect, body: `{"access_token":"token"}`}, wantErr: ErrUnexpectedStatus},
		{name: "invalid JSON", reply: ok("not valid json"), wantText: "decoding"},
		{name: "unreadable body", reply: reply{status: http.StatusOK, rawBody: errorReadCloser{}}, wantText: "decoding"},
		{name: "unreadable error body", reply: reply{status: http.StatusInternalServerError, rawBody: errorReadCloser{}}, wantErr: ErrUnexpectedStatus, wantText: "Internal Server Error: reading"},
		{
			name: "oversized Matrix API error",
			reply: reply{
				status: http.StatusBadRequest,
				body:   `{"error":"invalid request","errcode":"M_INVALID_PARAM"}` + strings.Repeat(" ", httpbody.MaxSize),
			},
			wantMessage: "invalid request",
		},
		{name: "oversized success body", reply: ok(`{}` + strings.Repeat(" ", httpbody.MaxSize)), wantErr: httpbody.ErrTooLarge, wantText: "decoding"},
	}

	// methods lists a GET request without a body and a POST request with one.
	methods := map[string]func(*client, context.Context) error{
		"GET": func(c *client, ctx context.Context) error {
			return c.apiDo(ctx, http.MethodGet, apiLogin, nil, &apiResLogin{})
		},
		"POST": func(c *client, ctx context.Context) error {
			return c.apiDo(ctx, http.MethodPost, apiLogin, emptyJSONObject, &apiResLogin{})
		},
	}

	for method, call := range methods {
		for _, tt := range tests {
			t.Run(method+" "+tt.name, func(t *testing.T) {
				t.Parallel()

				c, _ := newScriptedClient(t, tt.reply)
				err := call(c, t.Context())

				require.Error(t, err)

				if tt.wantErr != nil {
					require.ErrorIs(t, err, tt.wantErr)
				}

				if tt.wantText != "" {
					assert.Contains(t, err.Error(), tt.wantText)
				}

				if tt.wantMessage != "" {
					assert.Equal(t, tt.wantMessage, requireAPIError(t, err).Message)
				}
			})
		}
	}
}

// TestErrorReplyInAnotherFormat verifies that an error status is reported without the
// text of a body that is not a Matrix error. The JSON decoder quotes the member names of
// a body, which can repeat the access token.
func TestErrorReplyInAnotherFormat(t *testing.T) {
	t.Parallel()

	// tests lists error bodies that do not decode.
	tests := map[string]string{
		"page":                    "<html>SECRETtoken</html>",
		"repeated member":         `{"SECRETtoken":1,"SECRETtoken":2}`,
		"malformed member":        `{"SECRETtoken": @}`,
		"member of another type":  `{"errcode":"M_FORBIDDEN","error":{"request":"SECRETtoken"}}`,
		"text after a JSON value": `{"errcode":"M_FORBIDDEN","error":"SECRETtoken"} trailing`,
	}

	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			c, _ := newScriptedClient(t, reply{status: http.StatusBadGateway, body: body})
			c.accessToken = "SECRETtoken"

			_, err := c.send(t.Context(), http.MethodGet, apiJoinedRooms, nil, nil)

			require.ErrorIs(t, err, ErrUnexpectedStatus)
			require.ErrorContains(t, err, "Bad Gateway")
			assert.NotContains(t, err.Error(), "SECRET")
		})
	}
}

// TestAPIDo verifies that apiDo reports request creation and path escape
// errors without sending. It also checks that a body goes byte for byte with
// the given method and that a nil body sends no body.
func TestAPIDo(t *testing.T) {
	t.Parallel()

	t.Run("invalid method", func(t *testing.T) {
		t.Parallel()

		c, _ := newScriptedClient(t)
		err := c.apiDo(t.Context(), "BAD METHOD", apiLogin, nil, &apiResLogin{})

		require.Error(t, err)
		assert.Contains(t, err.Error(), "creating")
	})

	t.Run("malformed path escape", func(t *testing.T) {
		t.Parallel()

		c, _ := newScriptedClient(t)
		err := c.apiDo(t.Context(), http.MethodGet, "/%zz", nil, &apiResLogin{})

		require.Error(t, err)
		assert.Contains(t, err.Error(), "creating")
	})

	t.Run("body sent byte for byte", func(t *testing.T) {
		t.Parallel()

		c, httpClient := newScriptedClient(t, ok(`{}`))
		require.NoError(t, c.apiDo(t.Context(), http.MethodPost, apiLogin, []byte(`{ "kept": "as is" }`), &apiResLogin{}))

		require.Len(t, httpClient.requests, 1)
		assert.Equal(t, http.MethodPost, httpClient.requests[0].Method)
		assert.Equal(t, "application/json", httpClient.requests[0].Header.Get("Content-Type"))
		//nolint:testifylint // The bytes must match exactly, which JSONEq would not check.
		assert.Equal(t, `{ "kept": "as is" }`, httpClient.bodies[0], "the request is sent byte for byte")
	})

	t.Run("no request body", func(t *testing.T) {
		t.Parallel()

		c, httpClient := newScriptedClient(t, ok(`{}`))
		require.NoError(t, c.apiDo(t.Context(), http.MethodGet, apiJoinedRooms, nil, &apiResRoom{}))

		require.Len(t, httpClient.requests, 1)
		assert.Equal(t, http.MethodGet, httpClient.requests[0].Method)
		assert.Empty(t, httpClient.requests[0].Header.Get("Content-Type"))
		assert.Empty(t, httpClient.bodies[0])
	})
}

// requireAPIError returns the Matrix API error err holds, failing the test
// when it holds none.
//
// Parameters:
//   - t: the test.
//   - err: the error.
//
// Returns:
//   - *apiResError: the Matrix API error.
func requireAPIError(t *testing.T, err error) *apiResError {
	t.Helper()

	resError, ok := errors.AsType[*apiResError](err)
	require.True(t, ok, "the error %v holds the Matrix API error", err)

	return resError
}

// TestAPIDoLogsInAgain verifies that a request whose access token the
// homeserver rejects as unknown is sent again once with the token of a new
// login, whose requests carry no token. The client logs in again only for
// that error code, only when it can, and at most once. After that login
// fails, later requests fail with its error without being sent. A renewal
// left pending by an earlier room logs in before the request is sent. A token
// that is a part of the error code does not keep the client from logging in.
func TestAPIDoLogsInAgain(t *testing.T) {
	t.Parallel()

	flows := ok(`{"flows":[{"type":"m.login.password"}]}`)
	login := ok(`{"access_token":"new"}`)
	forbidden := reply{status: http.StatusForbidden, body: `{"errcode":"M_FORBIDDEN","error":"Forbidden"}`}

	// tests lists the replies, whether the client can log in again, whether
	// a renewal is pending, and the outcome to expect.
	tests := []struct {
		name       string
		token      string
		wantCode   string
		wantText   string
		replies    []reply
		wantTokens []string
		canRenew   bool
		pending    bool
	}{
		{
			name:       "new token",
			replies:    []reply{unknownToken, flows, login, ok(`{"joined_rooms":[]}`)},
			canRenew:   true,
			wantTokens: []string{"Bearer old", "", "", "Bearer new"},
		},
		{
			name:       "token that is a part of the error code",
			token:      "UNKNOWN_TOKEN",
			replies:    []reply{unknownToken, flows, login, ok(`{"joined_rooms":[]}`)},
			canRenew:   true,
			wantTokens: []string{"Bearer UNKNOWN_TOKEN", "", "", "Bearer new"},
		},
		{
			name:       "no login to renew",
			replies:    []reply{unknownToken},
			wantTokens: []string{"Bearer old"},
			wantCode:   errCodeUnknownToken,
		},
		{
			name:       "another error",
			replies:    []reply{forbidden},
			canRenew:   true,
			wantTokens: []string{"Bearer old"},
			wantCode:   "M_FORBIDDEN",
		},
		{
			name:       "new token rejected too",
			replies:    []reply{unknownToken, flows, login, unknownToken},
			canRenew:   true,
			wantTokens: []string{"Bearer old", "", "", "Bearer new"},
			wantCode:   errCodeUnknownToken,
		},
		{
			name:       "failed login",
			replies:    []reply{unknownToken, failed("connection refused")},
			canRenew:   true,
			wantTokens: []string{"Bearer old", ""},
			wantText:   "access token rejected",
		},
		{
			name:       "pending renewal",
			replies:    []reply{flows, login, ok(`{"joined_rooms":[]}`)},
			canRenew:   true,
			pending:    true,
			wantTokens: []string{"", "", "Bearer new"},
		},
		{
			name:       "pending renewal fails",
			replies:    []reply{failed("connection refused")},
			canRenew:   true,
			pending:    true,
			wantTokens: []string{""},
			wantText:   "access token rejected",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, httpClient := newScriptedClient(t, tt.replies...)
			c.accessToken = cmp.Or(tt.token, "old")

			if tt.canRenew {
				service := &Service{}
				require.NoError(t, service.Initialize(parseTestURL(t, passwordURL), nil))
				c.renewal = loginRenewal{service: service, account: service.Config.loginKey(), rejected: ""}

				if tt.pending {
					c.renewal.rejected = c.accessToken
				}
			}

			err := c.apiDo(t.Context(), http.MethodGet, apiJoinedRooms, nil, &apiResJoinedRooms{})

			switch {
			case tt.wantText != "":
				require.ErrorContains(t, err, tt.wantText)
				require.ErrorIs(t, c.apiDo(t.Context(), http.MethodGet, apiJoinedRooms, nil, &apiResJoinedRooms{}), err,
					"a later request fails with the login's error without being sent")
			case tt.wantCode != "":
				assert.Equal(t, tt.wantCode, requireAPIError(t, err).Code)
			default:
				require.NoError(t, err)
			}

			tokens := make([]string, 0, len(httpClient.requests))
			for _, req := range httpClient.requests {
				tokens = append(tokens, req.Header.Get("Authorization"))
			}

			assert.Equal(t, tt.wantTokens, tokens)
		})
	}
}

// TestAPIDoRedactsErrorCode verifies that the text of a Matrix API error leaves
// out an access token that the homeserver repeats in the error code.
func TestAPIDoRedactsErrorCode(t *testing.T) {
	t.Parallel()

	c, _ := newScriptedClient(t, reply{status: http.StatusForbidden, body: `{"errcode":"M_SECRETtoken","error":"Forbidden"}`})
	c.accessToken = "SECRETtoken"

	err := c.apiDo(t.Context(), http.MethodGet, apiJoinedRooms, nil, &apiResJoinedRooms{})

	require.EqualError(t, err, "unexpected HTTP status: 403 Forbidden: M_[redacted]: Forbidden")
}

// TestSendMessageToRoomFailedRenewal verifies that a message the homeserver
// refused with an unknown token fails when a reply of the new login breaks off.
// The next message fails with the same error without being sent.
func TestSendMessageToRoomFailedRenewal(t *testing.T) {
	t.Parallel()

	cutOff := reply{status: http.StatusOK, rawBody: errorReadCloser{}}

	// tests lists the login replies after the refused message.
	tests := map[string][]reply{
		"login flows": {cutOff},
		"login":       {ok(`{"flows":[{"type":"m.login.password"}]}`), cutOff},
	}

	for name, replies := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			c, httpClient := newScriptedClient(t, append([]reply{unknownToken}, replies...)...)
			c.accessToken = "old"

			service := &Service{}
			require.NoError(t, service.Initialize(parseTestURL(t, passwordURL), nil))
			c.renewal = loginRenewal{service: service, account: service.Config.loginKey(), rejected: ""}

			require.ErrorIs(t, c.sendMessageToRoom(t.Context(), testEvent, "!one:matrix.example.com"), httpbody.ErrReadFailed)
			require.ErrorIs(t, c.sendMessageToRoom(t.Context(), testEvent, "!two:matrix.example.com"), httpbody.ErrReadFailed)
			assert.Len(t, httpClient.requests, 1+len(replies))
		})
	}
}

// rateLimited returns a 429 reply in the Matrix error format. A non-empty
// retryAfter sets the Retry-After header.
//
// Parameters:
//   - retryAfter: the Retry-After header value, or empty for none.
//
// Returns:
//   - reply: the reply.
func rateLimited(retryAfter string) reply {
	var header http.Header
	if retryAfter != "" {
		header = http.Header{"Retry-After": []string{retryAfter}}
	}

	return reply{
		status: http.StatusTooManyRequests,
		body:   `{"errcode":"M_LIMIT_EXCEEDED","error":"Too many requests"}`,
		header: header,
	}
}

// TestAPIDoRetriesRateLimits verifies that a rate-limited request is sent again
// with the same body after the wait the homeserver asks for. [TestRetryWait]
// covers how the wait is read.
func TestAPIDoRetriesRateLimits(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		c, httpClient := newScriptedClient(t, rateLimited("2"), ok(`{"event_id":"$event"}`))
		require.NoError(t, c.apiDo(t.Context(), http.MethodPut, apiRooms+"!room:matrix.example.com"+apiSendMessage+"txn", testEvent, &struct{}{}))

		assert.Equal(t, 2*time.Second, time.Since(start))
		require.Equal(t, 2, httpClient.requestCount())
		assert.Equal(t, httpClient.bodies[0], httpClient.bodies[1], "the retry carries the same body")
	})
}

// TestAPIDoRetriesRateLimitByHeader verifies that a 429 whose body gives no
// Matrix error is retried after the wait of its Retry-After header. A proxy in
// front of the homeserver can send such a body, and a body can break off.
func TestAPIDoRetriesRateLimitByHeader(t *testing.T) {
	t.Parallel()

	// tests lists the bodies of replies whose header asks for a wait of 3
	// seconds.
	tests := map[string]io.ReadCloser{
		"body that is not a Matrix error": io.NopCloser(strings.NewReader("<html>Too Many Requests</html>")),
		"body that breaks off":            errorReadCloser{},
	}

	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			limited := rateLimited("3")
			limited.rawBody = body

			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				c, httpClient := newScriptedClient(t, limited, ok(`{"joined_rooms":[]}`))
				require.NoError(t, c.apiDo(t.Context(), http.MethodGet, apiJoinedRooms, nil, &apiResJoinedRooms{}))

				assert.Equal(t, 3*time.Second, time.Since(start))
				assert.Equal(t, 2, httpClient.requestCount())
			})
		})
	}
}

// TestAPIDoIgnoresCutOffWait verifies that a 429 without a Retry-After header
// fails at once when its body ends inside retry_after_ms, because it breaks off
// there or reaches [httpbody.MaxSize]. The digits read by then, 20 of 2000,
// would give a wait that is too short. The error tells the two apart.
func TestAPIDoIgnoresCutOffWait(t *testing.T) {
	t.Parallel()

	const (
		opening = `{"errcode":"M_LIMIT_EXCEEDED",`
		wait    = `"retry_after_ms":20`
	)

	// tests lists the bodies, each read up to the first two digits of the wait,
	// with the read error to expect.
	tests := []struct {
		name    string
		body    io.Reader
		wantErr error
	}{
		{
			name:    "body that breaks off",
			body:    io.MultiReader(strings.NewReader(opening+wait), errorReadCloser{}),
			wantErr: io.ErrUnexpectedEOF,
		},
		{
			name:    "oversized body",
			body:    strings.NewReader(opening + strings.Repeat(" ", httpbody.MaxSize-len(opening+wait)) + wait + "00}"),
			wantErr: httpbody.ErrTooLarge,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			limited := rateLimited("")
			limited.rawBody = io.NopCloser(tt.body)

			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				c, httpClient := newScriptedClient(t, limited)

				err := c.apiDo(t.Context(), http.MethodGet, apiJoinedRooms, nil, &apiResJoinedRooms{})

				require.ErrorIs(t, err, ErrUnexpectedStatus)
				require.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, 1, httpClient.requestCount())
				assert.Zero(t, time.Since(start))
			})
		})
	}
}

// TestAPIDoRetriesOversizedRateLimit verifies that a 429 body over
// [httpbody.MaxSize] still gives its wait when the whole Matrix error comes
// before the limit.
func TestAPIDoRetriesOversizedRateLimit(t *testing.T) {
	t.Parallel()

	limited := rateLimited("")
	limited.body = `{"errcode":"M_LIMIT_EXCEEDED","retry_after_ms":2000}` + strings.Repeat(" ", httpbody.MaxSize)

	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		c, httpClient := newScriptedClient(t, limited, ok(`{"joined_rooms":[]}`))
		require.NoError(t, c.apiDo(t.Context(), http.MethodGet, apiJoinedRooms, nil, &apiResJoinedRooms{}))

		assert.Equal(t, 2*time.Second, time.Since(start))
		assert.Equal(t, 2, httpClient.requestCount())
	})
}

// TestAPIDoFailsRateLimitAtOnce verifies that a request fails at once with the
// Matrix error when the homeserver gives no usable wait, when the wait would
// end after the context's deadline, and for an error status other than 429
// that carries a wait.
func TestAPIDoFailsRateLimitAtOnce(t *testing.T) {
	t.Parallel()

	// tests lists the reply and the context's deadline, or zero for none.
	tests := []struct {
		name     string
		reply    reply
		deadline time.Duration
	}{
		{name: "no hint", reply: rateLimited("")},
		{name: "past the deadline", reply: rateLimited("2"), deadline: time.Second},
		{
			name: "other error status",
			reply: reply{
				status: http.StatusServiceUnavailable,
				body:   `{"errcode":"M_UNKNOWN","error":"Unavailable"}`,
				header: http.Header{"Retry-After": []string{"1"}},
			},
		},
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

				start := time.Now()
				c, httpClient := newScriptedClient(t, tt.reply)

				err := c.apiDo(ctx, http.MethodGet, apiJoinedRooms, nil, &apiResRoom{})

				requireAPIError(t, err)
				assert.Equal(t, 1, httpClient.requestCount())
				assert.Zero(t, time.Since(start))
			})
		})
	}
}

// TestAPIDoRateLimitBounds verifies that a wait for a rate limit stops when the
// context ends with an error that keeps the Matrix error, and that a request rate-limited on every attempt fails after
// three retries.
func TestAPIDoRateLimitBounds(t *testing.T) {
	t.Parallel()

	t.Run("context ends during the wait", func(t *testing.T) {
		t.Parallel()

		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			time.AfterFunc(time.Second, cancel)

			start := time.Now()
			c, httpClient := newScriptedClient(t, rateLimited("5"))

			err := c.apiDo(ctx, http.MethodGet, apiJoinedRooms, nil, &apiResRoom{})
			require.ErrorIs(t, err, context.Canceled)

			requireAPIError(t, err)
			assert.Equal(t, 1, httpClient.requestCount())
			assert.Equal(t, time.Second, time.Since(start))
		})
	})

	t.Run("gives up after three retries", func(t *testing.T) {
		t.Parallel()

		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			c, httpClient := newScriptedClient(t,
				rateLimited("1"), rateLimited("1"), rateLimited("1"), rateLimited("1"))

			requireAPIError(t, c.apiDo(t.Context(), http.MethodGet, apiJoinedRooms, nil, &apiResRoom{}))
			assert.Equal(t, 4, httpClient.requestCount())
			assert.Equal(t, 3*time.Second, time.Since(start))
		})
	})
}

// TestAPIDoLogsRateLimitWait verifies that a wait for a rate limit logs a
// Debug record with the wait.
func TestAPIDoLogsRateLimitWait(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var logs strings.Builder

		c, _ := newScriptedClient(t, rateLimited("2"), ok(`{"joined_rooms":[]}`))
		c.logger = &standard.Logger{}
		c.logger.SetLogger(log.New(&logs, "", 0))

		require.NoError(t, c.apiDo(t.Context(), http.MethodGet, apiJoinedRooms, nil, &apiResRoom{}))
		assert.Equal(t, "DEBUG rate limited, waiting to retry wait=2s\n", logs.String())
	})
}

// TestRetryWait verifies that a usable Retry-After header sets the wait, even a
// zero wait from 0 seconds or a past date, and that the deprecated
// retry_after_ms is the fallback when the header is missing or unusable. A
// retry_after_ms too long for a duration becomes the longest wait. A status
// other than 429 gives no wait. [httpclient.RetryAfter] covers how the header
// is read.
func TestRetryWait(t *testing.T) {
	t.Parallel()

	// tests lists a Retry-After value and a retry_after_ms value with the wait
	// each should give. A zero status stands for 429.
	tests := []struct {
		name         string
		header       string
		retryAfterMS int64
		status       int
		want         time.Duration
	}{
		{name: "header", header: "7", want: 7 * time.Second},
		{name: "header wins over body", header: "1", retryAfterMS: 5000, want: time.Second},
		{name: "zero header wins over body", header: "0", retryAfterMS: 5000, want: 0},
		{name: "past date wins over body", header: time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat), retryAfterMS: 5000, want: 0},
		{name: "unusable header falls back to body", header: "-0", retryAfterMS: 300, want: 300 * time.Millisecond},
		{name: "unusable header without body", header: "later", want: noRetry},
		{name: "body only", retryAfterMS: 2500, want: 2500 * time.Millisecond},
		{name: "huge body", retryAfterMS: math.MaxInt64, want: math.MaxInt64},
		{name: "nothing", want: noRetry},
		{name: "another status", header: "7", retryAfterMS: 5000, status: http.StatusServiceUnavailable, want: noRetry},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			header := http.Header{}
			if tt.header != "" {
				header.Set("Retry-After", tt.header)
			}

			res := &http.Response{StatusCode: cmp.Or(tt.status, http.StatusTooManyRequests), Header: header}

			assert.Equal(t, tt.want, retryWait(res, &apiResError{RetryAfterMS: tt.retryAfterMS}))
		})
	}
}

// TestAPIDoContextErrors verifies that apiDo returns the context's error when
// the context ends before or during the request.
func TestAPIDoContextErrors(t *testing.T) {
	t.Parallel()

	t.Run("canceled before the request", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		c, _ := newScriptedClient(t, ok(`{}`))
		require.ErrorIs(t, c.apiDo(ctx, http.MethodPost, apiLogin, nil, &apiResLogin{}), context.Canceled)
	})

	t.Run("canceled during the request", func(t *testing.T) {
		t.Parallel()

		c, _ := newScriptedClient(t, reply{err: context.Canceled})
		require.ErrorIs(t, c.apiDo(t.Context(), http.MethodPost, apiLogin, nil, &apiResLogin{}), context.Canceled)
	})

	t.Run("deadline exceeded during the request", func(t *testing.T) {
		t.Parallel()

		c, _ := newScriptedClient(t, reply{err: context.DeadlineExceeded})
		require.ErrorIs(t, c.apiDo(t.Context(), http.MethodPost, apiLogin, nil, &apiResLogin{}), context.DeadlineExceeded)
	})
}

// TestGetJoinedRooms verifies that the joined rooms lookup returns the rooms,
// or an error and no rooms when the request fails.
func TestGetJoinedRooms(t *testing.T) {
	t.Parallel()

	// tests lists replies with the rooms they should produce.
	tests := []struct {
		name    string
		reply   reply
		want    []string
		wantErr bool
	}{
		{name: "request fails", reply: failed("mock error"), wantErr: true},
		{name: "two rooms", reply: ok(`{"joined_rooms":["!room1:matrix.example.com","!room2:matrix.example.com"]}`), want: []string{"!room1:matrix.example.com", "!room2:matrix.example.com"}},
		{name: "no rooms", reply: ok(`{"joined_rooms":[]}`), want: []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, _ := newScriptedClient(t, tt.reply)
			rooms, err := c.getJoinedRooms(t.Context())

			if tt.wantErr {
				require.Error(t, err)
				assert.Empty(t, rooms)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, rooms)
		})
	}
}

// TestJoinRoom verifies that joining a room returns its ID and sends an empty
// JSON object. It also checks that a failed request is reported, and that the
// room goes on the wire escaped as one path segment.
func TestJoinRoom(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		c, httpClient := newScriptedClient(t, ok(`{"room_id":"!joinedroom:matrix.example.com"}`))
		roomID, err := c.joinRoom(t.Context(), "#test:matrix.example.com")

		require.NoError(t, err)
		assert.Equal(t, "!joinedroom:matrix.example.com", roomID)
		assert.Equal(t, []string{"{}"}, httpClient.bodies, "the join request body must be an object, not null")
	})

	t.Run("failure", func(t *testing.T) {
		t.Parallel()

		c, _ := newScriptedClient(t, failed("mock error"))
		roomID, err := c.joinRoom(t.Context(), "#test:matrix.example.com")

		require.Error(t, err)
		assert.Empty(t, roomID)
	})

	t.Run("reply that breaks off", func(t *testing.T) {
		t.Parallel()

		c, _ := newScriptedClient(t, reply{status: http.StatusOK, rawBody: errorReadCloser{}})
		roomID, err := c.joinRoom(t.Context(), "#test:matrix.example.com")

		require.ErrorIs(t, err, httpbody.ErrReadFailed)
		assert.Empty(t, roomID)
	})

	t.Run("reply without a room ID", func(t *testing.T) {
		t.Parallel()

		c, _ := newScriptedClient(t, ok(`{}`))
		roomID, err := c.joinRoom(t.Context(), "#test:matrix.example.com")

		require.ErrorIs(t, err, ErrInvalidRoomID)
		assert.Empty(t, roomID)
	})

	t.Run("escaped alias", func(t *testing.T) {
		t.Parallel()

		c, httpClient := newScriptedClient(t, ok(`{"room_id":"!joinedroom:matrix.example.com"}`))
		_, err := c.joinRoom(t.Context(), "#a/../b?c:matrix.example.com")

		require.NoError(t, err)
		require.Len(t, httpClient.requests, 1)
		assert.Equal(t, apiRoomJoin+"%23a%2F..%2Fb%3Fc:matrix.example.com", httpClient.requests[0].URL.EscapedPath())
	})
}

// TestLoginLog verifies that a login logs the homeserver and device it
// reports at Debug, and leaves the access token out of the record.
func TestLoginLog(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	c, _ := newScriptedClient(t, ok(`{"access_token":"mytoken123","home_server":"matrix.example.com","device_id":"TESTDEVICE"}`))
	c.logger.SetLogger(log.New(&output, "", 0))

	require.NoError(t, c.loginPassword(t.Context(), "user", "password"))
	assert.Equal(t, "DEBUG logged in homeserver=matrix.example.com device=TESTDEVICE\n", output.String())
	assert.NotContains(t, output.String(), "myt")
}

// TestLoginLogWithPassword verifies that the password is removed from the homeserver and
// device that a login reports.
func TestLoginLogWithPassword(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	c, _ := newScriptedClient(t, ok(`{"access_token":"mytoken123","home_server":"SECRETword","device_id":"for SECRETword"}`))
	c.logger.SetLogger(log.New(&output, "", 0))

	require.NoError(t, c.loginPassword(t.Context(), "user", "SECRETword"))
	assert.Equal(t, "DEBUG logged in homeserver=[redacted] device=\"for [redacted]\"\n", output.String())
}

// TestLogin verifies that login reports a failed flows request. It reports
// unsupported flows when the homeserver offers no password flow, or when it
// answers the flows request with M_UNRECOGNIZED and still lists its versions.
// It logs in through the password flow when the homeserver offers one.
func TestLogin(t *testing.T) {
	t.Parallel()

	t.Run("flows request fails", func(t *testing.T) {
		t.Parallel()

		c, _ := newScriptedClient(t, failed("mock error"))
		err := c.login(t.Context(), "user", "password")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "login flows")
	})

	// A homeserver that signs users in only through single sign-on offers
	// these flows. The error names them and points to an access token.
	t.Run("single sign-on only", func(t *testing.T) {
		t.Parallel()

		c, _ := newScriptedClient(t, ok(`{"flows":[{"type":"m.login.sso"},{"type":"m.login.token"}]}`))
		err := c.login(t.Context(), "user", "password")

		require.ErrorIs(t, err, ErrUnsupportedLoginFlows)
		assert.EqualError(t, err,
			"homeserver offers no password login, so use an access token: its login flows are m.login.sso, m.login.token")
	})

	// unrecognized is a server's answer to a request for an endpoint it does
	// not serve.
	unrecognized := reply{
		status: http.StatusNotFound,
		body:   `{"errcode":"` + errCodeUnrecognized + `","error":"Unrecognized request"}`,
	}

	// A homeserver that offers only the OAuth 2.0 login API answers the flows
	// request with M_UNRECOGNIZED, as the spec advises, and lists its
	// versions.
	t.Run("OAuth 2.0 only", func(t *testing.T) {
		t.Parallel()

		c, httpClient := newScriptedClient(t, unrecognized, ok(`{"versions":["v1.15"]}`))
		err := c.login(t.Context(), "user", "password")

		require.ErrorIs(t, err, ErrUnsupportedLoginFlows)
		assert.Equal(t, errCodeUnrecognized, requireAPIError(t, err).Code)
		require.Len(t, httpClient.requests, 2)
		assert.Equal(t, apiVersions, httpClient.requests[1].URL.Path)
	})

	// A server that is not a homeserver's client API, such as its federation
	// port, answers both requests with M_UNRECOGNIZED. The error then names the
	// failed flows request instead of suggesting an access token.
	t.Run("not a client API", func(t *testing.T) {
		t.Parallel()

		c, _ := newScriptedClient(t, unrecognized, unrecognized)
		err := c.login(t.Context(), "user", "password")

		require.NotErrorIs(t, err, ErrUnsupportedLoginFlows)
		assert.Contains(t, err.Error(), "failed to get login flows")
	})

	// A versions reply that lists no versions, such as a proxy's empty JSON
	// object, does not show a homeserver either.
	t.Run("versions reply without versions", func(t *testing.T) {
		t.Parallel()

		c, _ := newScriptedClient(t, unrecognized, ok(`{}`))
		err := c.login(t.Context(), "user", "password")

		require.NotErrorIs(t, err, ErrUnsupportedLoginFlows)
		assert.Contains(t, err.Error(), "failed to get login flows")
	})

	t.Run("no flows", func(t *testing.T) {
		t.Parallel()

		c, _ := newScriptedClient(t, ok(`{"flows":[]}`))
		err := c.login(t.Context(), "user", "password")

		require.ErrorIs(t, err, ErrUnsupportedLoginFlows)
		assert.EqualError(t, err, "homeserver offers no password login, so use an access token: its login flows are none")
	})

	t.Run("password flow", func(t *testing.T) {
		t.Parallel()

		c, httpClient := newScriptedClient(t,
			ok(`{"flows":[{"type":"m.login.token"},{"type":"m.login.password"}]}`),
			ok(`{"access_token":"mytoken123","home_server":"matrix.example.com"}`),
		)

		require.NoError(t, c.login(t.Context(), "user", "password"))
		assert.Equal(t, "mytoken123", c.accessToken)

		// The flows lookup comes first, then the password login.
		require.Len(t, httpClient.requests, 2)
		assert.Equal(t, http.MethodGet, httpClient.requests[0].Method)
		assert.Equal(t, http.MethodPost, httpClient.requests[1].Method)
		assert.Equal(t, apiLogin, httpClient.requests[1].URL.Path)

		var request apiReqLogin
		require.NoError(t, json.Unmarshal([]byte(httpClient.bodies[1]), &request))
		assert.Equal(t, apiReqLogin{
			Type:       flowLoginPassword,
			Identifier: identifier{Type: idTypeUser, User: "user"},
			Password:   "password",
			DeviceID:   generateDeviceID("user", "matrix.example.com"),
		}, request)
	})
}

// TestLoginPassword verifies that a password login sends the user, password,
// and device ID and stores the access token, for plain and fully qualified
// user names. A failed request or a reply without a token fails the login and
// stores no token. The password stays out of the homeserver's error, which can
// repeat the request.
func TestLoginPassword(t *testing.T) {
	t.Parallel()

	// tests lists users that log in successfully.
	tests := []struct {
		name string
		user string
	}{
		{name: "plain user", user: "user"},
		{name: "fully qualified user", user: "@user:matrix.example.com"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, httpClient := newScriptedClient(t, ok(`{"access_token":"mytoken123","home_server":"matrix.example.com","user_id":"@user:matrix.example.com","device_id":"TESTDEVICE"}`))

			require.NoError(t, c.loginPassword(t.Context(), tt.user, "password"))
			assert.Equal(t, "mytoken123", c.accessToken)
			assert.Equal(t, apiReqLogin{
				Type:       flowLoginPassword,
				Identifier: identifier{Type: idTypeUser, User: tt.user},
				Password:   "password",
				DeviceID:   generateDeviceID(tt.user, "matrix.example.com"),
			}, loginRequest(t, httpClient))
		})
	}

	t.Run("request fails", func(t *testing.T) {
		t.Parallel()

		c, _ := newScriptedClient(t, failed("mock error"))
		require.Error(t, c.loginPassword(t.Context(), "user", "password"))
		assert.Empty(t, c.accessToken)
	})

	t.Run("error with the password", func(t *testing.T) {
		t.Parallel()

		refused := reply{status: http.StatusForbidden, body: `{"errcode":"M_FORBIDDEN","error":"Invalid password SECRET\\\"word"}`}

		c, _ := newScriptedClient(t, refused)
		require.EqualError(t, c.loginPassword(t.Context(), "user", `SECRET"word`), "failed to log in: unexpected HTTP status: 403 Forbidden: M_FORBIDDEN: Invalid password [redacted]")
	})

	t.Run("reply without a token", func(t *testing.T) {
		t.Parallel()

		c, _ := newScriptedClient(t, ok(`{"home_server":"matrix.example.com","device_id":"TESTDEVICE"}`))
		require.ErrorIs(t, c.loginPassword(t.Context(), "user", "password"), ErrLoginReplyWithoutToken)
		assert.Empty(t, c.accessToken)
	})
}

// TestSendMessage verifies that a send without rooms looks up the joined rooms,
// and a send with rooms joins them.
func TestSendMessage(t *testing.T) {
	t.Parallel()

	// tests lists rooms with the API path the first request should use.
	tests := []struct {
		name     string
		rooms    []string
		wantPath string
	}{
		{name: "no rooms", rooms: nil, wantPath: apiJoinedRooms},
		{name: "explicit rooms", rooms: []string{"#room:matrix.example.com"}, wantPath: "/_matrix/client/v3/join/#room:matrix.example.com"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, httpClient := newScriptedClient(t, failed("mock error"))

			content := apiReqSend{Body: "test message", FormattedBody: ""}

			assert.Equal(t, 1, errorCount(c.sendMessage(t.Context(), content, tt.rooms)))
			require.Len(t, httpClient.requests, 1)
			assert.Equal(t, tt.wantPath, httpClient.requests[0].URL.Path)
		})
	}
}

// TestSendMessageToRoom verifies that a failed message request is reported. It
// also checks that a room ID without the ! sigil is rejected without a request,
// and that a room ID goes on the wire escaped as one path segment. A success
// reply that breaks off or is over [httpbody.MaxSize] counts as sent, because
// the homeserver reports every failure with an error status. An error reply that
// breaks off fails. A success reply that is not JSON fails too.
func TestSendMessageToRoom(t *testing.T) {
	t.Parallel()

	t.Run("failure", func(t *testing.T) {
		t.Parallel()

		c, _ := newScriptedClient(t, failed("mock error"))
		require.Error(t, c.sendMessageToRoom(t.Context(), testEvent, "!room:matrix.example.com"))
	})

	t.Run("success reply that breaks off", func(t *testing.T) {
		t.Parallel()

		c, httpClient := newScriptedClient(t, reply{status: http.StatusOK, rawBody: errorReadCloser{}})
		require.NoError(t, c.sendMessageToRoom(t.Context(), testEvent, "!room:matrix.example.com"))
		assert.Len(t, httpClient.requests, 1)
	})

	t.Run("oversized success reply", func(t *testing.T) {
		t.Parallel()

		c, httpClient := newScriptedClient(t, ok(`{"event_id":"$event"}`+strings.Repeat(" ", httpbody.MaxSize)))
		require.NoError(t, c.sendMessageToRoom(t.Context(), testEvent, "!room:matrix.example.com"))
		assert.Len(t, httpClient.requests, 1)
	})

	t.Run("error reply that breaks off", func(t *testing.T) {
		t.Parallel()

		c, _ := newScriptedClient(t, reply{status: http.StatusInternalServerError, rawBody: errorReadCloser{}})
		require.ErrorIs(t, c.sendMessageToRoom(t.Context(), testEvent, "!room:matrix.example.com"), ErrUnexpectedStatus)
	})

	t.Run("success reply that is not JSON", func(t *testing.T) {
		t.Parallel()

		c, _ := newScriptedClient(t, ok("<html>Sign in to the network</html>"))
		require.Error(t, c.sendMessageToRoom(t.Context(), testEvent, "!room:matrix.example.com"))
	})

	t.Run("room ID without the sigil", func(t *testing.T) {
		t.Parallel()

		c, httpClient := newScriptedClient(t)
		require.ErrorIs(t, c.sendMessageToRoom(t.Context(), testEvent, ".."), ErrInvalidRoomID)
		assert.Empty(t, httpClient.requests)
	})

	t.Run("escaped room ID", func(t *testing.T) {
		t.Parallel()

		c, httpClient := newScriptedClient(t, ok(`{"event_id":"$event"}`))
		require.NoError(t, c.sendMessageToRoom(t.Context(), testEvent, "!a/../b?c:matrix.example.com"))
		require.Len(t, httpClient.requests, 1)
		assert.True(t, strings.HasPrefix(
			httpClient.requests[0].URL.EscapedPath(),
			apiRooms+"!a%2F..%2Fb%3Fc:matrix.example.com"+apiSendMessage,
		), httpClient.requests[0].URL.EscapedPath())
	})
}

// TestSendToExplicitRooms verifies that aliases and room IDs are joined before
// sending. Empty rooms are rejected without requests. One error is reported
// for each failed room.
func TestSendToExplicitRooms(t *testing.T) {
	t.Parallel()

	joined := ok(`{"room_id":"!roomid:matrix.example.com"}`)
	sent := ok(`{"event_id":"$eventid"}`)

	// tests lists rooms and replies with the number of errors and requests the
	// send should produce.
	tests := []struct {
		name         string
		rooms        []string
		replies      []reply
		wantErrs     int
		wantRequests int
		wantErr      error
	}{
		{name: "join fails", rooms: []string{"#room:matrix.example.com"}, replies: []reply{failed("mock error")}, wantErrs: 1, wantRequests: 1},
		{name: "join and send", rooms: []string{"#room:matrix.example.com"}, replies: []reply{joined, sent}, wantRequests: 2},
		{name: "send fails after join", rooms: []string{"#room:matrix.example.com"}, replies: []reply{joined, failed("send error")}, wantErrs: 1, wantRequests: 2},
		{name: "alias and room ID", rooms: []string{"#room:matrix.example.com", "!roomid:matrix.example.com"}, replies: []reply{joined, sent, joined, sent}, wantRequests: 4},
		{name: "empty room", rooms: []string{""}, wantErrs: 1, wantErr: ErrEmptyRoom},
		{
			name:         "one of two rooms fails",
			rooms:        []string{"#room1:matrix.example.com", "#room2:matrix.example.com"},
			replies:      []reply{joined, sent, joined, failed("send error")},
			wantErrs:     1,
			wantRequests: 4,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, httpClient := newScriptedClient(t, tt.replies...)
			err := c.sendToExplicitRooms(t.Context(), tt.rooms, testEvent)

			assert.Equal(t, tt.wantErrs, errorCount(err))
			assert.Equal(t, tt.wantRequests, httpClient.requestCount())

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			}
		})
	}
}

// TestSendToExplicitRoomsContextEnded verifies that a send whose context has
// ended sends to no room and reports the context's error once. The scripted
// client fails the test on any request.
func TestSendToExplicitRoomsContextEnded(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	c, httpClient := newScriptedClient(t)
	err := c.sendToExplicitRooms(ctx, []string{"!a:matrix.example.com", "!b:matrix.example.com"}, testEvent)

	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, 1, errorCount(err))
	assert.Zero(t, httpClient.requestCount())
}

// TestSendToJoinedRooms verifies that the message goes to every joined room and
// that one error is reported for a failed lookup, each failed room, or an
// account in no room.
func TestSendToJoinedRooms(t *testing.T) {
	t.Parallel()

	sent := ok(`{"event_id":"$eventid"}`)

	// tests lists replies with the number of errors the send should produce,
	// and the error it should match when one is named.
	tests := []struct {
		wantErr  error
		name     string
		replies  []reply
		wantErrs int
	}{
		{name: "lookup fails", replies: []reply{failed("mock error")}, wantErrs: 1},
		{name: "no joined rooms", replies: []reply{ok(`{"joined_rooms":[]}`)}, wantErrs: 1, wantErr: ErrNoJoinedRooms},
		{name: "reply without the list", replies: []reply{ok(`{}`)}, wantErrs: 1, wantErr: ErrNoJoinedRooms},
		{name: "one room", replies: []reply{ok(`{"joined_rooms":["!room1:matrix.example.com"]}`), sent}},
		{name: "send fails", replies: []reply{ok(`{"joined_rooms":["!room1:matrix.example.com"]}`), failed("send error")}, wantErrs: 1},
		{
			name:     "one of two rooms fails",
			replies:  []reply{ok(`{"joined_rooms":["!room1:matrix.example.com","!room2:matrix.example.com"]}`), sent, failed("send error")},
			wantErrs: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, _ := newScriptedClient(t, tt.replies...)
			err := c.sendToJoinedRooms(t.Context(), testEvent)

			assert.Equal(t, tt.wantErrs, errorCount(err))

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			}
		})
	}
}

// TestSetAuthorizationHeader verifies that the access token is sent as a bearer
// token, replacing any existing header, and that no header is set without one.
func TestSetAuthorizationHeader(t *testing.T) {
	t.Parallel()

	// tests lists access tokens and existing headers with the header to expect.
	tests := []struct {
		name     string
		token    string
		existing string
		want     string
	}{
		{name: "token", token: "test-token-123", want: "Bearer test-token-123"},
		{name: "no token", token: "", want: ""},
		{name: "replaces existing header", token: "new-token", existing: "Existing-Token", want: "Bearer new-token"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://matrix.example.com/_matrix", http.NoBody)
			require.NoError(t, err)

			if tt.existing != "" {
				req.Header.Set("Authorization", tt.existing)
			}

			(&client{accessToken: tt.token}).setAuthorizationHeader(req)

			assert.Equal(t, tt.want, req.Header.Get("Authorization"))
		})
	}
}

// TestAppendTransactionID verifies that transaction IDs are unique and use
// the timestamp-hex format.
func TestAppendTransactionID(t *testing.T) {
	t.Parallel()

	first, second := string(appendTransactionID(nil)), string(appendTransactionID(nil))

	assert.NotEqual(t, first, second)
	assert.Regexp(t, `^[0-9]+-[a-f0-9]+$`, first)
}

// TestGenerateDeviceID verifies that device IDs are deterministic per user and
// host, use the SH-prefixed alphanumeric format, and ignore default ports.
//
// An IPv6 host gives one ID with or without a default port. The IDs of a
// hostname and of IPv6 hosts written without a default port are pinned, so a
// change to the normalization cannot give those configs a new device.
func TestGenerateDeviceID(t *testing.T) {
	t.Parallel()

	base := generateDeviceID("user", "matrix.example.com")
	assert.Equal(t, "SHSAXwDDjT", base, "a hostname's ID does not change")

	assert.Equal(t, base, generateDeviceID("user", "matrix.example.com"), "the same user and host give the same ID")
	assert.NotEqual(t, base, generateDeviceID("user1", "matrix.example.com"), "users get different IDs")
	assert.NotEqual(t, base, generateDeviceID("user", "matrix2.example.com"), "hosts get different IDs")

	for _, user := range []string{"user", "", "@user:matrix.example.com"} {
		id := generateDeviceID(user, "matrix.example.com")
		assert.Regexp(t, `^SH[A-Za-z0-9]{8}$`, id, "user %q", user)
		assert.Equal(t, id, generateDeviceID(user, "matrix.example.com"), "user %q", user)
	}

	assert.Equal(t, base, generateDeviceID("user", "matrix.example.com:443"), "the default HTTPS port is ignored")
	assert.Equal(t, base, generateDeviceID("user", "matrix.example.com:80"), "the default HTTP port is ignored")
	assert.NotEqual(t, base, generateDeviceID("user", "matrix.example.com:8008"), "other ports change the ID")

	ipv6 := generateDeviceID("user", "[2001:db8::1]")
	assert.Equal(t, "SHCa3HbB8l", ipv6, "an IPv6 host without a port keeps its ID")
	assert.Equal(t, "SHCdhptpoL", generateDeviceID("user", "[2001:db8::1]:8448"), "an IPv6 host with another port keeps its ID")
	assert.Equal(t, ipv6, generateDeviceID("user", "[2001:db8::1]:443"), "the default HTTPS port is ignored for IPv6")
	assert.Equal(t, ipv6, generateDeviceID("user", "[2001:db8::1]:80"), "the default HTTP port is ignored for IPv6")
	assert.NotEqual(t, ipv6, generateDeviceID("user", "[2001:db8::1]:8448"), "other ports change the ID for IPv6")
}

// RoundTrip fails the request with the transport's error.
//
// Returns:
//   - *http.Response: always nil.
//   - error: the transport's error.
func (f failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, f.err
}

// TestDefaultHTTPClientDo verifies that the deprecated DefaultHTTPClient
// still sends through its client and redacts the URL in a transport error.
func TestDefaultHTTPClientDo(t *testing.T) {
	t.Parallel()

	errTransport := errors.New("transport failure")
	client := &DefaultHTTPClient{client: &http.Client{Transport: failingTransport{err: errTransport}}}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://matrix.example.com/SECRETpath", http.NoBody)
	require.NoError(t, err)

	res, err := client.Do(req)

	require.ErrorIs(t, err, errTransport)
	assert.Nil(t, res)
	assert.NotContains(t, err.Error(), "SECRETpath")
	assert.Contains(t, err.Error(), "matrix.example.com")

	t.Run("zero value", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://matrix.example.com/", http.NoBody)
		require.NoError(t, err)

		_, err = (&DefaultHTTPClient{}).Do(req)
		require.ErrorIs(t, err, context.Canceled)
	})
}

// errorCount returns how many errors err holds.
//
// Parameters:
//   - err: the error, which may join several.
//
// Returns:
//   - int: 0 for nil, the number of joined errors, or 1 otherwise.
func errorCount(err error) int {
	if err == nil {
		return 0
	}

	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		return len(joined.Unwrap())
	}

	return 1
}

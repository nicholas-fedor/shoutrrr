package pushbullet

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	"github.com/nicholas-fedor/shoutrrr/pkg/types/mocks"
	"github.com/nicholas-fedor/shoutrrr/pkg/util/jsonclient"
)

// capturedRequest records the parts of a request that an HTTP client received.
type capturedRequest struct {
	// deadline is the deadline of the request's context.
	deadline time.Time
	// method is the request method.
	method string
	// url is the full request URL.
	url string
	// contentType is the request's Content-Type header.
	contentType string
	// accessToken is the request's Access-Token header.
	accessToken string
	// body is the request body.
	body string
}

// cannedResponse is a response the fake Pushbullet API returns.
type cannedResponse struct {
	// body is the response body.
	body string
	// statusCode is the response status code.
	statusCode int
}

// createdPush is the body the Pushbullet API returns for a created push,
// which is the push.
const createdPush = `{"iden":"ujpah72o0sjAoRtnM0jc","type":"note","title":"Shoutrrr notification","body":"Message","active":true}`

// invalidTokenBody is the body the Pushbullet API returns for a missing or
// invalid access token.
const invalidTokenBody = `{"error":{"cat":"~(=^‥^)","message":"Access token is missing or invalid.","type":"invalid_request"}}`

// errTransport is the transport failure returned by the failing HTTP client.
var errTransport = errors.New("transport failure")

// newRespondingClient returns a mock HTTP client that expects one request for
// each response, records the requests, and answers them in order.
//
// Parameters:
//   - t: the test that owns the mock.
//   - responses: the responses, one for each expected request.
//
// Returns:
//   - *mocks.MockHTTPClient: the client.
//   - *[]capturedRequest: the requests, appended as the client receives them.
func newRespondingClient(t *testing.T, responses ...cannedResponse) (*mocks.MockHTTPClient, *[]capturedRequest) {
	t.Helper()

	captured := &[]capturedRequest{}
	client := mocks.NewMockHTTPClient(t)
	client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
		body, err := io.ReadAll(req.Body)
		require.NoError(t, err)

		response := responses[len(*captured)]
		deadline, _ := req.Context().Deadline()

		*captured = append(*captured, capturedRequest{
			deadline:    deadline,
			method:      req.Method,
			url:         req.URL.String(),
			contentType: req.Header.Get("Content-Type"),
			accessToken: req.Header.Get("Access-Token"),
			body:        string(body),
		})

		return &http.Response{
			Status:     http.StatusText(response.statusCode),
			StatusCode: response.statusCode,
			Body:       io.NopCloser(strings.NewReader(response.body)),
		}, nil
	}).Times(len(responses))

	return client, captured
}

// newTestService returns a service initialized from rawURL that logs to the
// test output.
//
// Parameters:
//   - tb: the test or benchmark.
//   - rawURL: the service URL.
//
// Returns:
//   - *Service: the service.
func newTestService(tb testing.TB, rawURL string) *Service {
	tb.Helper()

	service := &Service{}
	require.NoError(tb, service.Initialize(parseTestURL(tb, rawURL), log.New(tb.Output(), "", 0)))

	return service
}

// newServiceWithConfig returns a service that uses config without parsing a
// URL, for configs a URL cannot produce.
//
// Parameters:
//   - config: the service config.
//
// Returns:
//   - *Service: the service.
func newServiceWithConfig(config *Config) *Service {
	return &Service{Config: config, pkr: format.NewPropKeyResolver(config)}
}

// TestGetID verifies that the service identifies itself by its scheme.
func TestGetID(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "pushbullet", (&Service{}).GetID())
}

// TestInitialize verifies that Initialize applies the default title, parses
// the service URL, and rejects a token of the wrong length.
func TestInitialize(t *testing.T) {
	t.Parallel()

	t.Run("valid URL", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, "pushbullet://"+testToken+"/device")

		assert.Equal(t, &Config{Token: testToken, Targets: []string{"device"}, Title: "Shoutrrr notification"}, service.Config)

		client, ok := service.client.Client().(*http.Client)
		require.True(t, ok)
		assert.Zero(t, client.Timeout)
	})

	t.Run("short token", func(t *testing.T) {
		t.Parallel()

		err := (&Service{}).Initialize(parseTestURL(t, "pushbullet://shorttoken/device"), log.New(t.Output(), "", 0))

		require.ErrorIs(t, err, ErrTokenIncorrectSize)
	})
}

// TestSend verifies the requests a send makes: one authenticated JSON POST to
// the pushes endpoint for each target, in order, with the target in the field
// that matches its kind.
func TestSend(t *testing.T) {
	t.Parallel()

	// tests lists service URLs and params with the request bodies the send
	// should produce.
	tests := []struct {
		params     *types.Params
		name       string
		rawURL     string
		wantBodies []string
	}{
		{
			name:   "no target",
			rawURL: "pushbullet://" + testToken,
			wantBodies: []string{
				`{"type":"note","title":"Shoutrrr notification","body":"Message","email":"","channel_tag":"","device_iden":""}`,
			},
		},
		{
			name:   "device, email, and channel targets",
			rawURL: "pushbullet://" + testToken + "/device/iam@email.com#channel",
			wantBodies: []string{
				`{"type":"note","title":"Shoutrrr notification","body":"Message","email":"","channel_tag":"","device_iden":"device"}`,
				`{"type":"note","title":"Shoutrrr notification","body":"Message","email":"iam@email.com","channel_tag":"","device_iden":""}`,
				`{"type":"note","title":"Shoutrrr notification","body":"Message","email":"","channel_tag":"channel","device_iden":""}`,
			},
		},
		{
			name:   "title param",
			rawURL: "pushbullet://" + testToken + "/device?title=Configured",
			params: &types.Params{"title": "Override"},
			wantBodies: []string{
				`{"type":"note","title":"Override","body":"Message","email":"","channel_tag":"","device_iden":"device"}`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			responses := make([]cannedResponse, len(tt.wantBodies))
			for i := range responses {
				responses[i] = cannedResponse{statusCode: http.StatusOK, body: createdPush}
			}

			service := newTestService(t, tt.rawURL)
			client, captured := newRespondingClient(t, responses...)
			service.SetHTTPClient(client)

			require.NoError(t, service.Send("Message", tt.params))

			require.Len(t, *captured, len(tt.wantBodies))

			for i, request := range *captured {
				assert.Equal(t, http.MethodPost, request.method)
				assert.Equal(t, pushesEndpoint, request.url)
				assert.Equal(t, "application/json", request.contentType)
				assert.Equal(t, testToken, request.accessToken)
				assert.JSONEq(t, tt.wantBodies[i], request.body)
			}
		})
	}
}

// TestSendChecksConfig verifies that a send checks the access token of a
// config built in code before any request. A config without targets pushes to
// all devices, as a URL without a path does.
func TestSendChecksConfig(t *testing.T) {
	t.Parallel()

	t.Run("invalid token", func(t *testing.T) {
		t.Parallel()

		service := newServiceWithConfig(&Config{Token: "short", Title: "", Targets: []string{"device"}})
		service.SetHTTPClient(mocks.NewMockHTTPClient(t))

		require.ErrorIs(t, service.Send("Message", nil), ErrTokenIncorrectSize)
	})

	t.Run("no targets", func(t *testing.T) {
		t.Parallel()

		service := newServiceWithConfig(&Config{Token: testToken, Title: "Title", Targets: nil})
		client, captured := newRespondingClient(t, cannedResponse{statusCode: http.StatusOK, body: createdPush})
		service.SetHTTPClient(client)

		require.NoError(t, service.Send("Message", nil))
		require.Len(t, *captured, 1)
		assert.JSONEq(t,
			`{"type":"note","title":"Title","body":"Message","email":"","channel_tag":"","device_iden":""}`,
			(*captured)[0].body)
	})
}

// TestSendParamsLeaveConfigUnchanged verifies that params apply to a copy of
// the config for one send, so the stored config and the next send keep the
// configured title.
func TestSendParamsLeaveConfigUnchanged(t *testing.T) {
	t.Parallel()

	service := newTestService(t, "pushbullet://"+testToken+"/device?title=Configured")
	want := *service.Config

	client, _ := newRespondingClient(t, cannedResponse{statusCode: http.StatusOK, body: createdPush})
	service.SetHTTPClient(client)

	require.NoError(t, service.Send("Message", &types.Params{"title": "Override"}))
	assert.Equal(t, want, *service.Config)

	client, captured := newRespondingClient(t, cannedResponse{statusCode: http.StatusOK, body: createdPush})
	service.SetHTTPClient(client)

	require.NoError(t, service.Send("Message", nil))
	require.Len(t, *captured, 1)
	assert.JSONEq(t, `{"type":"note","title":"Configured","body":"Message","email":"","channel_tag":"","device_iden":"device"}`,
		(*captured)[0].body)
}

// TestSendResponses verifies that a push counts as sent once the API accepts
// it. The API's copy of the push may differ from the request, as when the
// push was deleted at once, and a reply may leave fields out.
func TestSendResponses(t *testing.T) {
	t.Parallel()

	// tests lists successful replies by their body.
	tests := []struct {
		name string
		body string
	}{
		{name: "created push", body: createdPush},
		{name: "copy differs from the request", body: `{"iden":"ujpah72o0sjAoRtnM0jc","type":"link","title":"","body":"Message, edited","active":false}`},
		{name: "empty object", body: `{}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newTestService(t, "pushbullet://"+testToken+"/device")
			client, _ := newRespondingClient(t, cannedResponse{statusCode: http.StatusOK, body: tt.body})
			service.SetHTTPClient(client)

			require.NoError(t, service.Send("Message", nil))
		})
	}
}

// TestSendCutOffReply verifies how a send treats a reply whose body breaks off.
// A success status counts as sent, because Pushbullet reports every failure with an
// error status. An error status and a page that is not JSON fail.
func TestSendCutOffReply(t *testing.T) {
	t.Parallel()

	// tests lists what each reply holds before its body breaks off.
	tests := []struct {
		name       string
		body       string
		statusCode int
		wantErr    bool
	}{
		{name: "success before any byte", statusCode: http.StatusOK, body: ""},
		{name: "success inside the reply", statusCode: http.StatusOK, body: `{"iden":"abc",`},
		{name: "success status with an HTML page", statusCode: http.StatusOK, body: "<html>", wantErr: true},
		{name: "error status", statusCode: http.StatusInternalServerError, body: `{"iden":"abc",`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := mocks.NewMockHTTPClient(t)
			client.EXPECT().Do(mock.Anything).Return(&http.Response{
				StatusCode: tt.statusCode,
				Status:     http.StatusText(tt.statusCode),
				Body:       io.NopCloser(io.MultiReader(strings.NewReader(tt.body), iotest.ErrReader(io.ErrUnexpectedEOF))),
			}, nil).Once()

			service := newTestService(t, "pushbullet://"+testToken+"/device")
			service.SetHTTPClient(client)

			err := service.Send("Message", nil)
			if tt.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
		})
	}
}

// TestSendContextErrors verifies how a send fails:
//   - It reports the status and the API's error message, naming the target.
//   - It wraps other request errors.
//   - It fails a redirect with its status, even when the body is JSON.
//   - It rejects a reply that is not JSON, whatever its status.
//   - It keeps sending to the targets after a failing one.
//   - It rejects an unknown param before any request.
//   - It sends nothing when the caller's context is already canceled.
//   - It skips the remaining targets once the context ends.
func TestSendContextErrors(t *testing.T) {
	t.Parallel()

	t.Run("API error", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, "pushbullet://"+testToken+"/device")
		client, _ := newRespondingClient(t, cannedResponse{statusCode: http.StatusUnauthorized, body: invalidTokenBody})
		service.SetHTTPClient(client)

		err := service.SendContext(t.Context(), "Message", nil)

		responseErr, ok := errors.AsType[*ResponseError](err)
		require.True(t, ok, "error %v is not a *ResponseError", err)
		assert.Equal(t, "invalid_request", responseErr.ErrorData.Type)
		assert.EqualError(t, err, `sending to target "device": API error: got unexpected HTTP status: 401 Unauthorized: Access token is missing or invalid.`)
	})

	t.Run("error status without a JSON body", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, "pushbullet://"+testToken+"/device")
		client, _ := newRespondingClient(t, cannedResponse{statusCode: http.StatusBadGateway, body: "<html>Bad Gateway</html>"})
		service.SetHTTPClient(client)

		err := service.SendContext(t.Context(), "Message", nil)

		require.ErrorIs(t, err, jsonclient.ErrUnexpectedStatus)
		assert.Contains(t, err.Error(), "failed to push")
	})

	// A redirect the HTTP client did not follow carries no API error, even
	// when its body is JSON.
	t.Run("redirect with a success body", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, "pushbullet://"+testToken+"/device")
		client, _ := newRespondingClient(t, cannedResponse{statusCode: http.StatusTemporaryRedirect, body: createdPush})
		service.SetHTTPClient(client)

		err := service.SendContext(t.Context(), "Message", nil)

		require.ErrorIs(t, err, jsonclient.ErrUnexpectedStatus)
		assert.Contains(t, err.Error(), "failed to push")
	})

	// An intermediate server can answer 200 with a page of its own, so a reply
	// that is not JSON fails even with a success status.
	t.Run("success status without a JSON body", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, "pushbullet://"+testToken+"/device")
		client, _ := newRespondingClient(t, cannedResponse{statusCode: http.StatusOK, body: "<html>Sign in to the network</html>"})
		service.SetHTTPClient(client)

		err := service.SendContext(t.Context(), "Message", nil)

		jsonErr, ok := errors.AsType[jsonclient.Error](err)
		require.True(t, ok, "error %v is not a jsonclient.Error", err)
		assert.Equal(t, http.StatusOK, jsonErr.StatusCode)
		require.NotErrorIs(t, err, jsonclient.ErrUnexpectedStatus)
		assert.Contains(t, err.Error(), "failed to push")
	})

	t.Run("transport error", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, "pushbullet://"+testToken+"/device")
		client := mocks.NewMockHTTPClient(t)
		client.EXPECT().Do(mock.Anything).Return(nil, errTransport).Once()
		service.SetHTTPClient(client)

		require.ErrorIs(t, service.SendContext(t.Context(), "Message", nil), errTransport)
	})

	t.Run("keeps sending after a failing target", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, "pushbullet://"+testToken+"/first/second")
		client, captured := newRespondingClient(t,
			cannedResponse{statusCode: http.StatusUnauthorized, body: invalidTokenBody},
			cannedResponse{statusCode: http.StatusOK, body: createdPush},
		)
		service.SetHTTPClient(client)

		err := service.SendContext(t.Context(), "Second", nil)

		require.Error(t, err)
		assert.Contains(t, err.Error(), `target "first"`)
		assert.NotContains(t, err.Error(), `target "second"`)
		require.Len(t, *captured, 2)
		assert.JSONEq(t, `{"type":"note","title":"Shoutrrr notification","body":"Second","email":"","channel_tag":"","device_iden":"second"}`,
			(*captured)[1].body)
	})

	t.Run("names every failing target", func(t *testing.T) {
		t.Parallel()

		rejected := cannedResponse{statusCode: http.StatusUnauthorized, body: invalidTokenBody}

		service := newTestService(t, "pushbullet://"+testToken+"/first/second")
		client, captured := newRespondingClient(t, rejected, rejected)
		service.SetHTTPClient(client)

		err := service.SendContext(t.Context(), "Message", nil)

		require.Error(t, err)
		assert.Contains(t, err.Error(), `target "first"`)
		assert.Contains(t, err.Error(), `target "second"`)
		assert.Len(t, *captured, 2)
	})

	t.Run("unknown param", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, "pushbullet://"+testToken+"/device")
		// The mock has no expectations, so a request fails the test.
		service.SetHTTPClient(mocks.NewMockHTTPClient(t))

		err := service.SendContext(t.Context(), "Message", &types.Params{"foo": "bar"})

		require.ErrorIs(t, err, format.ErrInvalidConfigKey)
	})

	t.Run("canceled context", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		service := newTestService(t, "pushbullet://"+testToken)
		// The mock has no expectations, so a request fails the test.
		service.SetHTTPClient(mocks.NewMockHTTPClient(t))

		require.ErrorIs(t, service.SendContext(ctx, "message", nil), context.Canceled)
	})

	t.Run("canceled between targets", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(t.Context())
		t.Cleanup(cancel)

		// The client expects one request, so a request to the second target
		// fails the test.
		client := mocks.NewMockHTTPClient(t)
		client.EXPECT().Do(mock.Anything).RunAndReturn(func(*http.Request) (*http.Response, error) {
			cancel()

			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader(createdPush)),
			}, nil
		}).Once()

		service := newTestService(t, "pushbullet://"+testToken+"/first/second")
		service.SetHTTPClient(client)

		require.ErrorIs(t, service.SendContext(ctx, "Message", nil), context.Canceled)
	})
}

// TestSendShares verifies that each target's request may use an equal share of
// the time left, so a target that does not answer cannot use up the others'
// time. The first of two gets half of the budget, and the last gets the rest.
func TestSendShares(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		note := cannedResponse{
			statusCode: http.StatusOK,
			body:       createdPush,
		}
		client, captured := newRespondingClient(t, note, note)

		service := newTestService(t, "pushbullet://"+testToken+"/first/second")
		service.SetHTTPClient(client)

		start := time.Now()
		budget := service.ServiceTimeout(nil)

		require.NoError(t, service.Send("Message", nil))
		assert.Equal(t, []time.Time{start.Add(budget / 2), start.Add(budget)},
			requestDeadlines(*captured))
	})
}

// TestServiceTimeout verifies that the send budget is 10 seconds for each
// target, and at least 10 seconds.
//
// Empty targets in a config built in code do not count, since the send drops
// them.
func TestServiceTimeout(t *testing.T) {
	t.Parallel()

	// tests lists services and params with the budget each should get.
	tests := []struct {
		service *Service
		params  *types.Params
		name    string
		want    time.Duration
	}{
		{name: "uninitialized service", service: &Service{}, want: 10 * time.Second},
		{name: "no targets", service: newServiceWithConfig(&Config{}), want: 10 * time.Second},
		{name: "one target", service: newTestService(t, "pushbullet://"+testToken+"/dev1"), want: 10 * time.Second},
		{name: "empty targets", service: newServiceWithConfig(&Config{Targets: []string{"", "dev1", ""}}), want: 10 * time.Second},
		{
			name:    "three targets",
			service: newTestService(t, "pushbullet://"+testToken+"/dev1/dev2/dev3"),
			want:    30 * time.Second,
		},
		{
			name:    "invalid param keeps the stored targets",
			service: newTestService(t, "pushbullet://"+testToken+"/dev1/dev2"),
			params:  &types.Params{"foo": "bar"},
			want:    20 * time.Second,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.service.ServiceTimeout(tt.params))
		})
	}
}

// TestSetHTTPClient verifies that sends use the client SetHTTPClient installs,
// or the default client that nil restores.
func TestSetHTTPClient(t *testing.T) {
	t.Parallel()

	// tests lists the clients to set and the HTTP client each should leave.
	tests := []struct {
		client     types.HTTPClient
		name       string
		wantCustom bool
	}{
		{name: "custom client", client: mocks.NewMockHTTPClient(t), wantCustom: true},
		{name: "nil", client: nil},
		{name: "nil *http.Client", client: (*http.Client)(nil)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newTestService(t, "pushbullet://"+testToken+"/device")
			service.SetHTTPClient(mocks.NewMockHTTPClient(t))
			service.SetHTTPClient(tt.client)

			if tt.wantCustom {
				assert.Same(t, tt.client, service.client.Client())
			} else {
				assert.IsType(t, &http.Client{}, service.client.Client())
			}
		})
	}
}

// requestDeadlines returns the deadline of each captured request.
//
// Parameters:
//   - captured: the captured requests.
//
// Returns:
//   - []time.Time: the deadlines, in order.
func requestDeadlines(captured []capturedRequest) []time.Time {
	deadlines := make([]time.Time, 0, len(captured))
	for _, request := range captured {
		deadlines = append(deadlines, request.deadline)
	}

	return deadlines
}

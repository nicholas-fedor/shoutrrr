package pagerduty

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/internal/jsonopts"
	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	"github.com/nicholas-fedor/shoutrrr/pkg/types/mocks"
)

// capturedRequest records the parts of a request that an HTTP client received.
type capturedRequest struct {
	// method is the request method.
	method string
	// url is the full request URL.
	url string
	// contentType is the request's Content-Type header.
	contentType string
	// body is the request body.
	body string
}

// Values shared by the service tests.
const (
	// testServiceURL is a service URL with the PagerDuty events host and port.
	testServiceURL = "pagerduty://events.pagerduty.com:443/" + testIntegrationKey
	// testEndpoint is the events endpoint testServiceURL posts to.
	testEndpoint = "https://events.pagerduty.com:443/v2/enqueue"
	// acceptedBody is the body of an accepted event.
	acceptedBody = `{"status":"success","message":"Event processed","dedup_key":"srv01/HTTP"}`
	// invalidEventBody is the body of a rejected event.
	invalidEventBody = `{"status":"invalid event","message":"Event object is invalid","errors":["Length of 'routing_key' is incorrect (should be 32 characters)"]}`
)

// errTransport is the transport failure returned by the failing HTTP client.
var errTransport = errors.New("transport failure")

// newRespondingClient returns a mock HTTP client that expects one request,
// records it, and answers with the given status code and body.
//
// Parameters:
//   - t: the test that owns the mock.
//   - statusCode: the response status code.
//   - body: the response body.
//
// Returns:
//   - *mocks.MockHTTPClient: the client.
//   - *capturedRequest: the request, filled in once the client receives it.
func newRespondingClient(t *testing.T, statusCode int, body string) (*mocks.MockHTTPClient, *capturedRequest) {
	t.Helper()

	captured := &capturedRequest{}
	client := mocks.NewMockHTTPClient(t)
	client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
		requestBody, err := io.ReadAll(req.Body)
		require.NoError(t, err)

		*captured = capturedRequest{
			method:      req.Method,
			url:         req.URL.String(),
			contentType: req.Header.Get("Content-Type"),
			body:        string(requestBody),
		}

		return &http.Response{StatusCode: statusCode, Body: io.NopCloser(strings.NewReader(body))}, nil
	}).Once()

	return client, captured
}

// newTestService returns a service initialized from rawURL that logs to the
// test output.
//
// Parameters:
//   - t: the test.
//   - rawURL: the service URL.
//
// Returns:
//   - *Service: the service.
func newTestService(t *testing.T, rawURL string) *Service {
	t.Helper()

	service := &Service{}
	require.NoError(t, service.Initialize(parseTestURL(t, rawURL), log.New(t.Output(), "", 0)))

	return service
}

// TestGetID verifies that the service identifies itself by its scheme.
func TestGetID(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "pagerduty", (&Service{}).GetID())
}

// TestServiceTimeout verifies that the router budget for a send is the HTTP
// timeout.
func TestServiceTimeout(t *testing.T) {
	t.Parallel()

	assert.Equal(t, defaultHTTPTimeout, (&Service{}).ServiceTimeout(nil))
}

// TestInitialize verifies that Initialize applies the event defaults before
// the URL, uses a default client without a request timeout unless one is set, and
// rejects an invalid integration key.
func TestInitialize(t *testing.T) {
	t.Parallel()

	t.Run("defaults and default client", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, testServiceURL+"?source=db1")

		assert.Equal(t, Config{
			IntegrationKey: testIntegrationKey,
			Host:           "events.pagerduty.com",
			Port:           443,
			Severity:       "error",
			Source:         "db1",
			Action:         "trigger",
		}, withoutURLKeys(service.Config))

		client, ok := service.client.Client().(*http.Client)
		require.True(t, ok, "client is a %T", service.client.Client())
		assert.Zero(t, client.Timeout)
	})

	t.Run("default host and port", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, "pagerduty:///"+testIntegrationKey)

		assert.Equal(t, "events.pagerduty.com", service.Config.Host)
		assert.Equal(t, uint16(443), service.Config.Port)
	})

	t.Run("keeps an injected client", func(t *testing.T) {
		t.Parallel()

		client := mocks.NewMockHTTPClient(t)
		service := &Service{}
		service.SetHTTPClient(client)
		require.NoError(t, service.Initialize(parseTestURL(t, testServiceURL), log.New(t.Output(), "", 0)))

		assert.Same(t, client, service.client.Client())
	})

	t.Run("invalid integration key", func(t *testing.T) {
		t.Parallel()

		err := (&Service{}).Initialize(parseTestURL(t, "pagerduty://events.pagerduty.com:443/invalid-key"), log.New(t.Output(), "", 0))

		require.ErrorIs(t, err, errInvalidIntegrationKey)
	})
}

// TestSend verifies the request a send makes: a JSON POST to the events
// endpoint with the message as the summary, cut to 1024 characters, and the
// severity, source, action, deduplication key, and client from the config and
// params.
func TestSend(t *testing.T) {
	t.Parallel()

	// tests lists service URLs, messages, and params with the request URL and
	// JSON body the send should produce.
	tests := []struct {
		params   *types.Params
		name     string
		rawURL   string
		message  string
		wantURL  string
		wantBody string
	}{
		{
			name:    "defaults",
			rawURL:  testServiceURL,
			message: "hello world",
			wantURL: testEndpoint,
			wantBody: `{"payload":{"summary":"hello world","severity":"error","source":"default"},` +
				`"routing_key":"` + testIntegrationKey + `","event_action":"trigger"}`,
		},
		{
			name:    "documented URL without a host or port",
			rawURL:  "pagerduty:///" + testIntegrationKey,
			message: "hello world",
			wantURL: testEndpoint,
			wantBody: `{"payload":{"summary":"hello world","severity":"error","source":"default"},` +
				`"routing_key":"` + testIntegrationKey + `","event_action":"trigger"}`,
		},
		{
			name:    "documented URL without a port",
			rawURL:  "pagerduty://events.pagerduty.com/" + testIntegrationKey,
			message: "hello world",
			wantURL: testEndpoint,
			wantBody: `{"payload":{"summary":"hello world","severity":"error","source":"default"},` +
				`"routing_key":"` + testIntegrationKey + `","event_action":"trigger"}`,
		},
		{
			name:    "IPv6 host and port",
			rawURL:  "pagerduty://[2001:db8::1]:8443/" + testIntegrationKey,
			message: "hello world",
			wantURL: "https://[2001:db8::1]:8443/v2/enqueue",
			wantBody: `{"payload":{"summary":"hello world","severity":"error","source":"default"},` +
				`"routing_key":"` + testIntegrationKey + `","event_action":"trigger"}`,
		},
		{
			name:    "custom host and port",
			rawURL:  "pagerduty://events.eu.pagerduty.com:8443/" + testIntegrationKey,
			message: "hello world",
			wantURL: "https://events.eu.pagerduty.com:8443/v2/enqueue",
			wantBody: `{"payload":{"summary":"hello world","severity":"error","source":"default"},` +
				`"routing_key":"` + testIntegrationKey + `","event_action":"trigger"}`,
		},
		{
			name:    "URL props",
			rawURL:  testServiceURL + "?severity=critical&source=beszel&dedup_key=srv01/HTTP&client=Beszel&client_url=https://beszel.example.com",
			message: "An example alert message",
			wantURL: testEndpoint,
			wantBody: `{"payload":{"summary":"An example alert message","severity":"critical","source":"beszel"},` +
				`"routing_key":"` + testIntegrationKey + `","event_action":"trigger","dedup_key":"srv01/HTTP",` +
				`"client":"Beszel","client_url":"https://beszel.example.com"}`,
		},
		{
			name: "resolve names only the alert",
			rawURL: testServiceURL + "?action=resolve&dedup_key=srv01/HTTP&title=Recovered&client=Beszel" +
				"&client_url=https://beszel.example.com&details=%7B%22host%22%3A%22srv01%22%7D&contexts=link:https://example.com",
			message:  "",
			wantURL:  testEndpoint,
			wantBody: `{"routing_key":"` + testIntegrationKey + `","event_action":"resolve","dedup_key":"srv01/HTTP"}`,
		},
		{
			name:    "params",
			rawURL:  testServiceURL + "?severity=critical",
			message: "Disk recovered",
			params:  &types.Params{"severity": "info", "source": "db1"},
			wantURL: testEndpoint,
			wantBody: `{"payload":{"summary":"Disk recovered","severity":"info","source":"db1"},` +
				`"routing_key":"` + testIntegrationKey + `","event_action":"trigger"}`,
		},
		{
			name:    "dedup key of 255 characters",
			rawURL:  testServiceURL,
			message: "Disk full",
			params:  &types.Params{"dedup_key": strings.Repeat("é", 255)},
			wantURL: testEndpoint,
			wantBody: `{"payload":{"summary":"Disk full","severity":"error","source":"default"},` +
				`"routing_key":"` + testIntegrationKey + `","event_action":"trigger","dedup_key":"` + strings.Repeat("é", 255) + `"}`,
		},
		{
			name:    "summary of 1024 characters",
			rawURL:  testServiceURL,
			message: strings.Repeat("é", 1024),
			wantURL: testEndpoint,
			wantBody: `{"payload":{"summary":"` + strings.Repeat("é", 1024) + `","severity":"error","source":"default"},` +
				`"routing_key":"` + testIntegrationKey + `","event_action":"trigger"}`,
		},
		{
			name:    "summary cut to 1024 characters",
			rawURL:  testServiceURL,
			message: strings.Repeat("a", 1100),
			wantURL: testEndpoint,
			wantBody: `{"payload":{"summary":"` + strings.Repeat("a", 1024) + `","severity":"error","source":"default",` +
				`"custom_details":{"message":"` + strings.Repeat("a", 1100) + `"}},` +
				`"routing_key":"` + testIntegrationKey + `","event_action":"trigger"}`,
		},
		{
			name:    "summary cut on a character boundary",
			rawURL:  testServiceURL,
			message: strings.Repeat("é", 1100),
			wantURL: testEndpoint,
			wantBody: `{"payload":{"summary":"` + strings.Repeat("é", 1024) + `","severity":"error","source":"default",` +
				`"custom_details":{"message":"` + strings.Repeat("é", 1100) + `"}},` +
				`"routing_key":"` + testIntegrationKey + `","event_action":"trigger"}`,
		},
		{
			name:    "title as summary",
			rawURL:  testServiceURL + "?title=Disk%20full",
			message: "db1 is at 95%",
			wantURL: testEndpoint,
			wantBody: `{"payload":{"summary":"Disk full","severity":"error","source":"default",` +
				`"custom_details":{"message":"db1 is at 95%"}},` +
				`"routing_key":"` + testIntegrationKey + `","event_action":"trigger"}`,
		},
		{
			name:    "title param beside details",
			rawURL:  testServiceURL,
			message: "db1 is at 95%",
			params:  &types.Params{"title": "Disk full", "details": `{"host":"db1"}`},
			wantURL: testEndpoint,
			wantBody: `{"payload":{"summary":"Disk full","severity":"error","source":"default",` +
				`"custom_details":{"host":"db1","message":"db1 is at 95%"}},` +
				`"routing_key":"` + testIntegrationKey + `","event_action":"trigger"}`,
		},
		{
			name:    "message in details kept",
			rawURL:  testServiceURL,
			message: "db1 is at 95%",
			params:  &types.Params{"title": "Disk full", "details": `{"message":"see the runbook"}`},
			wantURL: testEndpoint,
			wantBody: `{"payload":{"summary":"Disk full","severity":"error","source":"default",` +
				`"custom_details":{"message":"see the runbook"}},` +
				`"routing_key":"` + testIntegrationKey + `","event_action":"trigger"}`,
		},
		{
			name:    "title without a message",
			rawURL:  testServiceURL,
			message: "",
			params:  &types.Params{"title": "Disk full"},
			wantURL: testEndpoint,
			wantBody: `{"payload":{"summary":"Disk full","severity":"error","source":"default"},` +
				`"routing_key":"` + testIntegrationKey + `","event_action":"trigger"}`,
		},
		{
			name:    "title cut to 1024 characters",
			rawURL:  testServiceURL,
			message: "db1 is at 95%",
			params:  &types.Params{"title": strings.Repeat("é", 1100)},
			wantURL: testEndpoint,
			wantBody: `{"payload":{"summary":"` + strings.Repeat("é", 1024) + `","severity":"error","source":"default",` +
				`"custom_details":{"message":"db1 is at 95%"}},` +
				`"routing_key":"` + testIntegrationKey + `","event_action":"trigger"}`,
		},
		{
			name:    "details as custom details",
			rawURL:  testServiceURL,
			message: "API response time degraded",
			params:  &types.Params{"details": `{"component":"api","response_time":5.2}`},
			wantURL: testEndpoint,
			wantBody: `{"payload":{"summary":"API response time degraded","severity":"error","source":"default",` +
				`"custom_details":{"component":"api","response_time":5.2}},` +
				`"routing_key":"` + testIntegrationKey + `","event_action":"trigger"}`,
		},
		{
			name:    "JSON contexts as links and images",
			rawURL:  testServiceURL,
			message: "CI/CD pipeline failed",
			params: &types.Params{"contexts": `[{"type":"link","href":"https://ci.example.com/runs/123","text":"CI run"},` +
				`{"type":"image","src":"https://example.com/failure.png","href":"https://example.com/dashboard","text":"Build failure"}]`},
			wantURL: testEndpoint,
			wantBody: `{"payload":{"summary":"CI/CD pipeline failed","severity":"error","source":"default"},` +
				`"routing_key":"` + testIntegrationKey + `","event_action":"trigger",` +
				`"links":[{"href":"https://ci.example.com/runs/123","text":"CI run"}],` +
				`"images":[{"src":"https://example.com/failure.png","href":"https://example.com/dashboard","alt":"Build failure"}]}`,
		},
		{
			name:    "comma-separated contexts",
			rawURL:  testServiceURL + "?contexts=link:https://example.com/logs,image:https://example.com/graph.png",
			message: "High CPU usage",
			wantURL: testEndpoint,
			wantBody: `{"payload":{"summary":"High CPU usage","severity":"error","source":"default"},` +
				`"routing_key":"` + testIntegrationKey + `","event_action":"trigger",` +
				`"links":[{"href":"https://example.com/logs"}],"images":[{"src":"https://example.com/graph.png"}]}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newTestService(t, tt.rawURL)
			client, captured := newRespondingClient(t, http.StatusAccepted, acceptedBody)
			service.SetHTTPClient(client)

			require.NoError(t, service.Send(tt.message, tt.params))

			assert.Equal(t, http.MethodPost, captured.method)
			assert.Equal(t, tt.wantURL, captured.url)
			assert.Equal(t, "application/json", captured.contentType)
			assert.JSONEq(t, tt.wantBody, captured.body)
		})
	}
}

// TestSendWithContext verifies that the deprecated SendWithContext sends the
// event like SendContext.
func TestSendWithContext(t *testing.T) {
	t.Parallel()

	service := newTestService(t, testServiceURL)
	client, captured := newRespondingClient(t, http.StatusAccepted, acceptedBody)
	service.SetHTTPClient(client)

	require.NoError(t, service.SendWithContext(t.Context(), "hello world", nil))

	assert.Equal(t, testEndpoint, captured.url)
}

// TestSendParamsLeaveConfigUnchanged verifies that params apply to a copy of
// the config for one send, so the stored config is unchanged.
func TestSendParamsLeaveConfigUnchanged(t *testing.T) {
	t.Parallel()

	service := newTestService(t, testServiceURL+"?severity=critical")
	want := *service.Config

	client, _ := newRespondingClient(t, http.StatusAccepted, acceptedBody)
	service.SetHTTPClient(client)

	require.NoError(t, service.Send("message", &types.Params{"severity": "info", "action": "resolve", "dedup_key": "k"}))

	assert.Equal(t, want, *service.Config)
}

// TestNewEventPayloadOptionalFields verifies that the details prop is parsed
// as JSON into the custom details, and the contexts prop into links and
// images, leaving the deprecated fields unset.
func TestNewEventPayloadOptionalFields(t *testing.T) {
	t.Parallel()

	config := *newTestService(t, testServiceURL).Config
	config.Details = `{"key":"value","count":2}`
	config.Contexts = "link:https://example.com,image:https://example.com/img.png"

	payload, err := newEventPayload("message", &config)

	require.NoError(t, err)
	assert.Equal(t, map[string]any{"key": "value", "count": float64(2)}, payload.Payload.CustomDetails)
	assert.Equal(t, []Link{{Href: "https://example.com"}}, payload.Links)
	assert.Equal(t, []Image{{Src: "https://example.com/img.png"}}, payload.Images)
	assert.Nil(t, payload.Details)
	assert.Nil(t, payload.Contexts)
}

// TestNewEventPayloadInvalidProps verifies that the event builder rejects
// details and contexts that the config's checks would reject, for a config
// that skipped them.
func TestNewEventPayloadInvalidProps(t *testing.T) {
	t.Parallel()

	config := *newTestService(t, testServiceURL).Config
	config.Details = "[1]"

	_, err := newEventPayload("message", &config)
	require.ErrorIs(t, err, errInvalidDetails)

	config.Details = ""
	config.Contexts = "text:Disk full"

	_, err = newEventPayload("message", &config)
	require.ErrorIs(t, err, errInvalidContextType)
}

// TestNewEventPayloadDetailsRepeatedKey verifies that a details prop that
// repeats a key keeps the last value even when its type differs. encoding/json
// reads such a prop the same way.
func TestNewEventPayloadDetailsRepeatedKey(t *testing.T) {
	t.Parallel()

	config := *newTestService(t, testServiceURL).Config
	config.Details = `{"key":1,"key":"value"}`

	payload, err := newEventPayload("message", &config)

	require.NoError(t, err)
	assert.Equal(t, map[string]any{"key": "value"}, payload.Payload.CustomDetails)
}

// TestSendRejectsInvalidEvents verifies that a send rejects params that make
// an invalid event before any request.
func TestSendRejectsInvalidEvents(t *testing.T) {
	t.Parallel()

	// tests lists params with the error each should produce, or only an error
	// when wantErr is nil.
	tests := []struct {
		params  *types.Params
		wantErr error
		name    string
	}{
		{name: "unknown param", params: &types.Params{"foo": "bar"}, wantErr: format.ErrInvalidConfigKey},
		{name: "invalid severity", params: &types.Params{"severity": "fatal"}, wantErr: errInvalidSeverity},
		{name: "invalid action", params: &types.Params{"action": "escalate"}, wantErr: errInvalidEventAction},
		{name: "details not JSON", params: &types.Params{"details": "key=value"}, wantErr: errInvalidDetails},
		{name: "details array", params: &types.Params{"details": `["a","b"]`}, wantErr: errInvalidDetails},
		{name: "details string", params: &types.Params{"details": `"disk full"`}, wantErr: errInvalidDetails},
		{name: "details number", params: &types.Params{"details": "42"}, wantErr: errInvalidDetails},
		{name: "details null", params: &types.Params{"details": "null"}, wantErr: errInvalidDetails},
		{name: "invalid contexts", params: &types.Params{"contexts": "link"}, wantErr: errInvalidContextFormat},
		{name: "resolve without a dedup key", params: &types.Params{"action": "resolve"}, wantErr: errMissingDedupKey},
		{name: "dedup key over 255 characters", params: &types.Params{"dedup_key": strings.Repeat("é", 256)}, wantErr: errDedupKeyTooLong},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newTestService(t, testServiceURL)
			// The mock has no expectations, so a request fails the test.
			service.SetHTTPClient(mocks.NewMockHTTPClient(t))

			err := service.Send("message", tt.params)

			require.Error(t, err)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			}
		})
	}
}

// TestSendRejectsEventWithoutSummary verifies that a trigger event without a
// title or message fails before any request.
func TestSendRejectsEventWithoutSummary(t *testing.T) {
	t.Parallel()

	service := newTestService(t, testServiceURL)
	// The mock has no expectations, so a request fails the test.
	service.SetHTTPClient(mocks.NewMockHTTPClient(t))

	require.ErrorIs(t, service.Send("", nil), errMissingSummary)
}

// TestSendEventSizeLimit verifies that an encoded event of 512 KB (524,288
// bytes) is sent and one byte more fails before any request.
func TestSendEventSizeLimit(t *testing.T) {
	t.Parallel()

	// With a title, the message is sent in the custom details, where each
	// letter a takes one byte. The size of an event with a one-letter message
	// gives the size of the rest of the event.
	params := &types.Params{"title": "Disk full"}
	config := *newTestService(t, testServiceURL).Config
	config.Title = "Disk full"

	payload, err := newEventPayload("a", &config)
	require.NoError(t, err)

	body, err := json.Marshal(payload, jsonopts.Default)
	require.NoError(t, err)

	atLimit := strings.Repeat("a", maxEventSize-len(body)+1)

	t.Run("at the limit", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, testServiceURL)
		client, captured := newRespondingClient(t, http.StatusAccepted, acceptedBody)
		service.SetHTTPClient(client)

		require.NoError(t, service.Send(atLimit, params))
		assert.Len(t, captured.body, maxEventSize)
	})

	t.Run("over the limit", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, testServiceURL)
		// The mock has no expectations, so a request fails the test.
		service.SetHTTPClient(mocks.NewMockHTTPClient(t))

		require.ErrorIs(t, service.Send(atLimit+"a", params), errEventTooLarge)
	})
}

// TestSendErrorResponses verifies that a send fails with
// errPagerDutyNotificationFailed for an error status. The error names the status.
// It then gives the message or error of a JSON reply and the listed problems,
// without the integration key. Any other reply gives the status alone.
func TestSendErrorResponses(t *testing.T) {
	t.Parallel()

	// tests lists error responses with the text the error should report.
	tests := []struct {
		name       string
		body       string
		want       string
		statusCode int
	}{
		{name: "message", statusCode: http.StatusBadRequest, body: invalidEventBody, want: "400 Bad Request: Event object is invalid: Length of 'routing_key' is incorrect (should be 32 characters)"},
		{name: "error field", statusCode: http.StatusTooManyRequests, body: `{"error":"rate limited"}`, want: "429 Too Many Requests: rate limited"},
		{name: "errors list", statusCode: http.StatusBadRequest, body: `{"errors":["first","second"]}`, want: "400 Bad Request: first; second"},
		{name: "JSON without a message", statusCode: http.StatusBadRequest, body: `{"status":"invalid event"}`, want: "400 Bad Request"},
		{name: "not JSON", statusCode: http.StatusBadGateway, body: "<html>" + testIntegrationKey + "</html>", want: "502 Bad Gateway"},
		{
			name:       "message with the integration key",
			statusCode: http.StatusBadRequest,
			body:       `{"message":"unknown key ` + testIntegrationKey + `"}`,
			want:       "400 Bad Request: unknown key [redacted]",
		},
		{
			name:       "problem with the integration key",
			statusCode: http.StatusBadRequest,
			body:       `{"message":"Event object is invalid","errors":["unknown key ` + testIntegrationKey + `"]}`,
			want:       "400 Bad Request: Event object is invalid: unknown key [redacted]",
		},
		{name: "empty body", statusCode: http.StatusInternalServerError, body: "", want: "500 Internal Server Error"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newTestService(t, testServiceURL)
			client, _ := newRespondingClient(t, tt.statusCode, tt.body)
			service.SetHTTPClient(client)

			err := service.SendContext(t.Context(), "message", nil)

			require.ErrorIs(t, err, errPagerDutyNotificationFailed)
			assert.EqualError(t, err, errPagerDutyNotificationFailed.Error()+": "+tt.want)
		})
	}

	t.Run("unreadable reply", func(t *testing.T) {
		t.Parallel()

		client := mocks.NewMockHTTPClient(t)
		client.EXPECT().Do(mock.Anything).
			Return(&http.Response{StatusCode: http.StatusBadGateway, Body: io.NopCloser(iotest.ErrReader(io.ErrUnexpectedEOF))}, nil).Once()

		service := newTestService(t, testServiceURL)
		service.SetHTTPClient(client)

		err := service.Send("message", nil)

		require.ErrorIs(t, err, errPagerDutyNotificationFailed)
		require.ErrorIs(t, err, io.ErrUnexpectedEOF)
		assert.ErrorContains(t, err, "502 Bad Gateway")
	})
}

// TestSendContextErrors verifies that a send wraps a transport error without
// the endpoint path and stops when the caller's context is canceled.
func TestSendContextErrors(t *testing.T) {
	t.Parallel()

	t.Run("transport error", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, testServiceURL)
		client := mocks.NewMockHTTPClient(t)
		client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
			return nil, &url.Error{Op: "Post", URL: req.URL.String(), Err: errTransport}
		}).Once()
		service.SetHTTPClient(client)

		err := service.SendContext(t.Context(), "message", nil)

		require.ErrorIs(t, err, errTransport)
		assert.NotContains(t, err.Error(), "/v2/enqueue")
	})

	t.Run("canceled context", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		client := mocks.NewMockHTTPClient(t)
		client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
			return nil, req.Context().Err()
		}).Once()

		service := newTestService(t, "pagerduty://events.example.invalid:443/"+testIntegrationKey)
		service.SetHTTPClient(client)

		require.ErrorIs(t, service.SendContext(ctx, "message", nil), context.Canceled)
	})
}

// TestSendChecksConfig verifies that a send with a config built in code fails
// before any request when reading a URL with the same values would fail.
func TestSendChecksConfig(t *testing.T) {
	t.Parallel()

	// tests lists config changes with the error the send must return.
	tests := []struct {
		change  func(config *Config)
		wantErr error
		name    string
	}{
		{name: "no integration key", change: func(config *Config) { config.IntegrationKey = "" }, wantErr: errMissingIntegrationKey},
		{name: "short integration key", change: func(config *Config) { config.IntegrationKey = "abc" }, wantErr: errInvalidIntegrationKey},
		{name: "host with a port", change: func(config *Config) { config.Host = "events.pagerduty.com:443" }, wantErr: serviceurl.ErrInvalidHost},
		{name: "no severity", change: func(config *Config) { config.Severity = "" }, wantErr: errInvalidSeverity},
		{name: "no action", change: func(config *Config) { config.Action = "" }, wantErr: errInvalidEventAction},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newTestService(t, testServiceURL)
			// The mock has no expectations, so a request fails the test.
			service.SetHTTPClient(mocks.NewMockHTTPClient(t))
			tt.change(service.Config)

			require.ErrorIs(t, service.Send("message", nil), tt.wantErr)
		})
	}
}

// TestSendDefaultHostAndPort verifies that a config built in code without a
// host or port sends to the PagerDuty events host on port 443, as a URL
// without them does.
func TestSendDefaultHostAndPort(t *testing.T) {
	t.Parallel()

	service := newTestService(t, testServiceURL)
	client, captured := newRespondingClient(t, http.StatusAccepted, acceptedBody)
	service.SetHTTPClient(client)
	service.Config.Host = ""
	service.Config.Port = 0

	require.NoError(t, service.Send("message", nil))
	assert.Equal(t, "https://events.pagerduty.com:443/v2/enqueue", captured.url)
}

// TestSendRejectsInvalidHost verifies that a host a URL cannot hold fails the
// send before any request, without the host in the error.
func TestSendRejectsInvalidHost(t *testing.T) {
	t.Parallel()

	service := newTestService(t, testServiceURL)
	service.Config.Host = "SECRET host"
	// The mock has no expectations, so a request fails the test.
	service.SetHTTPClient(mocks.NewMockHTTPClient(t))

	err := service.Send("message", nil)

	require.ErrorIs(t, err, serviceurl.ErrInvalidHost)
	assert.NotContains(t, err.Error(), "SECRET")
}

// TestSetHTTPClient verifies that SetHTTPClient stores a custom client and
// selects a default client without a request timeout for nil.
func TestSetHTTPClient(t *testing.T) {
	t.Parallel()

	// tests lists constructors for the clients to set, which build any mock
	// with the subtest's t, and whether the default client should replace them.
	tests := []struct {
		client      func(t *testing.T) types.HTTPClient
		name        string
		wantDefault bool
	}{
		{name: "custom client", client: func(t *testing.T) types.HTTPClient {
			t.Helper()

			return mocks.NewMockHTTPClient(t)
		}},
		{name: "nil", client: func(*testing.T) types.HTTPClient { return nil }, wantDefault: true},
		{name: "nil *http.Client", client: func(*testing.T) types.HTTPClient { return (*http.Client)(nil) }, wantDefault: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client := tt.client(t)
			service := newTestService(t, testServiceURL)
			service.SetHTTPClient(mocks.NewMockHTTPClient(t))
			service.SetHTTPClient(client)

			if !tt.wantDefault {
				assert.Same(t, client, service.client.Client())

				return
			}

			defaultClient, ok := service.client.Client().(*http.Client)
			require.True(t, ok, "client is a %T", service.client.Client())
			assert.Zero(t, defaultClient.Timeout)
		})
	}
}

// TestParseContexts verifies that parseContexts reads a JSON array of link
// and image contexts, with member names in any case, or the comma-separated
// type:value format, where empty entries are skipped.
func TestParseContexts(t *testing.T) {
	t.Parallel()

	// tests lists context props with the contexts each should produce.
	tests := []struct {
		name  string
		input string
		want  []PagerDutyContext
	}{
		{name: "empty", input: "", want: nil},
		{name: "link", input: "link:http://example.com", want: []PagerDutyContext{{Type: "link", Href: "http://example.com"}}},
		{name: "image", input: "image:http://example.com/img.png", want: []PagerDutyContext{{Type: "image", Src: "http://example.com/img.png"}}},
		{
			name:  "several with spaces and empty entries",
			input: " link:http://example.com , ,image: http://example.com/img.png,",
			want: []PagerDutyContext{
				{Type: "link", Href: "http://example.com"},
				{Type: "image", Src: "http://example.com/img.png"},
			},
		},
		{
			name:  "JSON array",
			input: `[{"type":"link","href":"http://example.com","text":"Dashboard"},{"type":"image","src":"http://example.com/img.png"}]`,
			want: []PagerDutyContext{
				{Type: "link", Href: "http://example.com", Text: "Dashboard"},
				{Type: "image", Src: "http://example.com/img.png"},
			},
		},
		{
			name:  "JSON array with names in another case",
			input: `[{"Type":"link","HREF":"http://example.com","Text":"Dashboard"},{"TYPE":"image","Src":"http://example.com/img.png"}]`,
			want: []PagerDutyContext{
				{Type: "link", Href: "http://example.com", Text: "Dashboard"},
				{Type: "image", Src: "http://example.com/img.png"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			contexts, err := parseContexts(tt.input)

			require.NoError(t, err)
			assert.Equal(t, tt.want, contexts)
		})
	}
}

// TestParseContextsErrors verifies that parseContexts rejects malformed and
// unsupported contexts in both formats.
func TestParseContextsErrors(t *testing.T) {
	t.Parallel()

	// tests lists invalid context props with the error each should produce.
	tests := []struct {
		wantErr error
		name    string
		input   string
	}{
		{name: "missing colon", input: "link", wantErr: errInvalidContextFormat},
		{name: "empty type", input: ":http://example.com", wantErr: errEmptyContextTypeOrValue},
		{name: "empty value", input: "link: ", wantErr: errEmptyContextTypeOrValue},
		{name: "text", input: "link:http://example.com,text:Some text", wantErr: errInvalidContextType},
		{name: "JSON with an unsupported type", input: `[{"type":"text","text":"x"}]`, wantErr: errInvalidContextType},
		{name: "JSON link without href", input: `[{"type":"link"}]`, wantErr: errMissingHrefForLinkContext},
		{name: "JSON image without src", input: `[{"type":"image"}]`, wantErr: errMissingSrcForImageContext},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			contexts, err := parseContexts(tt.input)

			require.ErrorIs(t, err, tt.wantErr)
			assert.Nil(t, contexts)
		})
	}
}

// TestValidateSeverityAndAction verifies that only the severities and event
// actions the Events API v2 defines are accepted.
func TestValidateSeverityAndAction(t *testing.T) {
	t.Parallel()

	for _, severity := range []string{"critical", "error", "warning", "info"} {
		require.NoError(t, validateSeverity(severity), severity)
	}

	for _, severity := range []string{"", "fatal", "Critical"} {
		require.ErrorIs(t, validateSeverity(severity), errInvalidSeverity, severity)
	}

	for _, action := range []string{"trigger", "acknowledge", "resolve"} {
		require.NoError(t, validateEventAction(action), action)
	}

	for _, action := range []string{"", "escalate", "Trigger"} {
		require.ErrorIs(t, validateEventAction(action), errInvalidEventAction, action)
	}
}

// TestSendLevelSeverity verifies that the level param sets the severity, debug
// and info to info, warning to warning, and error to error, and that a
// severity from the service URL or the send params, or an unknown level,
// leaves it as it is.
func TestSendLevelSeverity(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		rawURL       string
		params       *types.Params
		wantSeverity string
	}{
		"debug":               {rawURL: testServiceURL, params: &types.Params{"level": "Debug"}, wantSeverity: "info"},
		"info":                {rawURL: testServiceURL, params: &types.Params{"level": "Info"}, wantSeverity: "info"},
		"warning":             {rawURL: testServiceURL, params: &types.Params{"level": "Warning"}, wantSeverity: "warning"},
		"error":               {rawURL: testServiceURL, params: &types.Params{"level": "Error"}, wantSeverity: "error"},
		"severity in the URL": {rawURL: testServiceURL + "?severity=critical", params: &types.Params{"level": "Info"}, wantSeverity: "critical"},
		"default severity in the URL": {
			rawURL: testServiceURL + "?severity=error", params: &types.Params{"level": "Debug"}, wantSeverity: "error",
		},
		"severity param": {rawURL: testServiceURL, params: &types.Params{"level": "Info", "severity": "error"}, wantSeverity: "error"},
		"unknown level":  {rawURL: testServiceURL, params: &types.Params{"level": "critical"}, wantSeverity: "error"},
		"no params":      {rawURL: testServiceURL, params: nil, wantSeverity: "error"},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			service := newTestService(t, tc.rawURL)
			client, captured := newRespondingClient(t, http.StatusAccepted, acceptedBody)
			service.SetHTTPClient(client)

			require.NoError(t, service.Send("Disk full", tc.params))

			var event struct {
				Payload struct {
					Severity string `json:"severity"`
				} `json:"payload"`
			}
			require.NoError(t, json.Unmarshal([]byte(captured.body), &event))
			assert.Equal(t, tc.wantSeverity, event.Payload.Severity)
		})
	}
}

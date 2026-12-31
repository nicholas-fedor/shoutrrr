package farazsms

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

type recordedRequest struct {
	method string
	url    string
	header http.Header
	body   []byte
}

type stubClient struct {
	mu       sync.Mutex
	requests []recordedRequest
	status   int
	body     string
	err      error
}

func (c *stubClient) Do(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		body, _ = io.ReadAll(req.Body)
	}

	c.mu.Lock()
	c.requests = append(c.requests, recordedRequest{
		method: req.Method,
		url:    req.URL.String(),
		header: req.Header.Clone(),
		body:   body,
	})
	c.mu.Unlock()

	if c.err != nil {
		return nil, c.err
	}

	status := c.status
	if status == 0 {
		status = http.StatusOK
	}
	respBody := c.body
	if respBody == "" {
		respBody = `{"status":"success","message":"","data":{"id":1}}`
	}

	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(respBody)),
		Request:    req,
	}, nil
}

func newService(t *testing.T, rawURL string, client types.HTTPClient) *Service {
	t.Helper()

	parsed, err := url.Parse(rawURL)
	require.NoError(t, err)

	service := &Service{}
	require.NoError(t, service.Initialize(parsed, nil))
	if client != nil {
		service.SetHTTPClient(client)
	}

	return service
}

func TestConfigParsesURL(t *testing.T) {
	t.Parallel()

	config := &Config{}
	parsed, err := url.Parse("farazsms://test-api-key@3000505/09120000000/0912-000-0001?title=Alert&numberformat=persian")
	require.NoError(t, err)
	require.NoError(t, config.SetURL(parsed))

	assert.Equal(t, "test-api-key", config.APIKey)
	assert.Equal(t, "3000505", config.LineNumber)
	assert.Equal(t, []string{"09120000000", "09120000001"}, config.Recipients)
	assert.Equal(t, "Alert", config.Title)
	assert.Equal(t, "persian", config.NumberFormat)
	assert.Equal(t, "english", (&Config{NumberFormat: "english"}).NumberFormat)

	roundTrip := config.GetURL()
	assert.Equal(t, Scheme, roundTrip.Scheme)
	assert.Equal(t, "test-api-key", roundTrip.User.Username())
	assert.Equal(t, "3000505", roundTrip.Host)
}

func TestConfigRejectsMissingFields(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		raw  string
		want error
	}{
		{"missing api key", "farazsms://3000505/09120000000", ErrAPIKeyMissing},
		{"missing line", "farazsms://test-api-key@/09120000000", ErrLineNumberMissing},
		{"missing recipients", "farazsms://test-api-key@3000505", ErrRecipientsMissing},
		{"bad number format", "farazsms://test-api-key@3000505/09120000000?numberformat=arabic", ErrInvalidNumberFormat},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			parsed, err := url.Parse(tc.raw)
			require.NoError(t, err)

			config := &Config{}
			err = config.SetURL(parsed)
			require.Error(t, err)
			assert.ErrorIs(t, err, tc.want)
		})
	}
}

func TestSimpleSendPostsOfficialPayload(t *testing.T) {
	t.Parallel()

	client := &stubClient{}
	service := newService(t, "farazsms://test-api-key@3000505/09120000000/09120000001?title=Alert", client)

	require.NoError(t, service.Send("Server is down", nil))
	require.Len(t, client.requests, 1)

	got := client.requests[0]
	assert.Equal(t, http.MethodPost, got.method)
	assert.Equal(t, "https://api.farazsms.com/ws/v1/sms/simple", got.url)
	assert.Equal(t, "test-api-key", got.header.Get("Api-Key"))
	assert.Equal(t, "application/json", got.header.Get("Content-Type"))
	assert.Equal(t, "application/json", got.header.Get("Accept"))

	var payload simplePayload
	require.NoError(t, json.Unmarshal(got.body, &payload))
	assert.Equal(t, "3000505", payload.LineNumber)
	assert.Equal(t, "Alert\nServer is down", payload.Text)
	assert.Equal(t, []string{"09120000000", "09120000001"}, payload.Recipients)
	assert.Equal(t, "english", payload.NumberFormat)
}

func TestPatternSendPostsOneRequestPerRecipient(t *testing.T) {
	t.Parallel()

	client := &stubClient{}
	service := newService(t, "farazsms://test-api-key@3000505/09120000000/09120000001?pattern=otpcode&attribute=code", client)

	require.NoError(t, service.Send("123456", nil))
	require.Len(t, client.requests, 2)

	for i, recipient := range []string{"09120000000", "09120000001"} {
		got := client.requests[i]
		assert.Equal(t, "https://api.farazsms.com/ws/v1/sms/pattern", got.url)
		assert.Equal(t, "test-api-key", got.header.Get("Api-Key"))

		var payload patternPayload
		require.NoError(t, json.Unmarshal(got.body, &payload))
		assert.Equal(t, "otpcode", payload.Code)
		assert.Equal(t, recipient, payload.Recipient)
		assert.Equal(t, "3000505", payload.LineNumber)
		assert.Equal(t, "english", payload.NumberFormat)
		assert.Equal(t, map[string]string{"code": "123456"}, payload.Attributes)
	}
}

func TestSendReportsHTTPErrors(t *testing.T) {
	t.Parallel()

	for _, status := range []int{http.StatusUnauthorized, http.StatusUnprocessableEntity, http.StatusInternalServerError, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()

			client := &stubClient{status: status, body: `{"status":"error","message":"rejected"}`}
			service := newService(t, "farazsms://test-api-key@3000505/09120000000", client)

			err := service.Send("hello", nil)
			require.Error(t, err)
			assert.ErrorIs(t, err, ErrSendFailed)
			assert.Contains(t, err.Error(), "rejected")
		})
	}
}

func TestSendReportsAPIErrorStatus(t *testing.T) {
	t.Parallel()

	client := &stubClient{status: http.StatusOK, body: `{"status":"error","message":"invalid line"}`}
	service := newService(t, "farazsms://test-api-key@3000505/09120000000", client)

	err := service.Send("hello", nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrSendFailed)
	assert.Contains(t, err.Error(), "invalid line")
}

func TestSendAcceptsEmptySuccessBody(t *testing.T) {
	t.Parallel()

	client := &stubClient{status: http.StatusOK, body: "{}"}
	service := newService(t, "farazsms://test-api-key@3000505/09120000000", client)

	require.NoError(t, service.Send("hello", nil))
}

func TestSendRejectsEmptyMessage(t *testing.T) {
	t.Parallel()

	client := &stubClient{}
	service := newService(t, "farazsms://test-api-key@3000505/09120000000", client)

	err := service.Send("   ", nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrMessageMissing)
	assert.Empty(t, client.requests)
}

func TestSendBeforeInitialize(t *testing.T) {
	t.Parallel()

	service := &Service{}
	err := service.Send("hello", nil)
	require.Error(t, err)
	assert.ErrorIs(t, err, types.ErrServiceNotInitialized)
}

func TestTransportError(t *testing.T) {
	t.Parallel()

	client := &stubClient{err: errors.New("network down")}
	service := newService(t, "farazsms://test-api-key@3000505/09120000000", client)

	err := service.Send("hello", nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "network down")
}

func TestGetID(t *testing.T) {
	t.Parallel()

	service := &Service{}
	assert.Equal(t, "farazsms", service.GetID())
}

package homeassistant

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/internal/meta"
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
	// authorization is the request's Authorization header.
	authorization string
	// userAgent is the request's User-Agent header.
	userAgent string
	// body is the request body.
	body string
}

// errTransport is the transport failure returned by the failing HTTP client.
var errTransport = errors.New("transport failure")

// newRespondingClient returns a mock HTTP client that expects one request,
// records it, and answers with the given status and body.
//
// Parameters:
//   - t: the test that owns the mock.
//   - status: the response status line, such as "200 OK".
//   - statusCode: the response status code.
//   - body: the response body.
//
// Returns:
//   - *mocks.MockHTTPClient: the client.
//   - *capturedRequest: the request, filled in once the client receives it.
func newRespondingClient(t *testing.T, status string, statusCode int, body string) (*mocks.MockHTTPClient, *capturedRequest) {
	t.Helper()

	captured := &capturedRequest{}
	client := mocks.NewMockHTTPClient(t)
	client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
		requestBody, err := io.ReadAll(req.Body)
		require.NoError(t, err)

		*captured = capturedRequest{
			method:        req.Method,
			url:           req.URL.String(),
			contentType:   req.Header.Get("Content-Type"),
			authorization: req.Header.Get("Authorization"),
			userAgent:     req.Header.Get("User-Agent"),
			body:          string(requestBody),
		}

		return &http.Response{
			Status:     status,
			StatusCode: statusCode,
			Body:       io.NopCloser(strings.NewReader(body)),
		}, nil
	}).Once()

	return client, captured
}

// newCutOffClient returns a mock HTTP client that expects one request and
// answers with the given status and a body that breaks off after the given
// text, as when the connection drops in the middle of a reply.
//
// Parameters:
//   - t: the test that owns the mock.
//   - status: the response status line, such as "200 OK".
//   - statusCode: the response status code.
//   - text: what arrives of the body.
//
// Returns:
//   - *mocks.MockHTTPClient: the client.
func newCutOffClient(t *testing.T, status string, statusCode int, text string) *mocks.MockHTTPClient {
	t.Helper()

	body := io.MultiReader(strings.NewReader(text), iotest.ErrReader(io.ErrUnexpectedEOF))
	client := mocks.NewMockHTTPClient(t)
	client.EXPECT().Do(mock.Anything).Return(&http.Response{
		Status:     status,
		StatusCode: statusCode,
		Body:       io.NopCloser(body),
	}, nil).Once()

	return client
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

	assert.Equal(t, "homeassistant", (&Service{}).GetID())
}

// TestInitialize verifies that Initialize parses the service URL, keeps an
// injected client, leaves a TLS 1.2 default client otherwise, skips
// verification with a warning when asked, and rejects a URL without a token.
func TestInitialize(t *testing.T) {
	t.Parallel()

	t.Run("keeps an injected client", func(t *testing.T) {
		t.Parallel()

		client := mocks.NewMockHTTPClient(t)
		service := &Service{}
		service.SetHTTPClient(client)
		require.NoError(t, service.Initialize(parseTestURL(t, "homeassistant://s3cret@ha.example.com"), log.New(t.Output(), "", 0)))

		assert.Equal(t, "s3cret", service.Config.Token)
		assert.Equal(t, "ha.example.com", service.Config.Host)
		assert.Same(t, client, service.client.Client())
	})

	// Initialize logs nothing for skiptlsverify and leaves the default client
	// without a timeout of its own, sending through http.DefaultTransport. The
	// first send that skips verification uses the insecure client and warns.
	t.Run("skiptlsverify", func(t *testing.T) {
		t.Parallel()

		var logs bytes.Buffer

		service := &Service{}
		require.NoError(t, service.Initialize(
			parseTestURL(t, "homeassistant://s3cret@ha.example.com?skiptlsverify=yes"),
			log.New(&logs, "", 0),
		))

		httpClient, ok := service.client.Client().(*http.Client)
		require.True(t, ok, "client is a %T", service.client.Client())
		assert.Zero(t, httpClient.Timeout)
		assert.Nil(t, httpClient.Transport)
		assert.Empty(t, logs.String())
	})

	t.Run("missing token", func(t *testing.T) {
		t.Parallel()

		err := (&Service{}).Initialize(parseTestURL(t, "homeassistant://ha.example.com"), log.New(t.Output(), "", 0))

		require.ErrorIs(t, err, ErrTokenMissing)
	})
}

// TestSend verifies the request a send makes: an authenticated JSON POST to
// the service call endpoint, with notification_id only for persistent
// notifications, target only for notify actions, and title only when set.
func TestSend(t *testing.T) {
	t.Parallel()

	// tests lists service URLs and params with the request URL and JSON body
	// the send should produce.
	tests := []struct {
		params   *types.Params
		name     string
		rawURL   string
		wantURL  string
		wantBody string
	}{
		{
			name:     "persistent notification",
			rawURL:   "homeassistant://s3cret@ha.example.com",
			wantURL:  "https://ha.example.com:443/api/services/persistent_notification/create",
			wantBody: `{"message":"Host unreachable"}`,
		},
		{
			name:     "persistent notification with title, nid, and ignored targets",
			rawURL:   "homeassistant://s3cret@ha.example.com?title=Server%20Down&nid=watchtower&targets=device1",
			wantURL:  "https://ha.example.com:443/api/services/persistent_notification/create",
			wantBody: `{"message":"Host unreachable","title":"Server Down","notification_id":"watchtower"}`,
		},
		{
			name:     "notify action with targets and ignored nid",
			rawURL:   "homeassistant://s3cret@ha.example.com?service=notify.mobile_app_phone&targets=device1,device2&nid=ignored",
			wantURL:  "https://ha.example.com:443/api/services/notify/mobile_app_phone",
			wantBody: `{"message":"Host unreachable","target":["device1","device2"]}`,
		},
		{
			name:     "bare notify target over HTTP with a prefix",
			rawURL:   "homeassistant://s3cret@homeassistant.local/hass?service=mobile_app_phone&disabletls=yes&targets=device1",
			wantURL:  "http://homeassistant.local:8123/hass/api/services/notify/mobile_app_phone",
			wantBody: `{"message":"Host unreachable","target":["device1"]}`,
		},
		{
			name:     "notify action without targets",
			rawURL:   "homeassistant://s3cret@ha.example.com?service=notify.notify",
			wantURL:  "https://ha.example.com:443/api/services/notify/notify",
			wantBody: `{"message":"Host unreachable"}`,
		},
		{
			name:     "bare notify target without targets",
			rawURL:   "homeassistant://s3cret@ha.example.com?service=mobile_app",
			wantURL:  "https://ha.example.com:443/api/services/notify/mobile_app",
			wantBody: `{"message":"Host unreachable"}`,
		},
		{
			name:     "empty targets prop",
			rawURL:   "homeassistant://s3cret@ha.example.com?service=notify.notify&targets=",
			wantURL:  "https://ha.example.com:443/api/services/notify/notify",
			wantBody: `{"message":"Host unreachable"}`,
		},
		{
			name:     "empty entries in a targets param",
			rawURL:   "homeassistant://s3cret@ha.example.com?service=notify.notify",
			params:   &types.Params{"targets": "device1,,device2,"},
			wantURL:  "https://ha.example.com:443/api/services/notify/notify",
			wantBody: `{"message":"Host unreachable","target":["device1","device2"]}`,
		},
		{
			name:     "params",
			rawURL:   "homeassistant://s3cret@ha.example.com?title=Configured",
			params:   &types.Params{"title": "Override", "service": "notify.phone", "targets": "a"},
			wantURL:  "https://ha.example.com:443/api/services/notify/phone",
			wantBody: `{"message":"Host unreachable","title":"Override","target":["a"]}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newTestService(t, tt.rawURL)
			client, captured := newRespondingClient(t, "200 OK", http.StatusOK, "[]")
			service.SetHTTPClient(client)

			require.NoError(t, service.Send("Host unreachable", tt.params))

			assert.Equal(t, http.MethodPost, captured.method)
			assert.Equal(t, tt.wantURL, captured.url)
			assert.Equal(t, "application/json", captured.contentType)
			assert.Equal(t, "Bearer s3cret", captured.authorization)
			assert.Equal(t, meta.UserAgent(), captured.userAgent)
			assert.JSONEq(t, tt.wantBody, captured.body)
		})
	}
}

// TestSendAcceptsCreated verifies that a 201 status counts as success, as the
// REST API documents.
func TestSendAcceptsCreated(t *testing.T) {
	t.Parallel()

	service := newTestService(t, "homeassistant://s3cret@ha.example.com")
	client, _ := newRespondingClient(t, "201 Created", http.StatusCreated, "[]")
	service.SetHTTPClient(client)

	require.NoError(t, service.Send("created", nil))
}

// TestSendCutOffReply verifies that a reply whose body breaks off keeps the
// outcome of its status.
//
// A success status counts as sent, because Home Assistant accepted the
// notification and a retry would deliver it twice. An error status fails with
// that status and the read error.
func TestSendCutOffReply(t *testing.T) {
	t.Parallel()

	t.Run("success status", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, "homeassistant://s3cret@ha.example.com")
		service.SetHTTPClient(newCutOffClient(t, "200 OK", http.StatusOK, `[{"entity_id":`))

		require.NoError(t, service.Send("cut off", nil))
	})

	t.Run("error status", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, "homeassistant://s3cret@ha.example.com")
		service.SetHTTPClient(newCutOffClient(t, "500 Internal Server Error", http.StatusInternalServerError, `{"message":`))

		err := service.Send("cut off", nil)

		require.ErrorIs(t, err, ErrSendFailed)
		require.ErrorIs(t, err, ErrUnexpectedStatus)
		require.ErrorIs(t, err, io.ErrUnexpectedEOF)
		assert.ErrorContains(t, err, "500 Internal Server Error")
	})
}

// TestSendOversizedBody verifies that a response body over [httpbody.MaxSize]
// does not change the outcome of a send. A success status still succeeds. An
// error status still fails, and the error shows none of the body.
func TestSendOversizedBody(t *testing.T) {
	t.Parallel()

	t.Run("success status", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, "homeassistant://s3cret@ha.example.com")
		client, _ := newRespondingClient(t, "200 OK", http.StatusOK, "[]"+strings.Repeat(" ", httpbody.MaxSize))
		service.SetHTTPClient(client)

		require.NoError(t, service.Send("oversized", nil))
	})

	t.Run("error status", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, "homeassistant://s3cret@ha.example.com")
		body := strings.Repeat("#", httpbody.MaxSize+10)
		client, _ := newRespondingClient(t, "500 Internal Server Error", http.StatusInternalServerError, body)
		service.SetHTTPClient(client)

		err := service.Send("oversized", nil)

		require.ErrorIs(t, err, ErrUnexpectedStatus)
		assert.NotContains(t, err.Error(), "#")
	})
}

// TestSendChecksConfig verifies that a send checks a config built in code as
// reading a URL does.
//
// A config without a token or a host fails before any request. So does a host
// that holds a port, and a port out of range. A path prefix with a ".."
// segment fails too, as does an invalid notify service.
func TestSendChecksConfig(t *testing.T) {
	t.Parallel()

	// tests lists config changes with the error the send must return.
	tests := []struct {
		change  func(config *Config)
		wantErr error
		name    string
	}{
		{name: "zero config", change: func(config *Config) { *config = Config{} }, wantErr: ErrTokenMissing},
		{name: "no host", change: func(config *Config) { config.Host = "" }, wantErr: ErrHostMissing},
		{name: "host with a port", change: func(config *Config) { config.Host = "ha.example.com:8123" }, wantErr: serviceurl.ErrInvalidHost},
		{name: "path prefix that walks up", change: func(config *Config) { config.Path = "/ha/../../evil" }, wantErr: serviceurl.ErrInvalidPathSegment},
		{name: "negative port", change: func(config *Config) { config.Port = -1 }, wantErr: ErrInvalidPort},
		{name: "port above 65535", change: func(config *Config) { config.Port = 65536 }, wantErr: ErrInvalidPort},
		{name: "invalid service", change: func(config *Config) { config.Service = "not a service" }, wantErr: ErrInvalidService},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newTestService(t, "homeassistant://token@ha.example.com")
			// The mock has no expectations, so a request fails the test.
			service.SetHTTPClient(mocks.NewMockHTTPClient(t))
			tt.change(service.Config)

			require.ErrorIs(t, service.Send("Message", nil), tt.wantErr)
		})
	}
}

// TestSendParamsLeaveConfigUnchanged verifies that params apply to a copy of
// the config for one send, so the stored config and the next send keep the
// configured values.
func TestSendParamsLeaveConfigUnchanged(t *testing.T) {
	t.Parallel()

	service := newTestService(t, "homeassistant://s3cret@ha.example.com")
	want := *service.Config

	client, _ := newRespondingClient(t, "200 OK", http.StatusOK, "[]")
	service.SetHTTPClient(client)

	require.NoError(t, service.Send("first", &types.Params{"title": "Override", "nid": "one"}))
	assert.Equal(t, want, *service.Config)

	client, captured := newRespondingClient(t, "200 OK", http.StatusOK, "[]")
	service.SetHTTPClient(client)

	require.NoError(t, service.Send("second", nil))
	assert.JSONEq(t, `{"message":"second"}`, captured.body)
}

// TestSendLeavesConfiguredTargetsUnchanged verifies that a send drops the empty
// targets of a config built in code, as reading its URL would.
//
// The stored targets stay as they were.
func TestSendLeavesConfiguredTargetsUnchanged(t *testing.T) {
	t.Parallel()

	service := newTestService(t, "homeassistant://s3cret@ha.example.com?service=notify.notify")
	want := []string{"", "device1", "", "device2"}
	service.Config.Targets = slices.Clone(want)

	client, captured := newRespondingClient(t, "200 OK", http.StatusOK, "[]")
	service.SetHTTPClient(client)

	require.NoError(t, service.Send("Message", nil))
	assert.JSONEq(t, `{"message":"Message","target":["device1","device2"]}`, captured.body)
	assert.Equal(t, want, service.Config.Targets)
}

// TestSendContextErrors verifies that a send rejects an empty message or an
// invalid param before any request, fails with ErrSendFailed and
// ErrUnexpectedStatus for an error status, wraps a transport error, and stops
// when the caller's context is canceled.
func TestSendContextErrors(t *testing.T) {
	t.Parallel()

	// rejectedSends lists messages and params that fail before any request.
	rejectedSends := []struct {
		params  *types.Params
		wantErr error
		name    string
		message string
	}{
		{name: "empty message", message: "", wantErr: ErrMessageEmpty},
		{name: "unknown param", message: "Message", params: &types.Params{"foo": "bar"}, wantErr: format.ErrInvalidConfigKey},
		{name: "invalid service param", message: "Message", params: &types.Params{"service": "../config"}, wantErr: ErrInvalidService},
	}

	for _, tt := range rejectedSends {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newTestService(t, "homeassistant://s3cret@ha.example.com")
			// The mock has no expectations, so a request fails the test.
			service.SetHTTPClient(mocks.NewMockHTTPClient(t))

			require.ErrorIs(t, service.SendContext(t.Context(), tt.message, tt.params), tt.wantErr)
		})
	}

	// statusTests lists error responses with the text that follows the status in
	// the error. Home Assistant answers some requests with plain text, which only
	// repeats the status.
	statusTests := []struct {
		name       string
		status     string
		body       string
		want       string
		statusCode int
	}{
		{name: "unauthorized", status: "401 Unauthorized", statusCode: http.StatusUnauthorized, body: "401: Unauthorized"},
		{name: "bad request", status: "400 Bad Request", statusCode: http.StatusBadRequest, body: `{"message":"Invalid JSON specified."}`, want: ": Invalid JSON specified."},
		{
			name: "message with the token", status: "400 Bad Request", statusCode: http.StatusBadRequest,
			body: `{"message":"unknown token s3cret"}`, want: ": unknown token [redacted]",
		},
		{name: "page of a proxy", status: "502 Bad Gateway", statusCode: http.StatusBadGateway, body: "<html>Bearer s3cret</html>"},
		{name: "not found", status: "404 Not Found", statusCode: http.StatusNotFound, body: "404: Not Found"},
	}

	for _, tt := range statusTests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := newTestService(t, "homeassistant://s3cret@ha.example.com")
			client, _ := newRespondingClient(t, tt.status, tt.statusCode, tt.body)
			service.SetHTTPClient(client)

			err := service.SendContext(t.Context(), "fail", nil)

			require.ErrorIs(t, err, ErrSendFailed)
			require.ErrorIs(t, err, ErrUnexpectedStatus)
			assert.True(t, strings.HasSuffix(err.Error(), ": "+tt.status+tt.want), err.Error())
		})
	}

	t.Run("transport error", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, "homeassistant://s3cret@ha.example.com/SECRETprefix")
		client := mocks.NewMockHTTPClient(t)
		client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
			return nil, &url.Error{Op: "Post", URL: req.URL.String(), Err: errTransport}
		}).Once()
		service.SetHTTPClient(client)

		err := service.SendContext(t.Context(), "fail", nil)

		require.ErrorIs(t, err, ErrSendFailed)
		require.ErrorIs(t, err, errTransport)
		assert.NotContains(t, err.Error(), "SECRETprefix")
	})

	t.Run("canceled context", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		client := mocks.NewMockHTTPClient(t)
		client.EXPECT().Do(mock.Anything).RunAndReturn(func(req *http.Request) (*http.Response, error) {
			return nil, req.Context().Err()
		}).Once()

		service := newTestService(t, "homeassistant://token@ha.example.invalid")
		service.SetHTTPClient(client)

		require.ErrorIs(t, service.SendContext(ctx, "message", nil), context.Canceled)
	})
}

// TestSendRejectsInvalidHost verifies that a host a URL cannot hold fails the
// send before any request, without the URL in the error.
func TestSendRejectsInvalidHost(t *testing.T) {
	t.Parallel()

	service := newTestService(t, "homeassistant://s3cret@ha.example.com/SECRETprefix")
	service.Config.Host = "bad host"
	// The mock has no expectations, so a request fails the test.
	service.SetHTTPClient(mocks.NewMockHTTPClient(t))

	err := service.Send("message", nil)

	require.ErrorIs(t, err, serviceurl.ErrInvalidHost)
	assert.NotContains(t, err.Error(), "SECRETprefix")
}

// TestSendDefaultClient verifies that a send with a nil *http.Client uses a
// default client that honors the caller's context. The context is canceled
// before the send, so the transport returns before it dials Home Assistant.
func TestSendDefaultClient(t *testing.T) {
	t.Parallel()

	service := newTestService(t, "homeassistant://s3cret@ha.example.com/SECRETprefix")
	service.SetHTTPClient((*http.Client)(nil))

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := service.SendContext(ctx, "Message", nil)

	require.ErrorIs(t, err, context.Canceled)
	assert.NotContains(t, err.Error(), "SECRETprefix")
}

// TestSetHTTPClient verifies that SetHTTPClient makes sends use a custom
// client, and that a nil *http.Client restores the default client.
func TestSetHTTPClient(t *testing.T) {
	t.Parallel()

	t.Run("custom client", func(t *testing.T) {
		t.Parallel()

		client := mocks.NewMockHTTPClient(t)
		service := newTestService(t, "homeassistant://s3cret@ha.example.com")
		service.SetHTTPClient(client)

		assert.Same(t, client, service.client.Client())
	})

	t.Run("nil *http.Client", func(t *testing.T) {
		t.Parallel()

		client := mocks.NewMockHTTPClient(t)
		service := newTestService(t, "homeassistant://s3cret@ha.example.com")
		service.SetHTTPClient(client)
		service.SetHTTPClient((*http.Client)(nil))

		assert.IsType(t, &http.Client{}, service.client.Client())
	})
}

// TestDefaultClientTLSSettings verifies that the default clients follow the
// TLS settings of each send. The server's certificate is self-signed, so a
// send succeeds only when it skips verification, which the URL, the params,
// a second Initialize, or a nil client that restores the default can ask for.
func TestDefaultClientTLSSettings(t *testing.T) {
	t.Parallel()

	newServer := func(t *testing.T) string {
		t.Helper()

		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		t.Cleanup(server.Close)

		return strings.TrimPrefix(server.URL, "https://")
	}

	t.Run("verifies the certificate", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, "homeassistant://s3cret@"+newServer(t))

		_, isCertErr := errors.AsType[*tls.CertificateVerificationError](service.Send("Message", nil))
		assert.True(t, isCertErr, "error is not a certificate verification error")
	})

	t.Run("skiptlsverify param", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, "homeassistant://s3cret@"+newServer(t))

		require.NoError(t, service.Send("Message", &types.Params{"skiptlsverify": "yes"}))
	})

	t.Run("nil client restores skiptlsverify", func(t *testing.T) {
		t.Parallel()

		service := newTestService(t, "homeassistant://s3cret@"+newServer(t)+"?skiptlsverify=yes")
		service.SetHTTPClient(mocks.NewMockHTTPClient(t))
		service.SetHTTPClient(nil)

		require.NoError(t, service.Send("Message", nil))
	})

	t.Run("Initialize applies new TLS settings", func(t *testing.T) {
		t.Parallel()

		host := newServer(t)
		service := newTestService(t, "homeassistant://s3cret@"+host)

		require.NoError(t, service.Initialize(
			parseTestURL(t, "homeassistant://s3cret@"+host+"?skiptlsverify=yes"),
			log.New(t.Output(), "", 0),
		))
		require.NoError(t, service.Send("Message", nil))
	})
}

// TestSendWarnings verifies that the insecure and plaintext warnings are each
// logged once over two sends, until the service is initialized again. The
// insecure warning is never logged for an injected client.
func TestSendWarnings(t *testing.T) {
	t.Parallel()

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	host := strings.TrimPrefix(server.URL, "https://")

	t.Run("insecure", func(t *testing.T) {
		t.Parallel()

		var logs bytes.Buffer

		service := &Service{}
		require.NoError(t, service.Initialize(
			parseTestURL(t, "homeassistant://s3cret@"+host+"?skiptlsverify=yes"),
			log.New(&logs, "", 0),
		))

		require.NoError(t, service.Send("Message", nil))
		require.NoError(t, service.Send("Message", nil))
		assert.Equal(t, "WARN skipping TLS certificate verification\n", logs.String())
	})

	t.Run("insecure with an injected client", func(t *testing.T) {
		t.Parallel()

		var logs bytes.Buffer

		service := &Service{}
		require.NoError(t, service.Initialize(
			parseTestURL(t, "homeassistant://s3cret@"+host+"?skiptlsverify=yes"),
			log.New(&logs, "", 0),
		))
		service.SetHTTPClient(server.Client())

		require.NoError(t, service.Send("Message", nil))
		assert.Empty(t, logs.String())
	})

	t.Run("plaintext", func(t *testing.T) {
		t.Parallel()

		plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		t.Cleanup(plain.Close)

		var logs bytes.Buffer

		service := &Service{}
		require.NoError(t, service.Initialize(
			parseTestURL(t, "homeassistant://s3cret@"+strings.TrimPrefix(plain.URL, "http://")+"?disabletls=yes"),
			log.New(&logs, "", 0),
		))
		service.SetHTTPClient(plain.Client())

		require.NoError(t, service.Send("Message", nil))
		require.NoError(t, service.Send("Message", nil))
		assert.Equal(t, "WARN sending without TLS\n", logs.String())

		// Initializing the service again lets the warning appear again.
		require.NoError(t, service.Initialize(
			parseTestURL(t, "homeassistant://s3cret@"+strings.TrimPrefix(plain.URL, "http://")+"?disabletls=yes"),
			log.New(&logs, "", 0),
		))
		require.NoError(t, service.Send("Message", nil))
		assert.Equal(t, "WARN sending without TLS\nWARN sending without TLS\n", logs.String())
	})
}

package router

import (
	"log"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// mockCustomURL is a custom URL for a service that supports custom URLs.
const mockCustomURL = "generic+https://example.com/webhook"

// newTestRouter returns a router without services whose log output goes to the
// test's output.
//
// Parameters:
//   - t: the test that receives the router's log output.
//
// Returns:
//   - *ServiceRouter: an empty router with a logger.
func newTestRouter(t *testing.T) *ServiceRouter {
	t.Helper()

	return &ServiceRouter{logger: log.New(t.Output(), "", 0)}
}

// TestNew verifies that the deprecated New still builds a working router, as
// NewWithOptions does with default options.
func TestNew(t *testing.T) {
	t.Parallel()

	r, err := New(log.New(t.Output(), "", 0), "logger://")
	require.NoError(t, err)
	assert.Len(t, r.services, 1)
}

// TestExtractServiceName verifies that ExtractServiceName returns the service
// scheme for plain and custom URLs, keeps a non-empty fragment, and rejects
// URLs without a valid scheme or with an empty fragment.
func TestExtractServiceName(t *testing.T) {
	t.Parallel()

	// tests lists URLs with the service name they should resolve to, or the
	// error they should fail with.
	tests := []struct {
		wantErr  error
		name     string
		rawURL   string
		want     string
		wantFrag string
	}{
		{name: "plain URL", rawURL: "slack://rest/of/url", want: "slack"},
		{name: "custom URL", rawURL: "teams+https://rest/of/url", want: "teams"},
		{name: "non-empty fragment", rawURL: "rocketchat://host/token/a/b#@user", want: "rocketchat", wantFrag: "@user"},
		{name: "missing scheme", rawURL: "://rest/of/url", wantErr: ErrParseURLFailed},
		{name: "scheme with a space", rawURL: "a d://rest/of/url", wantErr: ErrParseURLFailed},
		{name: "empty fragment", rawURL: "mqtt://broker/home/#", wantErr: ErrEmptyFragment},
		{name: "empty fragment after a query", rawURL: "mqtt://broker/home/?qos=1#", wantErr: ErrEmptyFragment},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			serviceName, serviceURL, err := newTestRouter(t).ExtractServiceName(tt.rawURL)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Empty(t, serviceName)

				return
			}

			assert.Equal(t, tt.wantFrag, serviceURL.Fragment)

			require.NoError(t, err)
			assert.Equal(t, tt.want, serviceName)
		})
	}
}

// TestInitServiceCustomURL verifies that initService accepts a custom URL only
// for a service that supports custom URLs, with or without a logger, and rejects
// a custom URL for an unknown service.
func TestInitServiceCustomURL(t *testing.T) {
	t.Parallel()

	t.Run("unknown service", func(t *testing.T) {
		t.Parallel()

		service, err := newTestRouter(t).initService("log+https://hybr.is")
		require.ErrorIs(t, err, ErrUnknownService)
		assert.Nil(t, service)
	})

	t.Run("unsupported service", func(t *testing.T) {
		t.Parallel()

		service, err := newTestRouter(t).initService("logger+https://hybr.is")
		require.ErrorIs(t, err, ErrCustomURLsNotSupported)
		assert.Nil(t, service)
	})

	t.Run("supported service", func(t *testing.T) {
		t.Parallel()

		service, err := newTestRouter(t).initService(mockCustomURL)
		require.NoError(t, err)
		assert.NotNil(t, service)
	})

	t.Run("router without a logger", func(t *testing.T) {
		t.Parallel()

		service, err := (&ServiceRouter{}).initService(mockCustomURL)
		require.NoError(t, err)
		assert.NotNil(t, service)
	})
}

// TestEnqueue verifies that Enqueue adds messages to the queue, applying any
// format arguments.
func TestEnqueue(t *testing.T) {
	t.Parallel()

	r := newTestRouter(t)

	r.Enqueue("message body")
	r.Enqueue("message with number %d", 5)

	assert.Equal(t, []string{"message body", "message with number 5"}, r.queue)
}

// TestNilRouterSends verifies that every send on a nil router, Route
// included, reports [ErrNoSenders] instead of panicking, and that Close and
// Flush on one do nothing.
func TestNilRouterSends(t *testing.T) {
	t.Parallel()

	var r *ServiceRouter

	items := []types.MessageItem{{Text: "message"}}

	assert.Equal(t, []error{ErrNoSenders}, r.Send("message", nil))
	assert.Equal(t, []error{ErrNoSenders}, r.SendContext(t.Context(), "message", nil))
	assert.Equal(t, []error{ErrNoSenders}, r.SendItems(items, types.Params{}))
	assert.Equal(t, []error{ErrNoSenders}, r.SendItemsContext(t.Context(), items, types.Params{}))
	assert.Equal(t, ErrNoSenders, r.Route("logger://", "message"))

	var asyncErrs []error

	require.NotPanics(t, func() {
		for err := range r.SendAsync("message", nil) {
			asyncErrs = append(asyncErrs, err)
		}
	})
	assert.Equal(t, []error{ErrNoSenders}, asyncErrs)

	assert.NotPanics(t, func() { r.Flush(nil) })
	assert.NoError(t, r.Close())
}

// TestQueueConcurrentUse verifies that Enqueue and Flush can run from several
// goroutines at once. The race detector reports the queue if it is shared
// without a lock.
func TestQueueConcurrentUse(t *testing.T) {
	t.Parallel()

	const (
		writers  = 8
		messages = 50
	)

	r := newTestRouter(t)

	var waitGroup sync.WaitGroup

	for range writers {
		waitGroup.Go(func() {
			for i := range messages {
				r.Enqueue("message %d", i)
			}
		})
	}

	waitGroup.Wait()

	assert.Len(t, r.queue, writers*messages)

	for range writers {
		waitGroup.Go(func() {
			r.Enqueue("message")
			r.Flush(nil)
		})
	}

	waitGroup.Wait()

	assert.Empty(t, r.queue)
}

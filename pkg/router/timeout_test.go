package router

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	"github.com/nicholas-fedor/shoutrrr/pkg/types/mocks"
)

// budgetMock is a service assembled from generated mocks.
type budgetMock struct {
	*mocks.MockService
	*mocks.MockContextSender
	*mocks.MockServiceTimeout
}

// pastDeadlineContext is a context whose deadline has passed but whose Done
// channel never closes, so a result arriving with an expired budget is handled
// by the result branch of awaitResult rather than racing the Done branch.
type pastDeadlineContext struct {
	context.Context //nolint:containedctx // The test context wraps one to change its deadline.

	// deadline is the deadline the context reports.
	deadline time.Time
}

// errRefused is a service's own reason for a failed send.
var errRefused = errors.New("broker refused the login")

func newBudgetMock(t *testing.T, id string, block func(context.Context) error) *budgetMock {
	t.Helper()

	service := mocks.NewMockService(t)
	sender := mocks.NewMockContextSender(t)
	timeout := mocks.NewMockServiceTimeout(t)

	service.EXPECT().Initialize(mock.Anything, mock.Anything).Return(nil)
	service.EXPECT().GetID().Return(id)
	sender.EXPECT().SendContext(mock.Anything, mock.Anything, mock.Anything).RunAndReturn(
		func(ctx context.Context, _ string, _ *types.Params) error {
			return block(ctx)
		},
	)

	return &budgetMock{
		MockService:        service,
		MockContextSender:  sender,
		MockServiceTimeout: timeout,
	}
}

func (m *budgetMock) expectBudget(budget time.Duration, optional bool) {
	call := m.MockServiceTimeout.EXPECT().ServiceTimeout(mock.Anything).Return(budget)
	if optional {
		call.Maybe()
	}
}

func registerService(t *testing.T, scheme string, service types.Service) {
	t.Helper()

	serviceMap[scheme] = func() types.Service { return service }

	t.Cleanup(func() { delete(serviceMap, scheme) })
}

func requireTimeout(t *testing.T, err error) {
	t.Helper()

	if !errors.Is(err, ErrServiceTimeout) {
		t.Fatalf("error = %v, want ErrServiceTimeout", err)
	}
}

//nolint:paralleltest // Modifies shared serviceMap and cannot run in parallel.
func TestSendBudget(t *testing.T) {
	tests := []struct {
		name     string
		scheme   string
		timeout  time.Duration
		assign   time.Duration
		reported time.Duration
		want     time.Duration
	}{
		{
			name:     "service budget extends the default",
			scheme:   "mock-budget",
			reported: 30 * time.Second,
			want:     30 * time.Second,
		},
		{
			name:     "sender timeout caps the service",
			scheme:   "mock-cap",
			timeout:  2 * time.Second,
			reported: 30 * time.Second,
			want:     2 * time.Second,
		},
		{
			name:     "assigned timeout caps the service",
			scheme:   "mock-assign",
			assign:   2 * time.Second,
			reported: 30 * time.Second,
			want:     2 * time.Second,
		},
		{
			name:     "shorter service budget keeps the default",
			scheme:   "mock-short",
			reported: time.Second,
			want:     DefaultTimeout,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := newBudgetMock(t, tt.scheme, func(ctx context.Context) error {
				<-ctx.Done()

				return ctx.Err()
			})
			service.expectBudget(tt.reported, tt.timeout > 0 || tt.assign > 0)
			registerService(t, tt.scheme, service)

			synctest.Test(t, func(t *testing.T) {
				serviceRouter, err := NewWithOptions(nil, types.SenderOptions{Timeout: tt.timeout}, tt.scheme+"://")
				if err != nil {
					t.Fatalf("NewWithOptions: %v", err)
				}

				if tt.assign > 0 {
					serviceRouter.Timeout = tt.assign
				}

				start := time.Now()
				errs := serviceRouter.Send("hello", nil)

				if time.Since(start) != tt.want {
					t.Fatalf("elapsed = %s, want %s", time.Since(start), tt.want)
				}

				if len(errs) != 1 {
					t.Fatalf("Send returned %d errors, want 1", len(errs))
				}

				requireTimeout(t, errs[0])
			})
		})
	}
}

//nolint:paralleltest // Modifies shared serviceMap and cannot run in parallel.
func TestSendWithoutServiceTimeoutUsesDefault(t *testing.T) {
	const scheme = "mock-hang"

	service := mocks.NewMockService(t)
	service.EXPECT().Initialize(mock.Anything, mock.Anything).Return(nil)
	service.EXPECT().GetID().Return(scheme)
	registerService(t, scheme, service)

	synctest.Test(t, func(t *testing.T) {
		// The release channel has to be created in the bubble. A channel from
		// outside is not a durable block, so the fake clock never advances.
		release := make(chan struct{})

		service.EXPECT().Send(mock.Anything, mock.Anything).RunAndReturn(func(string, *types.Params) error {
			<-release

			return nil
		})

		serviceRouter, err := NewWithOptions(nil, types.SenderOptions{}, scheme+"://")
		if err != nil {
			t.Fatalf("NewWithOptions: %v", err)
		}

		start := time.Now()
		errs := serviceRouter.Send("hello", nil)

		close(release)
		synctest.Wait()

		if want := DefaultTimeout + lateResultWait; time.Since(start) != want {
			t.Fatalf("elapsed = %s, want %s", time.Since(start), want)
		}

		if len(errs) != 1 {
			t.Fatalf("Send returned %d errors, want 1", len(errs))
		}

		requireTimeout(t, errs[0])
	})
}

// Deadline reports the deadline that has passed.
//
// Returns:
//   - time.Time: the deadline.
//   - bool: always true.
func (c pastDeadlineContext) Deadline() (time.Time, bool) {
	return c.deadline, true
}

// TestAwaitResultTimeoutLabel verifies that a service's error is labeled
// ErrServiceTimeout, and kept, only when the service's own budget ran out. An
// error from a part of the send whose own deadline came earlier, or from a send
// that the caller's context ended, is returned as the service reported it.
func TestAwaitResultTimeoutLabel(t *testing.T) {
	t.Parallel()

	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	past := time.Now().Add(-time.Second)
	deadlineErr := fmt.Errorf("sending to chat %q: %w", "hung", context.DeadlineExceeded)

	// tests lists caller contexts, budget ends and service errors with whether the
	// result should be labeled.
	tests := []struct {
		ctx        context.Context //nolint:containedctx // Each case needs its own caller context.
		budget     time.Time
		serviceErr error
		name       string
		labeled    bool
	}{
		{
			name:       "budget ran out",
			ctx:        t.Context(),
			budget:     past,
			serviceErr: deadlineErr,
			labeled:    true,
		},
		{
			name:       "budget ran out with an error that is not a deadline",
			ctx:        t.Context(),
			budget:     past,
			serviceErr: errRefused,
			labeled:    true,
		},
		{
			name:       "budget still live",
			ctx:        t.Context(),
			budget:     time.Now().Add(time.Hour),
			serviceErr: deadlineErr,
			labeled:    false,
		},
		{
			name:       "caller's deadline passed first",
			ctx:        pastDeadlineContext{Context: t.Context(), deadline: past},
			budget:     past,
			serviceErr: deadlineErr,
			labeled:    false,
		},
		{
			name:       "caller canceled first",
			ctx:        canceled,
			budget:     past,
			serviceErr: context.Canceled,
			labeled:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result := make(chan error, 1)
			result <- tt.serviceErr

			sendCtx := pastDeadlineContext{Context: t.Context(), deadline: tt.budget}
			err := awaitResult(tt.ctx, sendCtx, result, "telegram", 0)

			var targetErr *types.TargetError

			require.ErrorAs(t, err, &targetErr)
			require.ErrorIs(t, err, tt.serviceErr)

			if tt.labeled {
				require.ErrorIs(t, err, ErrServiceTimeout)
			} else {
				require.NotErrorIs(t, err, ErrServiceTimeout)
				assert.Equal(t, tt.serviceErr, targetErr.Err)
			}
		})
	}
}

// TestAwaitResultAfterBudget verifies what a send reports when the service's
// result arrives after the budget ran out, and that the wait for it ends after
// half a second or with the caller's context.
func TestAwaitResultAfterBudget(t *testing.T) {
	t.Parallel()

	const budget = 2 * time.Second

	// tests lists when the service returns and the caller cancels, counted from
	// the end of the budget, with the outcome. A zero cancelAfter never cancels.
	tests := []struct {
		serviceErr  error
		wantErr     error
		name        string
		wantText    string
		returnAfter time.Duration
		cancelAfter time.Duration
		wantWait    time.Duration
	}{
		{
			name:        "error within the wait",
			serviceErr:  errRefused,
			returnAfter: 100 * time.Millisecond,
			wantWait:    100 * time.Millisecond,
			wantErr:     ErrServiceTimeout,
			wantText:    "failed to send: timed out: mqtt: broker refused the login",
		},
		{
			name:        "success within the wait",
			returnAfter: 100 * time.Millisecond,
			wantWait:    100 * time.Millisecond,
		},
		{
			name:        "error after the wait",
			serviceErr:  errRefused,
			returnAfter: time.Minute,
			wantWait:    lateResultWait,
			wantErr:     ErrServiceTimeout,
			wantText:    "failed to send: timed out: mqtt",
		},
		{
			name:        "caller cancels during the wait",
			serviceErr:  errRefused,
			returnAfter: time.Minute,
			cancelAfter: 100 * time.Millisecond,
			wantWait:    100 * time.Millisecond,
			wantErr:     context.Canceled,
			wantText:    "sending to mqtt: context canceled",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				ctx, cancelCaller := context.WithCancel(t.Context())
				defer cancelCaller()

				sendCtx, cancel := context.WithTimeout(ctx, budget)
				defer cancel()

				if tt.cancelAfter > 0 {
					time.AfterFunc(budget+tt.cancelAfter, cancelCaller)
				}

				result := make(chan error, 1)

				time.AfterFunc(budget+tt.returnAfter, func() { result <- tt.serviceErr })

				start := time.Now()
				err := awaitResult(ctx, sendCtx, result, "mqtt", 3)

				assert.Equal(t, budget+tt.wantWait, time.Since(start))

				if tt.wantErr == nil {
					require.NoError(t, err)

					return
				}

				var targetErr *types.TargetError

				require.ErrorAs(t, err, &targetErr)
				require.ErrorIs(t, err, tt.wantErr)
				require.EqualError(t, targetErr.Err, tt.wantText)
				assert.Equal(t, 3, targetErr.Index)
			})
		})
	}
}

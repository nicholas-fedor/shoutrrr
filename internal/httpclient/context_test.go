package httpclient

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// TestBoundContext verifies that a context with a deadline is returned as it
// is. A context without one gets the budget, or the default send timeout when
// the budget is not positive.
func TestBoundContext(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		budget time.Duration
		want   time.Duration
	}{
		{name: "budget", budget: 30 * time.Second, want: 30 * time.Second},
		{name: "zero budget", budget: 0, want: types.DefaultSendTimeout},
		{name: "negative budget", budget: -time.Second, want: types.DefaultSendTimeout},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := BoundContext(t.Context(), tt.budget)
				defer cancel()

				deadline, ok := ctx.Deadline()
				assert.True(t, ok, "the context should have a deadline")
				assert.Equal(t, tt.want, time.Until(deadline))
			})
		})
	}

	t.Run("caller deadline kept", func(t *testing.T) {
		t.Parallel()

		parent, cancelParent := context.WithTimeout(t.Context(), time.Hour)
		defer cancelParent()

		ctx, cancel := BoundContext(parent, time.Second)
		defer cancel()

		assert.Equal(t, parent, ctx)

		cancel()
		assert.NoError(t, ctx.Err(), "cancel should not end the caller's context")
	})
}

// TestSendItems verifies that every item is sent in order after a failure, and
// that every failure is returned.
func TestSendItems(t *testing.T) {
	t.Parallel()

	errB := errors.New("b failed")
	errD := errors.New("d failed")

	var sent []string

	err := SendItems(t.Context(), []string{"a", "b", "c", "d"}, SharedDeadline,
		func(_ context.Context, item string) error {
			sent = append(sent, item)

			switch item {
			case "b":
				return errB
			case "d":
				return errD
			default:
				return nil
			}
		})

	assert.Equal(t, []string{"a", "b", "c", "d"}, sent)
	require.ErrorIs(t, err, errB)
	require.ErrorIs(t, err, errD)
	assert.Len(t, unwrapAll(t, err), 2)
}

// TestSendItemsSuccess verifies that sending every item, or no items, returns
// nil.
func TestSendItemsSuccess(t *testing.T) {
	t.Parallel()

	succeed := func(context.Context, int) error { return nil }

	require.NoError(t, SendItems(t.Context(), []int{1, 2}, SharedDeadline, succeed))
	require.NoError(t, SendItems(t.Context(), nil, SharedDeadline, succeed))
}

// TestSendItemsContextEnds verifies that a context that ends stops the
// remaining items and that its error is reported once.
func TestSendItemsContextEnds(t *testing.T) {
	t.Parallel()

	// tests lists how the item that sees the context end reports it.
	tests := []struct {
		send func(ctx context.Context, cancel context.CancelFunc) error
		name string
		want int
	}{
		{
			name: "item returns the context's error",
			send: func(ctx context.Context, cancel context.CancelFunc) error {
				cancel()

				return fmt.Errorf("sending: %w", ctx.Err())
			},
			want: 1,
		},
		{
			name: "item succeeds",
			send: func(_ context.Context, cancel context.CancelFunc) error {
				cancel()

				return nil
			},
			want: 1,
		},
		{
			name: "item fails with another error",
			send: func(_ context.Context, cancel context.CancelFunc) error {
				cancel()

				return errors.New("rejected")
			},
			want: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithCancel(t.Context())
			t.Cleanup(cancel)

			var sent int

			err := SendItems(ctx, []string{"a", "b", "c"}, SharedDeadline,
				func(ctx context.Context, _ string) error {
					sent++

					return tt.send(ctx, cancel)
				})

			assert.Equal(t, 1, sent)
			require.ErrorIs(t, err, context.Canceled)
			assert.Len(t, unwrapAll(t, err), tt.want)
		})
	}
}

// TestSendItemsContextEndsAfterLastItem verifies that a context that ends
// during the last item's request does not fail a send whose every item was
// sent.
func TestSendItemsContextEndsAfterLastItem(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)

	err := SendItems(ctx, []string{"a", "b"}, SharedDeadline,
		func(_ context.Context, item string) error {
			if item == "b" {
				cancel()
			}

			return nil
		})

	require.NoError(t, err)
}

// TestSendItemsCanceledBeforeStart verifies that a context that ended before
// the first item sends none and reports its error.
func TestSendItemsCanceledBeforeStart(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := SendItems(ctx, []string{"a"}, SharedDeadline, func(context.Context, string) error {
		t.Error("send called after the context ended")

		return nil
	})

	require.ErrorIs(t, err, context.Canceled)
}

// TestSendItemsSharedDeadline verifies that SharedDeadline and the zero
// ItemBudget give every item the send's context unchanged.
func TestSendItemsSharedDeadline(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
	defer cancel()

	for _, budget := range []ItemBudget{SharedDeadline, {}} {
		var contexts []context.Context

		err := SendItems(ctx, []string{"a", "b"}, budget, func(itemCtx context.Context, _ string) error {
			contexts = append(contexts, itemCtx)

			return nil
		})

		require.NoError(t, err)
		assert.Equal(t, []context.Context{ctx, ctx}, contexts)
	}
}

// TestPerItemHungItem verifies that an item that does not answer fails with
// its own error when its share of the time runs out.
//
// The next item is still sent.
func TestPerItemHungItem(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()

		var sent []string

		start := time.Now()

		err := SendItems(ctx, []string{"hung", "next"}, PerItem(10*time.Second),
			func(ctx context.Context, item string) error {
				sent = append(sent, item)

				if item == "hung" {
					<-ctx.Done()

					return fmt.Errorf("sending to %s: %w", item, ctx.Err())
				}

				return nil
			})

		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, "sending to hung: context deadline exceeded", err.Error())
		assert.Equal(t, []string{"hung", "next"}, sent)
		assert.Equal(t, 10*time.Second, time.Since(start))
	})
}

// TestPerItemShares verifies that each item may use an equal share of the
// time left when that share is longer than its budget.
//
// Time an item does not use carries over. The last item has all the time left.
func TestPerItemShares(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()

		var shares []time.Duration

		err := SendItems(ctx, []string{"a", "b", "c"}, PerItem(time.Second),
			func(ctx context.Context, _ string) error {
				deadline, ok := ctx.Deadline()
				require.True(t, ok)

				shares = append(shares, time.Until(deadline))

				time.Sleep(3 * time.Second)

				return nil
			})

		require.NoError(t, err)
		assert.Equal(t,
			[]time.Duration{10 * time.Second, 13500 * time.Millisecond, 24 * time.Second},
			shares)
	})
}

// TestPerItemShortDeadline verifies that a deadline too short for every item
// still gives each item at least its budget.
//
// Items are then sent one after another until the time runs out. Equal shares
// of 200ms would fail every 240ms request.
func TestPerItemShortDeadline(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		var delivered int

		err := SendItems(ctx, []int{1, 2, 3, 4, 5}, PerItem(300*time.Millisecond),
			func(ctx context.Context, _ int) error {
				select {
				case <-time.After(240 * time.Millisecond):
					delivered++

					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			})

		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, 4, delivered)
	})
}

// TestPerItemLastItem verifies that the last item keeps the send's deadline.
//
// The last item has all the time left, so it ends with the send's deadline
// error, reported once.
func TestPerItemLastItem(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()

		start := time.Now()

		err := SendItems(ctx, []string{"quick", "hung"}, PerItem(time.Second),
			func(ctx context.Context, item string) error {
				if item == "hung" {
					<-ctx.Done()

					return ctx.Err()
				}

				return nil
			})

		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Len(t, unwrapAll(t, err), 1, "the context's error is reported once")
		assert.Equal(t, 20*time.Second, time.Since(start))
	})
}

// TestPerItemEndsAfterItemTimeout verifies that the end of the send's context
// is reported even when an earlier item already failed with the same error.
//
// The first item fails with a deadline error when its share runs out, while
// the send's context is still live. The second item runs past the send's
// deadline and returns nil, so the third item is skipped. The send's own
// deadline error is the only sign of that.
func TestPerItemEndsAfterItemTimeout(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()

		var sent []string

		err := SendItems(ctx, []string{"hung", "slow", "skipped"}, PerItem(time.Second),
			func(ctx context.Context, item string) error {
				sent = append(sent, item)

				switch item {
				case "hung":
					<-ctx.Done()

					return fmt.Errorf("sending to %s: %w", item, ctx.Err())
				case "slow":
					time.Sleep(25 * time.Second)

					return nil
				default:
					return nil
				}
			})

		require.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Equal(t, []string{"hung", "slow"}, sent)
		assert.Len(t, unwrapAll(t, err), 2,
			"the item's error and the send's error are both reported")
	})
}

// TestPerItemUnshared verifies that a single item keeps the send's context.
//
// Items also get no deadline when the send has none.
func TestPerItemUnshared(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
	defer cancel()

	err := SendItems(ctx, []string{"only"}, PerItem(time.Second),
		func(itemCtx context.Context, _ string) error {
			assert.Equal(t, ctx, itemCtx)

			return nil
		})
	require.NoError(t, err)

	err = SendItems(t.Context(), []string{"a", "b"}, PerItem(time.Second),
		func(itemCtx context.Context, _ string) error {
			_, ok := itemCtx.Deadline()
			assert.False(t, ok)

			return nil
		})
	require.NoError(t, err)
}

// TestItemBudgetTotal verifies that a send budget gives each item its time and
// covers at least one item.
//
// A budget that shares the send's deadline, including one made from a time
// that is not positive, gives zero.
func TestItemBudgetTotal(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		budget ItemBudget
		items  int
		want   time.Duration
	}{
		{name: "no items", budget: PerItem(10 * time.Second), items: 0, want: 10 * time.Second},
		{name: "one item", budget: PerItem(10 * time.Second), items: 1, want: 10 * time.Second},
		{name: "three items", budget: PerItem(10 * time.Second), items: 3, want: 30 * time.Second},
		{name: "shared deadline", budget: SharedDeadline, items: 3, want: 0},
		{name: "negative time", budget: PerItem(-time.Second), items: 3, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.budget.Total(tt.items))
		})
	}
}

// unwrapAll returns the errors that err joins.
//
// Parameters:
//   - t: the test.
//   - err: an error made by errors.Join.
//
// Returns:
//   - []error: the joined errors.
func unwrapAll(t *testing.T, err error) []error {
	t.Helper()

	var joined interface{ Unwrap() []error }

	require.ErrorAs(t, err, &joined)

	return joined.Unwrap()
}

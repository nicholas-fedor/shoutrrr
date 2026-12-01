package httpclient

import (
	"context"
	"errors"
	"time"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// ItemBudget decides how long each item of a send may take.
//
// Use [SharedDeadline] or [PerItem]. The zero value is [SharedDeadline].
type ItemBudget struct {
	// perItem is the time one item is budgeted, or zero for items that share
	// the send's deadline.
	perItem time.Duration
}

// SharedDeadline gives every item the deadline of the whole send.
//
// It suits items that are parts of one exchange, such as the batches of one
// message or the stanzas of one session. Cutting one of them short would harm
// the others.
var SharedDeadline = ItemBudget{perItem: 0}

// BoundContext bounds a send by the service's budget when its context has no
// deadline. A context with a deadline is returned unchanged, so the router's
// send budget and the caller's own deadline always apply as they are.
//
// Parameters:
//   - ctx: the context of the send.
//   - budget: the service's send budget, as it reports through
//     [types.ServiceTimeout], or 0 for [types.DefaultSendTimeout].
//
// Returns:
//   - context.Context: ctx, or ctx bounded by the budget.
//   - context.CancelFunc: releases the bound. The caller always calls it.
func BoundContext(ctx context.Context, budget time.Duration) (context.Context, context.CancelFunc) {
	if _, hasDeadline := ctx.Deadline(); hasDeadline {
		return ctx, func() {}
	}

	if budget <= 0 {
		budget = types.DefaultSendTimeout
	}

	return context.WithTimeout(ctx, budget)
}

// PerItem gives each independent item, such as a chat or recipient, its own
// share of the send's time.
//
// Each item gets the longer of the given time and an equal share of the time
// left, but never past the send's deadline. An item that does not answer then
// cannot use up the time of the others. Time an item does not use carries over
// to the items after it, and the last item has all the time left.
//
// When the deadline comes from a service budget of the given time for each
// item, every item gets the given time. A caller's longer deadline makes the
// shares longer. A deadline too short for every item still gives each item the
// given time, so items are sent one after another until the time runs out.
//
// Parameters:
//   - perItem: the time one item's requests are budgeted. A value that is not
//     positive gives [SharedDeadline].
//
// Returns:
//   - ItemBudget: the budget.
func PerItem(perItem time.Duration) ItemBudget {
	return ItemBudget{perItem: perItem}
}

// SendItems makes the requests for each item in order and keeps going after
// an item fails.
//
// It starts an item only after the call for the item before it returns, so
// the calls may share values that each call changes. Each item gets the
// context that the budget gives it. Once the send's context ends, SendItems
// starts no more items and reports the context's error. That error appears
// once, even when a failed item already returned it.
//
// Parameters:
//   - ctx: the send's context.
//   - items: the items to send, such as chats, recipients, or message batches.
//   - budget: decides how long each item may take.
//   - send: makes the requests for one item. Its error should name the item.
//
// Returns:
//   - error: the failed items' errors joined with [errors.Join], or nil when
//     every item was sent. When the send's context ended the send, its error
//     is included once.
func SendItems[T any](
	ctx context.Context,
	items []T,
	budget ItemBudget,
	send func(context.Context, T) error,
) error {
	var errs []error

	// reported is set when the item that saw the send's context end returned
	// that context's error. An item whose own share ran out returns the same
	// sentinel while the send's context is still live. The check therefore
	// looks at the send's context after each item rather than at the errors
	// collected so far.
	reported := false

	for i, item := range items {
		if err := ctx.Err(); err != nil {
			if !reported {
				errs = append(errs, err)
			}

			break
		}

		itemCtx, cancel := budget.itemContext(ctx, len(items)-i)
		err := send(itemCtx, item)

		cancel()

		if err != nil {
			errs = append(errs, err)
			reported = ctx.Err() != nil && errors.Is(err, ctx.Err())
		}
	}

	return errors.Join(errs...)
}

// itemContext returns the context for one item.
//
// Parameters:
//   - ctx: the send's context.
//   - left: the number of items left, this one included.
//
// Returns:
//   - context.Context: the send's context bounded by the item's share of the
//     time, or the send's context unchanged when the share sets no earlier
//     deadline.
//   - context.CancelFunc: releases the item's context.
func (b ItemBudget) itemContext(ctx context.Context, left int) (context.Context, context.CancelFunc) {
	deadline, ok := ctx.Deadline()
	if b.perItem <= 0 || !ok {
		return ctx, func() {}
	}

	remaining := time.Until(deadline)

	share := max(remaining/time.Duration(left), b.perItem)
	if share >= remaining {
		return ctx, func() {}
	}

	return context.WithTimeout(ctx, share)
}

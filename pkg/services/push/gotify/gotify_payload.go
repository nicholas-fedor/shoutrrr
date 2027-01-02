package gotify

import (
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// newMessageRequest builds the request for a message.
//
// Parameters:
//   - message: the message text.
//   - config: the config for this send, with the title, priority, and extras.
//
// Returns:
//   - *MessageRequest: the request, without a priority when the config has
//     none of its own.
func newMessageRequest(message string, config *Config) *MessageRequest {
	// The request and the priority it may point to share one allocation.
	withPriority := &struct {
		request  MessageRequest
		priority int
	}{
		request:  MessageRequest{Extras: config.Extras, Date: nil, Priority: nil, Message: message, Title: config.Title},
		priority: config.Priority,
	}

	if config.Priority != 0 || config.prioritySet {
		withPriority.request.Priority = &withPriority.priority
	}

	return &withPriority.request
}

// parseExtras returns the extras param parsed as a JSON object, or the
// configured extras when the params set none.
//
// Parameters:
//   - params: the send params, which may hold the extras param as JSON.
//   - config: the config with the configured extras.
//
// Returns:
//   - Extras: the extras for this send.
//   - error: [ErrExtrasUnmarshalFailed] when the extras param is not a JSON
//     object.
func parseExtras(params *types.Params, config *Config) (Extras, error) {
	if params != nil {
		var extras Extras
		if err := extras.SetFromProp((*params)[extrasKey]); err != nil {
			return nil, ErrExtrasUnmarshalFailed
		}

		// A missing or empty param sets no extras, as null does, so the
		// configured ones apply.
		if extras != nil {
			return extras, nil
		}
	}

	return config.Extras, nil
}

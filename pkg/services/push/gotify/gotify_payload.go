package gotify

import (
	"encoding/json/v2"

	"github.com/nicholas-fedor/shoutrrr/internal/jsonopts"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// newMessageRequest builds the request for a message.
//
// Parameters:
//   - message: the message text.
//   - config: the config for this send, with the title and priority.
//   - extras: the custom key-value pairs to send with the message.
//
// Returns:
//   - *MessageRequest: the request, without a priority when the config has
//     none of its own.
func newMessageRequest(message string, config *Config, extras map[string]any) *MessageRequest {
	// The request and the priority it may point to share one allocation.
	withPriority := &struct {
		request  MessageRequest
		priority int
	}{
		request:  MessageRequest{Extras: extras, Date: nil, Priority: nil, Message: message, Title: config.Title},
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
//   - map[string]any: the extras for this send.
//   - error: [ErrExtrasUnmarshalFailed] when the extras param is not a JSON
//     object.
func parseExtras(params *types.Params, config *Config) (map[string]any, error) {
	if params != nil {
		if extrasStr, exists := (*params)[extrasKey]; exists && extrasStr != "" {
			var requestExtras map[string]any
			if err := json.Unmarshal([]byte(extrasStr), &requestExtras, jsonopts.UserInput); err != nil {
				return nil, ErrExtrasUnmarshalFailed
			}

			// A param of null sets no extras, so the configured ones apply.
			if requestExtras != nil {
				return requestExtras, nil
			}
		}
	}

	return config.Extras, nil
}

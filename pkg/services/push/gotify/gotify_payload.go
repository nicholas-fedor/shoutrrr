package gotify

import (
	"strings"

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

// extrasParam returns the extras param of a send under the key it was given,
// which matches in any case as the other params do.
//
// Parameters:
//   - params: the send params, or nil.
//
// Returns:
//   - key: the key as the params spell it, or "extras" when they hold none.
//   - value: the param's value, or empty when the params hold none.
func extrasParam(params *types.Params) (key, value string) { //nolint:nonamedreturns // Same-type returns need names.
	if params != nil {
		for paramKey, paramValue := range *params {
			// The length check rules out the letters outside ASCII that fold to
			// ASCII ones, such as the long s, since they take more bytes.
			if len(paramKey) == len(extrasKey) && strings.EqualFold(paramKey, extrasKey) {
				return paramKey, paramValue
			}
		}
	}

	return extrasKey, ""
}

// parseExtras returns the extras param parsed as a JSON object, or the
// configured extras when the param sets none.
//
// Parameters:
//   - param: the value of the extras param, or empty for none.
//   - configured: the configured extras.
//
// Returns:
//   - Extras: the extras for this send.
//   - error: [ErrExtrasUnmarshalFailed] when the param is not a JSON object.
func parseExtras(param string, configured Extras) (Extras, error) {
	var extras Extras
	if err := extras.SetFromProp(param); err != nil {
		return nil, ErrExtrasUnmarshalFailed
	}

	// An empty or null param sets no extras.
	if extras == nil {
		return configured, nil
	}

	return extras, nil
}

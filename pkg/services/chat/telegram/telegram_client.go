package telegram

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/redact"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	"github.com/nicholas-fedor/shoutrrr/pkg/util/jsonclient"
)

// apiClient calls the methods of a Bot API server with one bot token.
type apiClient struct {
	// httpClient sends the requests.
	httpClient types.HTTPClient
	// token is the bot token, which is part of every request URL.
	token string
	// apiURL is the base URL of the Bot API server, or empty for
	// https://api.telegram.org.
	apiURL string
}

// endpointURL returns the URL of a Bot API method, which is the server's base
// URL followed by /bot<token>/<method>.
//
// Parameters:
//   - endpoint: the Bot API method, such as sendMessage.
//
// Returns:
//   - string: the method's URL.
func (c *apiClient) endpointURL(endpoint string) string {
	base := strings.TrimSuffix(cmp.Or(c.apiURL, defaultAPIURL), "/")

	return base + "/bot" + c.token + "/" + endpoint
}

// getMe returns the bot's user.
//
// Returns:
//   - *User: the bot's user.
//   - error: the Telegram API error or the request error.
func (c *apiClient) getMe() (*User, error) {
	reply := &apiReply[User]{}
	if err := call(context.Background(), c, http.MethodGet, c.endpointURL("getMe"), nil, reply); err != nil {
		return nil, fmt.Errorf("getting bot info: %w", err)
	}

	return &reply.Result, nil
}

// getUpdates returns the latest updates.
//
// Parameters:
//   - offset: the identifier of the first update to return. Earlier updates
//     are confirmed and no longer returned.
//   - limit: the most updates to return, from 1 to 100.
//   - timeout: how many seconds to long poll, or 0 for none.
//   - allowedUpdates: the update types to receive, or nil to keep the previous
//     setting.
//
// Returns:
//   - []Update: the updates.
//   - error: the Telegram API error or the request error.
func (c *apiClient) getUpdates(
	offset int,
	limit int,
	timeout int,
	allowedUpdates []string,
) ([]Update, error) {
	request := &updatesRequest{
		Offset:         offset,
		Limit:          limit,
		Timeout:        timeout,
		AllowedUpdates: allowedUpdates,
	}
	reply := &apiReply[[]Update]{}

	if err := call(context.Background(), c, http.MethodPost, c.endpointURL("getUpdates"), request, reply); err != nil {
		return nil, fmt.Errorf("getting updates: %w", err)
	}

	return reply.Result, nil
}

// responseErr returns the error for a failed API call. The Telegram error
// comes from the body of an error status, or else from the fields of a reply
// that reported a failure.
//
// Parameters:
//   - req: the request, whose credentials are removed from the description.
//   - err: the error from the JSON client, which may be nil.
//   - errorCode: the error code decoded from a successful HTTP response.
//   - description: the error description decoded from a successful HTTP response.
//
// Returns:
//   - error: err wrapped with the Telegram error when there are both. Otherwise
//     the one there is, or [ErrUnexpectedResponse] when there is neither.
func (c *apiClient) responseErr(req *http.Request, err error, errorCode int, description string) error {
	apiErr := &responseError{}
	if !jsonclient.ErrorResponse(err, apiErr) {
		apiErr = &responseError{ErrorCode: errorCode, Description: description}
	}

	apiErr.Description = redact.ServerText(apiErr.Description, req, c.token)
	hasAPIErr := apiErr.ErrorCode != 0 || apiErr.Description != ""

	switch {
	case hasAPIErr && err != nil:
		return fmt.Errorf("%w: %w", err, apiErr)
	case hasAPIErr:
		return apiErr
	case err != nil:
		return err
	default:
		return ErrUnexpectedResponse
	}
}

// call sends a Bot API request through client and decodes its reply.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - client: the client that sends the request.
//   - method: the HTTP method.
//   - url: the URL of the Bot API method.
//   - request: the request body, or nil for none.
//   - reply: the value the reply is decoded into.
//
// Returns:
//   - error: the Telegram API error or the request error, which matches ctx's
//     error when ctx ends the request.
func call[T any](ctx context.Context, client *apiClient, method, url string, request any, reply *apiReply[T]) error {
	req, err := jsonclient.NewRequest(ctx, method, url, request)
	if err != nil {
		return err
	}

	if err := jsonclient.Do(client.httpClient, req, reply); err != nil || reply.OK == nil || !*reply.OK {
		return client.responseErr(req, err, reply.ErrorCode, reply.Description)
	}

	return nil
}

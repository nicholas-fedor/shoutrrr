package telegram

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/jsonopts"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	"github.com/nicholas-fedor/shoutrrr/pkg/util/jsonclient"
)

// Client for Telegram API.
type Client struct {
	// httpClient sends the requests, or is nil for a default client without a
	// timeout of its own.
	httpClient types.HTTPClient
	// token is the bot token, which is part of every request URL.
	token string
	// apiURL is the base URL of the Bot API server, or empty for
	// https://api.telegram.org.
	apiURL string
}

// GetBotInfo returns the bot User info.
//
// Returns:
//   - *User: the bot's user, from getMe.
//   - error: the Telegram API error or the request error.
func (c *Client) GetBotInfo() (*User, error) {
	req, err := jsonclient.NewRequest(context.Background(), http.MethodGet, c.endpointURL("getMe"), nil)
	if err != nil {
		return nil, fmt.Errorf("getting bot info: %w", err)
	}

	response := &userResponse{}
	if err := jsonclient.Do(c.httpClient, req, response); err != nil || !response.OK {
		return nil, fmt.Errorf("getting bot info: %w", responseErr(err, response.ErrorCode, response.Description))
	}

	return &response.Result, nil
}

// GetUpdates retrieves the latest updates.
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
func (c *Client) GetUpdates(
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

	req, err := jsonclient.NewRequest(context.Background(), http.MethodPost, c.endpointURL("getUpdates"), request)
	if err != nil {
		return nil, fmt.Errorf("getting updates: %w", err)
	}

	response := &updatesResponse{}
	if err := jsonclient.Do(c.httpClient, req, response); err != nil || !response.OK {
		return nil, fmt.Errorf("getting updates: %w", responseErr(err, response.ErrorCode, response.Description))
	}

	return response.Result, nil
}

// SendMessage sends the specified Message.
//
// It delegates to [Client.SendMessageContext] with [context.Background].
//
// Parameters:
//   - message: the message to send.
//
// Returns:
//   - *Message: the message Telegram created.
//   - error: the Telegram API error or the request error.
func (c *Client) SendMessage(message *SendMessagePayload) (*Message, error) {
	return c.SendMessageContext(context.Background(), message)
}

// SendMessageContext sends the specified Message.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - message: the message to send.
//
// Returns:
//   - *Message: the message Telegram created.
//   - error: the Telegram API error or the request error, which matches ctx's
//     error when ctx ends the request.
func (c *Client) SendMessageContext(ctx context.Context, message *SendMessagePayload) (*Message, error) {
	req, err := jsonclient.NewRequest(ctx, http.MethodPost, c.endpointURL("sendMessage"), message)
	if err != nil {
		return nil, fmt.Errorf("sending message: %w", err)
	}

	response := &messageResponse{}
	if err := jsonclient.Do(c.httpClient, req, response); err != nil || !response.OK {
		return nil, fmt.Errorf("sending message: %w", responseErr(err, response.ErrorCode, response.Description))
	}

	return response.Result, nil
}

// endpointURL returns the URL of a Bot API method, which is the server's base
// URL followed by /bot<token>/<method>.
//
// Parameters:
//   - endpoint: the Bot API method, such as sendMessage.
//
// Returns:
//   - string: the method's URL.
func (c *Client) endpointURL(endpoint string) string {
	base := strings.TrimSuffix(cmp.Or(c.apiURL, defaultAPIURL), "/")

	return base + "/bot" + c.token + "/" + endpoint
}

// GetErrorResponse retrieves the error message from a failed request.
//
// Parameters:
//   - body: the response body of the failed request.
//
// Returns:
//   - error: the Telegram API error, or nil when body is not a Telegram error response.
func GetErrorResponse(body string) error {
	response := &responseError{}
	if json.Unmarshal([]byte(body), response, jsonopts.Default) == nil &&
		(response.ErrorCode != 0 || response.Description != "") {
		return response
	}

	return nil
}

// responseErr returns the error for a failed API call.
//
// Parameters:
//   - err: the error from the JSON client, which may be nil.
//   - errorCode: the error code decoded from a successful HTTP response.
//   - description: the error description decoded from a successful HTTP response.
//
// Returns:
//   - error: the Telegram API error from the error body or the decoded fields,
//     wrapped with err when there is one, otherwise err, or [ErrUnexpectedResponse]
//     when the call reported no error.
func responseErr(err error, errorCode int, description string) error {
	apiErr := GetErrorResponse(jsonclient.ErrorBody(err))
	if apiErr == nil && (errorCode != 0 || description != "") {
		apiErr = &responseError{OK: false, ErrorCode: errorCode, Description: description}
	}

	switch {
	case apiErr != nil && err != nil:
		return fmt.Errorf("%w: %w", err, apiErr)
	case apiErr != nil:
		return apiErr
	case err != nil:
		return err
	default:
		return ErrUnexpectedResponse
	}
}

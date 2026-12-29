package gotify

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/internal/redact"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	"github.com/nicholas-fedor/shoutrrr/pkg/util/jsonclient"
)

// sendRequest posts the message to the Gotify API and checks the response.
// With header authentication, the token travels in the X-Gotify-Key header.
// Otherwise the message URL carries it in its query. A success reply that
// breaks off or is oversized counts as sent, because Gotify reports every
// failure with an error status. Its reply repeats the message, so a long
// message gives an oversized one.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - client: the HTTP client to send through.
//   - config: the configuration for this send.
//   - request: the JSON payload to send in the request body.
//
// Returns:
//   - error: [ErrSendFailed] wrapping the Gotify error in the body of an
//     error status, or the request error. The request error is a
//     [jsonclient.Error] for a status outside 200 to 299 or a reply that is
//     not JSON, and matches ctx's error when ctx ends the request.
func (s *Service) sendRequest(
	ctx context.Context,
	client types.HTTPClient,
	config *Config,
	request *MessageRequest,
) error {
	req, err := jsonclient.NewRequest(ctx, http.MethodPost, config.messageURL(), request)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrSendFailed, err)
	}

	if config.UseHeader {
		req.Header.Set("X-Gotify-Key", config.Token)
	}

	// The reply is the created message. It is decoded only to reject a reply
	// that is not JSON, such as a page from an intermediate server.
	err = jsonclient.Do(client, req, &struct{}{})
	if err == nil || errors.Is(err, httpbody.ErrReadFailed) {
		return nil
	}

	return fmt.Errorf("%w: %w", ErrSendFailed, serverError(err, req, config.Token))
}

// serverError returns the Gotify error in the body of an error status,
// labeled as a client or server error by status.
//
// Parameters:
//   - err: the request error.
//   - req: the request, whose credentials are removed from the server's texts.
//   - token: the application token, which the request can hold in a header.
//
// Returns:
//   - error: the labeled Gotify error, or err when its body holds none.
func serverError(err error, req *http.Request, token string) error {
	errorRes := &responseError{}
	if !jsonclient.ErrorResponse(err, errorRes) || errorRes.Name == "" {
		return err
	}

	errorRes.Name = redact.ServerText(errorRes.Name, req, token)
	errorRes.Description = redact.ServerText(errorRes.Description, req, token)

	// ErrorResponse matched, so err is a jsonclient.Error.
	jsonErr, _ := errors.AsType[jsonclient.Error](err)
	if jsonErr.StatusCode >= http.StatusInternalServerError {
		return fmt.Errorf("server error (%s): %w", redact.Status(jsonErr.StatusCode), errorRes)
	}

	return fmt.Errorf("client error (%s): %w", redact.Status(jsonErr.StatusCode), errorRes)
}

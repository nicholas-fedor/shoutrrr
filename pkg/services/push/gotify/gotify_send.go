package gotify

import (
	"context"
	"fmt"
	"net/http"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/internal/redact"
	"github.com/nicholas-fedor/shoutrrr/internal/redact/configredact"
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
//   - error: [ErrSendFailed] wrapping the request error, and the Gotify error
//     in the body of an error status. The request error is a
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

	if err := jsonclient.Do(client, req, &httpbody.UnneededReply{}); err != nil {
		return fmt.Errorf("%w: %w", ErrSendFailed, serverError(err, req, config))
	}

	return nil
}

// serverError adds the Gotify error in the body of an error status to the
// request error.
//
// Parameters:
//   - err: the request error.
//   - req: the request, whose credentials are removed from the server's texts.
//   - config: the config of the send, whose credentials are removed too.
//
// Returns:
//   - error: err wrapped with the Gotify error, or err when its body holds none.
func serverError(err error, req *http.Request, config *Config) error {
	errorRes := &responseError{}
	if !jsonclient.ErrorResponse(err, errorRes) || errorRes.Name == "" {
		return err
	}

	secrets := configredact.Secrets(config)
	errorRes.Name = redact.ServerText(errorRes.Name, req, secrets...)
	errorRes.Description = redact.ServerText(errorRes.Description, req, secrets...)

	return fmt.Errorf("%w: %w", err, errorRes)
}

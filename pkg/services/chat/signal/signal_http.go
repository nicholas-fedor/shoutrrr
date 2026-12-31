package signal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/internal/logging"
	"github.com/nicholas-fedor/shoutrrr/internal/meta"
	"github.com/nicholas-fedor/shoutrrr/internal/redact"
	"github.com/nicholas-fedor/shoutrrr/internal/redact/configredact"
	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	"github.com/nicholas-fedor/shoutrrr/pkg/util/jsonclient"
)

// Settings for requests to the REST API.
const (
	// batchTimeout is the time each recipient batch of a send is budgeted.
	batchTimeout = 30 * time.Second
)

// buildAPIURL constructs the Signal API endpoint URL from the configuration.
//
// Parameters:
//   - config: the service configuration
//
// Returns:
//   - string: the full API endpoint URL
func (s *Service) buildAPIURL(config *Config) string {
	scheme := "https"
	if config.DisableTLS {
		scheme = "http"
	}

	return (&url.URL{
		Scheme: scheme,
		Host:   serviceurl.JoinHostPortNumber(config.Host, config.Port),
		Path:   "/v2/send",
	}).String()
}

// createRequest builds the HTTP request for the Signal API.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - apiURL: the URL of the server's send endpoint.
//   - config: the service configuration.
//   - payload: the payload to send.
//
// Returns:
//   - *http.Request: the constructed HTTP request.
//   - error: the encoding or request building error.
func (s *Service) createRequest(
	ctx context.Context,
	apiURL string,
	config *Config,
	payload *sendMessagePayload,
) (*http.Request, error) {
	req, err := jsonclient.NewRequest(ctx, http.MethodPost, apiURL, payload)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", meta.UserAgent())
	s.setAuthentication(req, config)

	return req, nil
}

// handleSendResults logs the timestamp of each send result in a successful
// response and reports the recipients the sends could not reach. A response
// that cannot be decoded is logged, because the API accepted the message.
//
// Parameters:
//   - req: the request, whose context is passed to the log records and whose
//     credentials are removed from the server's texts.
//   - body: the response body, read up to [httpbody.MaxSize]+1 bytes.
//   - config: the config of the send, whose credentials are removed too.
//
// Returns:
//   - error: [ErrSendFailed] wrapping [ErrRecipientsFailed] with each failed
//     recipient and its reason, or nil.
func (s *Service) handleSendResults(req *http.Request, body io.Reader, config *Config) error {
	ctx := req.Context()

	var results sendResults

	err := httpbody.DecodeJSON(body, &results)

	// A body cut off at the limit cannot be read for the per-recipient
	// results.
	if errors.Is(err, httpbody.ErrTooLarge) {
		s.LogAttrs(ctx, slog.LevelWarn, "response too large, so the recipient results were not checked",
			slog.Int(logging.KeyLimit, httpbody.MaxSize))

		return nil
	}

	if err != nil {
		s.LogAttrs(ctx, slog.LevelWarn, "response not parsed, so the recipient results were not checked",
			slog.Any(logging.KeyError, err))

		return nil
	}

	var failed, secrets []string

	for _, result := range results {
		if result.Errors != nil && len(result.Errors.Recipients) > 0 {
			// Most sends reach every recipient, so only a failure reads the credentials.
			if secrets == nil {
				secrets = configredact.Secrets(config)
			}

			for _, failure := range result.Errors.Recipients {
				failed = append(failed, redact.ServerText(failure.describe(), req, secrets...))
			}

			continue
		}

		if result.Timestamp == nil {
			s.Warn(ctx, "response has no timestamp")

			continue
		}

		s.LogAttrs(ctx, slog.LevelDebug, "message sent", slog.Int64(logging.KeyTimestamp, int64(*result.Timestamp)))
	}

	if len(failed) > 0 {
		return fmt.Errorf("%w: %w: %s", ErrSendFailed, ErrRecipientsFailed, strings.Join(failed, ", "))
	}

	return nil
}

// sendRequest executes the HTTP request and processes the response.
//
// Parameters:
//   - req: the HTTP request to execute
//   - config: the per-send configuration, which selects the HTTP client
//
// Returns:
//   - error: if the request fails, returns a non-success status, or reports
//     recipients it could not reach, nil otherwise. A success response that
//     fails to decode or exceeds [httpbody.MaxSize] is logged without
//     checking its recipient results.
func (s *Service) sendRequest(req *http.Request, config *Config) error {
	resp, err := s.sendClient(req.Context(), config).Do(req)
	if err != nil {
		return fmt.Errorf("sending HTTP request: %w", redact.URLError(err))
	}

	resp.Body = httpbody.Limit(resp.Body, resp.ContentLength)
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices {
		return s.handleSendResults(req, resp.Body, config)
	}

	return refusalError(req, resp, config)
}

// sendClient returns the client for a send. A send that skips certificate
// verification uses the insecure default client, and the first such send logs
// the shared warning. An injected client is used unchanged and never warned
// about, because its owner controls its TLS settings.
//
// Parameters:
//   - ctx: the context of the send, passed to its warnings.
//   - config: the config for this send.
//
// Returns:
//   - types.HTTPClient: the client to send through.
func (s *Service) sendClient(ctx context.Context, config *Config) types.HTTPClient {
	if config.SkipTLSVerify {
		return s.client.InsecureClient(func() { s.warnings.Insecure(ctx, s) })
	}

	return s.client.Client()
}

// setAuthentication configures HTTP authentication headers on the request.
// disabletls and skiptlsverify send Bearer or Basic credentials over an
// unverified or cleartext transport. Use those modes only on trusted networks.
//
// Parameters:
//   - req: the HTTP request to modify
//   - config: the service configuration containing credentials
func (s *Service) setAuthentication(req *http.Request, config *Config) {
	if config.Token != "" {
		req.Header.Set("Authorization", "Bearer "+config.Token)
	} else if config.User != "" {
		req.SetBasicAuth(config.User, config.Password)
	}
}

// refusalError returns the error for a reply whose status is not a success.
//
// Parameters:
//   - req: the request, whose credentials are removed from the server's texts.
//   - res: the reply.
//   - config: the config of the send, whose credentials are removed too.
//
// Returns:
//   - error: [ErrSendFailed] with the status. The message, the account and the
//     challenge tokens of the server's error reply follow when it has a message.
//     The read error follows when the reply breaks off.
func refusalError(req *http.Request, res *http.Response, config *Config) error {
	reply, err := httpbody.DecodeErrorReply[sendErrorResponse](res.Body)
	secrets := configredact.Secrets(config)

	message := redact.ServerText(reply.Error, req, secrets...)
	if message == "" {
		return httpbody.RefusalError(ErrSendFailed, res.StatusCode, "", err)
	}

	var details []string
	if account := redact.ServerText(reply.Account, req, secrets...); account != "" {
		details = append(details, "account "+account)
	}

	// The user needs a whole token to lift the rate limit. Each is prepared on its own,
	// because the joined list of a large group would be cut. The server lists an empty
	// one for each recipient without a challenge.
	var tokens []string

	for _, token := range reply.ChallengeTokens {
		if token = redact.ServerText(token, req, secrets...); token != "" {
			tokens = append(tokens, token)
		}
	}

	if len(tokens) > 0 {
		details = append(details, "challenge tokens: "+strings.Join(tokens, ","))
	}

	if len(details) > 0 {
		message += " (" + strings.Join(details, "; ") + ")"
	}

	return httpbody.RefusalError(ErrSendFailed, res.StatusCode, message, nil)
}

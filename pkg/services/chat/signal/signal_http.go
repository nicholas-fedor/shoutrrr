package signal

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/internal/jsonopts"
	"github.com/nicholas-fedor/shoutrrr/internal/logging"
	"github.com/nicholas-fedor/shoutrrr/internal/meta"
	"github.com/nicholas-fedor/shoutrrr/internal/redact"
	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	"github.com/nicholas-fedor/shoutrrr/pkg/util/jsonclient"
)

// Settings for requests to the REST API.
const (
	// batchTimeout is the time each recipient batch of a send is budgeted.
	batchTimeout = 30 * time.Second
	// maxErrorBodySize caps how much of a plain error body goes into an error.
	maxErrorBodySize = 4 * 1024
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
//   - ctx: the context of the send, passed to its log records.
//   - body: the response body, read up to [httpbody.MaxSize]+1 bytes.
//
// Returns:
//   - error: [ErrSendFailed] wrapping [ErrRecipientsFailed] with each failed
//     recipient and its reason, or nil.
func (s *Service) handleSendResults(ctx context.Context, body io.Reader) error {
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

	var failed []string

	for _, result := range results {
		if result.Errors != nil && len(result.Errors.Recipients) > 0 {
			for _, failure := range result.Errors.Recipients {
				failed = append(failed, failure.describe())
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
//   - config: the per-send configuration used to select the HTTP client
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
		return s.handleSendResults(req.Context(), resp.Body)
	}

	body, err := httpbody.Read(resp.Body, httpbody.MaxSize)

	truncated := errors.Is(err, httpbody.ErrTooLarge)
	if err != nil && !truncated {
		return fmt.Errorf("%w: server returned status %d: reading response body: %w", ErrSendFailed, resp.StatusCode, err)
	}

	return formatSendError(resp.StatusCode, body, truncated)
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

// formatSendError builds an error from a non-success API response.
//
// Parameters:
//   - statusCode: the HTTP status code
//   - body: the raw response body
//   - truncated: whether the body was cut at [httpbody.MaxSize] bytes
//
// Returns:
//   - error: ErrSendFailed wrapped with status and API details, or with the
//     trimmed body cut at 4 KiB
func formatSendError(statusCode int, body []byte, truncated bool) error {
	suffix := ""
	if truncated {
		suffix = " [truncated]"
	}

	var apiErr sendErrorResponse
	if err := json.Unmarshal(body, &apiErr, jsonopts.Default); err == nil && apiErr.Error != "" {
		var details []string
		if apiErr.Account != "" {
			details = append(details, "account "+apiErr.Account)
		}

		if len(apiErr.ChallengeTokens) > 0 {
			details = append(details, "challenge tokens: "+strings.Join(apiErr.ChallengeTokens, ","))
		}

		if len(details) > 0 {
			return fmt.Errorf(
				"%w: server returned status %d: %s (%s)%s",
				ErrSendFailed,
				statusCode,
				apiErr.Error,
				strings.Join(details, "; "),
				suffix,
			)
		}

		return fmt.Errorf("%w: server returned status %d: %s%s", ErrSendFailed, statusCode, apiErr.Error, suffix)
	}

	body = bytes.TrimSpace(body)
	if len(body) > maxErrorBodySize {
		body = body[:maxErrorBodySize]
		suffix = " [truncated]"
	}

	if len(body) > 0 {
		return fmt.Errorf(
			"%w: server returned status %d: %s%s",
			ErrSendFailed,
			statusCode,
			body,
			suffix,
		)
	}

	return fmt.Errorf("%w: server returned status %d%s", ErrSendFailed, statusCode, suffix)
}

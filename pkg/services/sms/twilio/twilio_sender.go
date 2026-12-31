package twilio

import (
	"cmp"
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/internal/logging"
	"github.com/nicholas-fedor/shoutrrr/internal/redact"
	"github.com/nicholas-fedor/shoutrrr/internal/redact/configredact"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// HTTPClient defines the interface for making HTTP requests.
//
// Deprecated: The service takes a [types.HTTPClient], which HTTPClient is an
// alias of. Use [types.HTTPClient].
//
//go:fix inline
type HTTPClient = types.HTTPClient

// apiErrorResponse represents an error response from the Twilio REST API.
type apiErrorResponse struct {
	// Message is the Twilio description of the error.
	Message string `json:"message"`
	// Code is the Twilio error code.
	Code int `json:"code"`
	// Status is the HTTP status code of the response.
	Status int `json:"status"`
}

// messageRequest holds the parts of a send's message request that every
// recipient shares.
type messageRequest struct {
	// url is the account's Messages endpoint.
	url string
	// authorization is the value of the Authorization header.
	authorization string
	// form is the URL-encoded form fields without the recipient.
	form string
}

// messageReply holds the part of a created message that a send logs.
type messageReply struct {
	// SID identifies the message in Twilio.
	SID string `json:"sid"`
}

// Settings for requests to the Twilio REST API.
const (
	// apiBaseURL is the accounts endpoint of the API.
	apiBaseURL = "https://api.twilio.com/2010-04-01/Accounts"
	// basicPrefix starts the value of a Basic Authorization header.
	basicPrefix = "Basic "
	// contentType is the content type of the URL-encoded form request body.
	contentType = "application/x-www-form-urlencoded"
	// defaultHTTPTimeout is the time each recipient of a send is budgeted. It
	// is also the timeout of the client [DefaultHTTPClient] returns.
	defaultHTTPTimeout = 10 * time.Second
)

// DefaultHTTPClient returns a new HTTP client with a default timeout.
//
// Returns:
//   - HTTPClient: an [http.Client] with a timeout of [defaultHTTPTimeout].
//
// Deprecated: The service builds its own default client and bounds each send
// by its send budget. Inject an *http.Client with [Service.SetHTTPClient]
// instead.
func DefaultHTTPClient() types.HTTPClient {
	return &http.Client{
		Timeout: defaultHTTPTimeout,
	}
}

// newMessageRequest builds the parts of a send's message request that every
// recipient shares.
//
// The request posts to the account's Messages endpoint with Basic authentication.
// The username is the API key when one is set, and the account SID otherwise.
// The form holds the body and the sender.
//
// Parameters:
//   - config: the configuration for this send.
//   - body: the message body.
//
// Returns:
//   - messageRequest: the shared parts.
func newMessageRequest(config *Config, body string) messageRequest {
	senderKey := "From"
	if config.usesMessagingService() {
		senderKey = "MessagingServiceSid"
	}

	return messageRequest{
		url:           apiBaseURL + "/" + config.AccountSID + "/Messages.json",
		authorization: basicAuthorization(cmp.Or(config.APIKey, config.AccountSID), config.AuthToken),
		form:          "Body=" + url.QueryEscape(body) + "&" + senderKey + "=" + url.QueryEscape(config.FromNumber),
	}
}

// basicAuthorization returns the Authorization header value for HTTP Basic
// authentication, as [http.Request.SetBasicAuth] writes it.
//
// The credentials and their encoding share one buffer, so building the value
// allocates only that buffer and the string.
//
// Parameters:
//   - user: the username.
//   - password: the password.
//
// Returns:
//   - string: "Basic " followed by the standard base64 of user:password.
func basicAuthorization(user, password string) string {
	credentialsLen := len(user) + 1 + len(password)
	valueLen := len(basicPrefix) + base64.StdEncoding.EncodedLen(credentialsLen)

	// The buffer holds the value, then the credentials it encodes.
	buf := make([]byte, valueLen+credentialsLen)
	copy(buf, basicPrefix)

	credentials := buf[valueLen:]
	userLen := copy(credentials, user)
	credentials[userLen] = ':'
	copy(credentials[userLen+1:], password)

	base64.StdEncoding.Encode(buf[len(basicPrefix):valueLen], credentials)

	return string(buf[:valueLen])
}

// sendToRecipient sends an SMS message to a single recipient via the Twilio
// API. A created message is logged at Debug with its SID.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - config: the config of the send.
//   - request: the parts every recipient of the send shares.
//   - toNumber: the recipient phone number.
//
// Returns:
//   - error: the request error, or [ErrSendFailed] for a non-success status.
func (s *Service) sendToRecipient(ctx context.Context, config *Config, request *messageRequest, toNumber string) error {
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		request.url,
		strings.NewReader("To="+url.QueryEscape(toNumber)+"&"+request.form),
	)
	if err != nil {
		return fmt.Errorf("creating request: %w", redact.URLError(err))
	}

	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Authorization", request.authorization)

	res, err := s.client.Prefer(s.HTTPClient).Do(req)
	if err != nil {
		return fmt.Errorf("sending request to Twilio API: %w", redact.URLError(err))
	}

	res.Body = httpbody.Limit(res.Body, res.ContentLength)
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
		return parseAPIError(req, res, config)
	}

	// The reply only feeds a Debug record, so without Debug it is not decoded.
	if !s.Slog().Enabled(ctx, slog.LevelDebug) {
		return nil
	}

	// Twilio created the message, so a reply that cannot be read is only
	// logged.
	var reply messageReply
	if err := httpbody.DecodeJSON(res.Body, &reply); err != nil {
		s.LogAttrs(ctx, slog.LevelDebug, "message created, reply not read", slog.Any(logging.KeyError, err))

		return nil
	}

	s.LogAttrs(ctx, slog.LevelDebug, "message created", slog.String(logging.KeyMessageID, redact.ServerText(reply.SID, req, configredact.Secrets(config)...)))

	return nil
}

// parseAPIError reads the Twilio API error response body and returns a descriptive error.
//
// Parameters:
//   - req: the request, whose credentials are removed from Twilio's message.
//   - res: the error response.
//   - config: the config of the send, whose credentials are removed too.
//
// Returns:
//   - error: [ErrSendFailed] with the status, and with the Twilio message and
//     code when the body holds them. It also wraps the read error of a body
//     that breaks off or is oversized.
func parseAPIError(req *http.Request, res *http.Response, config *Config) error {
	apiErr, err := httpbody.DecodeErrorReply[apiErrorResponse](res.Body)

	reason := redact.ServerText(apiErr.Message, req, configredact.Secrets(config)...)
	if reason != "" {
		reason += fmt.Sprintf(" (code %d)", apiErr.Code)
	}

	return httpbody.RefusalError(ErrSendFailed, res.StatusCode, reason, err)
}

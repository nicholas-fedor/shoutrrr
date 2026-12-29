package matrix

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/internal/httpclient"
	"github.com/nicholas-fedor/shoutrrr/internal/jsonopts"
	"github.com/nicholas-fedor/shoutrrr/internal/logging"
	"github.com/nicholas-fedor/shoutrrr/internal/redact"
	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/standard"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// HTTPClient defines the interface for HTTP operations.
//
// Deprecated: The service takes a [types.HTTPClient], which has the same
// method. Use [types.HTTPClient].
type HTTPClient interface {
	// Do sends req and returns its response.
	Do(req *http.Request) (*http.Response, error)
}

// client manages interactions with the Matrix API.
type client struct {
	// logger is the service's logger, which receives the client's progress
	// records. A logger that the service is given later reaches the client
	// through it.
	logger *standard.Logger
	// httpClient sends the API requests.
	httpClient types.HTTPClient
	// accessToken authenticates the requests after login, or is empty before.
	accessToken string
	// authorization is the Authorization header value for authorizedToken,
	// kept so each request does not build it again.
	authorization string
	// authorizedToken is the access token authorization was built from.
	authorizedToken string
	// renewal, when set, logs the client in again after the homeserver
	// rejects its token.
	//
	// The client clears it before it logs in, so the login's own requests
	// never start another. It is set again only when the login failed because
	// its context ended, and the next request then logs in before it is sent.
	// So a send logs in again once, or once more for each later room after a
	// room's time ran out.
	renewal loginRenewal
	// loginErr, when set, is the error of a renewal that failed for another
	// reason than its context ending.
	//
	// Every later request of the send returns it without being sent.
	loginErr error
	// baseURL is the homeserver's base URL, its scheme and host, which every
	// request path follows.
	baseURL string
	// host is the homeserver host, with an optional port.
	host string
}

// loginRenewal is the login a send's client runs again after the homeserver
// rejects its token.
//
// The service holds the login gate and the stored token, so the renewal goes
// through it.
type loginRenewal struct {
	// service runs the login, or is nil when the client cannot log in again,
	// as with an access token from the URL.
	service *Service
	// account is the account the send logs in to.
	account loginKey
	// rejected, when set, is the token the homeserver rejected, which a login
	// cut short by its context has not replaced yet.
	rejected string
}

// DefaultHTTPClient is an HTTP client whose requests time out after
// [defaultHTTPTimeout]. The zero value is ready to use.
//
// Deprecated: The service builds its own default client and redacts the
// errors of every client. Inject an *http.Client with [Service.SetHTTPClient]
// instead.
type DefaultHTTPClient struct {
	// client sends the requests, or is nil to send through a new client with
	// [defaultHTTPTimeout] as its timeout.
	client *http.Client
}

// Client settings, protocol values, and ID generation parameters.
const (
	// schemeHTTPS is the URL scheme for HTTPS.
	schemeHTTPS = "https"

	// schemeHTTP is the URL scheme for HTTP.
	schemeHTTP = "http"

	// minSliceLength is the minimum length for slice operations.
	minSliceLength = 1

	// defaultHTTPTimeout is the part of the send budget for each request, and
	// the timeout of [DefaultHTTPClient].
	defaultHTTPTimeout = 10 * time.Second

	// maxRateLimitRetries is how many times a rate-limited request is sent
	// again. It bounds the retries of a homeserver that keeps asking for
	// short waits.
	maxRateLimitRetries = 3
	// noRetry is the negative wait that marks a response that may not be
	// retried.
	noRetry time.Duration = -1

	// transactionIDRandLen is the length of random bytes in transaction ID.
	transactionIDRandLen = 8
	// decimalBase is the base of the transaction ID's time.
	decimalBase = 10
	// requestPathCap is the room path length a request path is built in
	// without growing, which fits a room ID or alias and a transaction ID.
	requestPathCap = 128

	// authorizationHeader is the HTTP header name for Bearer token authentication.
	authorizationHeader = "Authorization"

	// bearerPrefix is the prefix for Bearer token authentication.
	bearerPrefix = "Bearer "

	// deviceIDLength is the length of the generated device ID.
	// The Matrix spec recommends 10 characters for sufficient uniqueness.
	deviceIDLength = 10

	// deviceIDPrefix is the prefix for generated device IDs.
	// This aids identification in Matrix admin interfaces.
	deviceIDPrefix = "SH"

	// deviceIDHashBytes is the number of hash bytes used for device ID generation.
	// 8 bytes from SHA-256 provides enough characters for the suffix.
	deviceIDHashBytes = 8

	// opaqueIDCharset is the character set allowed by the Matrix Opaque Identifier Grammar.
	// Reference: https://spec.matrix.org/v1.18/appendices/#opaque-identifiers
	opaqueIDCharset = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	// opaqueIDCharsetLen is the number of characters in opaqueIDCharset.
	opaqueIDCharsetLen = byte(len(opaqueIDCharset))
)

// emptyJSONObject is the request body of a room join, which takes no fields. A
// request only reads its body, so concurrent joins share it.
var emptyJSONObject = []byte(`{}`)

// Do performs the HTTP request.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: the response.
//   - error: the client's error, with its URL redacted.
func (c *DefaultHTTPClient) Do(req *http.Request) (*http.Response, error) {
	client := &http.Client{Timeout: defaultHTTPTimeout}
	if c != nil && c.client != nil {
		client = c.client
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("performing HTTP request: %w", redact.URLError(err))
	}

	return resp, nil
}

// apiDo sends a request to the Matrix API and decodes its JSON response.
//
// A rate-limited request is sent again, up to three times, after the wait the
// homeserver asks for, when that wait fits before ctx's deadline. A request
// whose access token the homeserver rejects as unknown is sent again once
// with a new token, when the client can log in again. After that login fails,
// the client's requests fail with its error without being sent.
//
// Parameters:
//   - ctx: cancellation and deadline for the request and the waits.
//   - method: the HTTP method.
//   - path: the escaped API path, which the request uses as written.
//   - body: the encoded JSON request body, sent byte for byte, or nil to
//     send no body.
//   - response: the value the JSON response is decoded into, or nil when the
//     caller does not need the reply. The request then succeeds even when a
//     success reply breaks off or is oversized.
//   - secrets: the credentials in the body, which are removed from the text of
//     the homeserver's error.
//
// Returns:
//   - error: [ErrUnexpectedStatus] for a status outside 200 to 299, which also
//     wraps the Matrix API error or the read error of the body. When ctx ends
//     during a rate limit's wait, that error is joined with ctx's error.
//     Otherwise it is the error of logging in again (returned by later requests
//     too, unless ctx ended the login), or the request or decoding error.
//     Reading stops at [httpbody.MaxSize]. A status outside 200 to 299 is
//     reported from the bytes read, and an oversized success body that the
//     caller needs wraps [httpbody.ErrTooLarge].
func (c *client) apiDo(
	ctx context.Context,
	method, path string,
	body []byte,
	response any,
	secrets ...string,
) error {
	if c.loginErr != nil {
		return c.loginErr
	}

	if c.renewal.rejected != "" {
		if err := c.renew(ctx, c.renewal.rejected); err != nil {
			return err
		}
	}

	retryAfter, err := c.send(ctx, method, path, body, response, secrets...)

	for retries := 0; ; {
		if c.renewal.service != nil && hasErrorCode(err, errCodeUnknownToken) {
			if err := c.renew(ctx, c.accessToken); err != nil {
				return err
			}

			retryAfter, err = c.send(ctx, method, path, body, response, secrets...)

			continue
		}

		if retries == maxRateLimitRetries || !retryFits(ctx, retryAfter) {
			return err
		}

		retries++

		c.logger.LogAttrs(ctx, slog.LevelDebug, "rate limited, waiting to retry", slog.Duration(logging.KeyWait, retryAfter))

		timer := time.NewTimer(retryAfter)

		select {
		case <-ctx.Done():
			timer.Stop()

			return fmt.Errorf("waiting to retry %s request after %w: %w", method, err, ctx.Err())
		case <-timer.C:
		}

		retryAfter, err = c.send(ctx, method, path, body, response, secrets...)
	}
}

// getJoinedRooms retrieves the list of rooms the client has joined.
//
// Parameters:
//   - ctx: bounds the request.
//
// Returns:
//   - []string: the IDs of the joined rooms.
//   - error: the request error or the API's error.
func (c *client) getJoinedRooms(ctx context.Context) ([]string, error) {
	response := apiResJoinedRooms{}

	err := c.apiDo(ctx, http.MethodGet, apiJoinedRooms, nil, &response)
	if err != nil {
		return []string{}, err
	}

	return response.Rooms, nil
}

// joinRoom joins a specified room and returns its ID. The room travels
// escaped as one path segment, so a character such as / stays in the room.
//
// Parameters:
//   - ctx: bounds the request.
//   - room: the room alias or ID.
//
// Returns:
//   - string: the room ID.
//   - error: the request error, the API's error, or [ErrInvalidRoomID] for a
//     reply whose room ID lacks the ! sigil.
func (c *client) joinRoom(ctx context.Context, room string) (string, error) {
	resRoom := apiResRoom{}

	path := appendRoomSegment(append(make([]byte, 0, requestPathCap), apiRoomJoin...), room)

	err := c.apiDo(ctx, http.MethodPost, string(path), emptyJSONObject, &resRoom)
	if err != nil {
		return "", err
	}

	if !strings.HasPrefix(resRoom.RoomID, roomIDSigil) {
		return "", ErrInvalidRoomID
	}

	return resRoom.RoomID, nil
}

// login authenticates the client using a username and password.
//
// It asks the homeserver for its login flows and uses the password flow. The
// login endpoint takes no access token, so the client drops its token first,
// and a failed login leaves it without one.
//
// Parameters:
//   - ctx: bounds the requests.
//   - user: the user name or full Matrix ID.
//   - password: the password.
//
// Returns:
//   - error: the error of the flows request or the password login, or
//     [ErrUnsupportedLoginFlows] when the homeserver offers no password flow
//     or does not support the login flows request.
func (c *client) login(ctx context.Context, user, password string) error {
	c.accessToken = ""

	resLogin := apiResLoginFlows{}
	if err := c.apiDo(ctx, http.MethodGet, apiLogin, nil, &resLogin); err != nil {
		// A homeserver without the legacy login API answers M_UNRECOGNIZED,
		// but so does a server that is not a homeserver's client API, such as
		// its federation port. Only a homeserver answers the versions lookup.
		var resVersions apiResVersions
		if hasErrorCode(err, errCodeUnrecognized) &&
			c.apiDo(ctx, http.MethodGet, apiVersions, nil, &resVersions) == nil &&
			len(resVersions.Versions) > 0 {
			return fmt.Errorf("%w: %w", ErrUnsupportedLoginFlows, err)
		}

		return fmt.Errorf("failed to get login flows: %w", err)
	}

	if slices.ContainsFunc(resLogin.Flows, func(offered flow) bool { return offered.Type == flowLoginPassword }) {
		return c.loginPassword(ctx, user, password)
	}

	flows := make([]string, 0, len(resLogin.Flows))
	for _, offered := range resLogin.Flows {
		flows = append(flows, string(offered.Type))
	}

	return fmt.Errorf(
		"%w: its login flows are %s",
		ErrUnsupportedLoginFlows,
		cmp.Or(strings.Join(flows, ", "), "none"),
	)
}

// loginPassword performs a password-based login to the Matrix server.
//
// Parameters:
//   - ctx: bounds the request.
//   - user: the user name or full Matrix ID.
//   - password: the password.
//
// Returns:
//   - error: the request or API error, or [ErrLoginReplyWithoutToken] for a
//     reply without a token.
func (c *client) loginPassword(ctx context.Context, user, password string) error {
	response := apiResLogin{}

	body, err := json.Marshal(&apiReqLogin{
		Type:       flowLoginPassword,
		Password:   password,
		Identifier: identifier{Type: idTypeUser, User: user},
		DeviceID:   generateDeviceID(user, c.host),
	}, jsonopts.Default)
	if err != nil {
		return fmt.Errorf("encoding login request: %w", err)
	}

	if err := c.apiDo(ctx, http.MethodPost, apiLogin, body, &response, password); err != nil {
		return fmt.Errorf("failed to log in: %w", err)
	}

	// A reply without a token is not stored, so the next send logs in again
	// instead of sending without authentication.
	if response.AccessToken == "" {
		return ErrLoginReplyWithoutToken
	}

	c.accessToken = response.AccessToken

	// The access token is a credential, so the record leaves it out. The rest of the
	// reply can repeat the password, the only credential of the request. It is
	// prepared only for a logger that records it.
	if c.logger.Slog().Enabled(ctx, slog.LevelDebug) {
		c.logger.LogAttrs(ctx, slog.LevelDebug, "logged in",
			slog.String(logging.KeyHomeserver, redact.ServerText(response.HomeServer, nil, password)),
			slog.String(logging.KeyDevice, redact.ServerText(response.DeviceID, nil, password)))
	}

	return nil
}

// renew logs the client in again in place of a token the homeserver rejected.
//
// The renewal is cleared while the login runs, so the login's requests never
// start another. A login that ctx cut short leaves the renewal pending for the
// next request, since such a failure says nothing about the homeserver. Any
// other failure is kept, and every later request returns it without being
// sent.
//
// Parameters:
//   - ctx: cancellation for waiting on and running the login.
//   - rejected: the token the homeserver rejected.
//
// Returns:
//   - error: the login failure, or nil when the client holds a new token.
func (c *client) renew(ctx context.Context, rejected string) error {
	renewal := c.renewal
	c.renewal = loginRenewal{service: nil, account: loginKey{host: "", user: "", password: ""}, rejected: ""}

	c.logger.Debug(ctx, "access token rejected, logging in again")

	err := renewal.service.logIn(ctx, c, renewal.account, rejected)
	if err == nil {
		return nil
	}

	err = fmt.Errorf("access token rejected: %w", err)

	if ctx.Err() != nil {
		renewal.rejected = rejected
		c.renewal = renewal
	} else {
		c.loginErr = err
	}

	return err
}

// send makes one request to the Matrix API and decodes its JSON response.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - method: the HTTP method.
//   - path: the escaped API path, which the request uses as written.
//   - body: the JSON request body, or nil to send none.
//   - response: the value the JSON response is decoded into, or nil when the
//     caller does not need the reply. The request then succeeds even when a
//     success reply breaks off or is oversized.
//   - secrets: the credentials in the body, which are removed from the text of
//     the homeserver's error.
//
// Returns:
//   - time.Duration: for a rate-limited request, the wait the homeserver
//     asks for, from the Retry-After header or else retry_after_ms. It is
//     negative for any other request, and for a 429 that gives no wait.
//   - error: for a status outside 200 to 299, [ErrUnexpectedStatus] with the
//     status. It also wraps the Matrix API error decoded from the first
//     [httpbody.MaxSize] bytes of the body, or the read error of a body that
//     breaks off. Otherwise it is the request or decoding error, which wraps
//     [httpbody.ErrTooLarge] for a 2xx body that the caller needs and that is
//     larger than [httpbody.MaxSize].
func (c *client) send(
	ctx context.Context,
	method, path string,
	body []byte,
	response any,
	secrets ...string,
) (time.Duration, error) {
	var reader io.Reader = http.NoBody
	if body != nil {
		reader = bytes.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL, reader)
	if err != nil {
		return noRetry, fmt.Errorf("creating %s request: %w", method, redact.URLError(err))
	}

	// The path is set on the parsed base URL, which spares parsing the whole
	// request URL. RawPath keeps the escapes, such as a / in a room.
	if req.URL.Path, err = url.PathUnescape(path); err != nil {
		return noRetry, fmt.Errorf("creating %s request: %w", method, err)
	}

	req.URL.RawPath = path

	if body != nil {
		req.Header.Set("Content-Type", contentType)
	}

	c.setAuthorizationHeader(req)

	res, err := c.httpClient.Do(req)
	if err != nil {
		return noRetry, fmt.Errorf("executing %s request: %w", method, redact.URLError(err))
	}

	res.Body = httpbody.Limit(res.Body, res.ContentLength)
	defer func() { _ = res.Body.Close() }()

	// A status outside 2xx, a redirect the HTTP client did not follow
	// included, is reported from the first bytes of an oversized body.
	accepted := res.StatusCode >= http.StatusOK && res.StatusCode < http.StatusMultipleChoices
	if !accepted {
		resBody, readErr := httpbody.Read(res.Body)

		// Only a body that decodes whole gives a wait, because a wait at the end
		// of a cut body can have lost digits. The Retry-After header counts
		// whatever the body is. A proxy in front of the homeserver can answer a
		// 429 with a body that is not a Matrix error.
		if readErr != nil && !errors.Is(readErr, httpbody.ErrTooLarge) {
			return retryWait(res, &apiResError{}), fmt.Errorf("%w: %v: reading %s response body: %w", ErrUnexpectedStatus, redact.Status(res.StatusCode), method, readErr)
		}

		resError := &apiResError{}
		if err := json.Unmarshal(resBody, resError, jsonopts.Default); err != nil {
			// The decoder quotes member names of the body, which can repeat a
			// credential of the request.
			return retryWait(res, &apiResError{}), fmt.Errorf(
				"%w: %v (unmarshal error: %w)",
				ErrUnexpectedStatus,
				redact.Status(res.StatusCode),
				redact.ReadError(err),
			)
		}

		wait := retryWait(res, resError)

		// Every Matrix error names its code, so a body without one, such as
		// the reply a redirect carries, is not the homeserver's error.
		if resError.Code == "" {
			return wait, fmt.Errorf("%w: %v", ErrUnexpectedStatus, redact.Status(res.StatusCode))
		}

		resError.ShownCode = redact.ServerText(resError.Code, req, secrets...)
		resError.Message = redact.ServerText(resError.Message, req, secrets...)

		return wait, fmt.Errorf("%w: %s: %w", ErrUnexpectedStatus, redact.Status(res.StatusCode), resError)
	}

	// A reply the caller does not need is decoded only to reject one that is
	// not JSON, such as a page from an intermediate server. Whether it may break
	// off or be oversized is decided here, for this one reply. The code that
	// sends a message could not tell it from the unreadable reply of a new
	// login, which leaves the message unsent.
	target := response
	if target == nil {
		target = &struct{}{}
	}

	err = httpbody.DecodeJSON(res.Body, target)
	if err != nil && (response != nil || !errors.Is(err, httpbody.ErrReadFailed)) {
		return noRetry, fmt.Errorf("decoding %s response: %w", method, err)
	}

	return noRetry, nil
}

// sendMessage sends a message to the specified rooms or all joined rooms if none are specified.
//
// Parameters:
//   - ctx: bounds the requests.
//   - content: the content of the message event.
//   - rooms: the room aliases or IDs, or none for all joined rooms.
//
// Returns:
//   - error: the errors of the rooms the message could not reach and ctx's
//     error when it ended the send, joined. A failed lookup of the joined rooms
//     returns its own error. An account in no room returns [ErrNoJoinedRooms].
func (c *client) sendMessage(ctx context.Context, content apiReqSend, rooms []string) error {
	// Every room gets the same event, so it is encoded once.
	event := content.encode()

	if len(rooms) >= minSliceLength {
		return c.sendToExplicitRooms(ctx, rooms, event)
	}

	return c.sendToJoinedRooms(ctx, event)
}

// sendMessageToRoom sends a message to a specific room using PUT method with transaction ID.
// The room ID travels escaped as one path segment. A success reply that breaks
// off counts as sent, because the homeserver reports every failure with an
// error status.
//
// Parameters:
//   - ctx: bounds the request.
//   - event: the encoded message event.
//   - roomID: the room ID.
//
// Returns:
//   - error: [ErrInvalidRoomID] for a room ID without the ! sigil, or the
//     request error or the API's error.
func (c *client) sendMessageToRoom(ctx context.Context, event []byte, roomID string) error {
	if !strings.HasPrefix(roomID, roomIDSigil) {
		return ErrInvalidRoomID
	}

	path := append(make([]byte, 0, requestPathCap), apiRooms...)
	path = appendRoomSegment(path, roomID)
	path = append(path, apiSendMessage...)
	path = appendTransactionID(path)

	// The reply holds the sent event's ID, which the send does not need. An
	// error for a message the homeserver has would post it twice, because a
	// caller that retries sends it with a new transaction ID.
	return c.apiDo(ctx, http.MethodPut, string(path), event, nil)
}

// sendToExplicitRooms sends a message to explicitly specified rooms, and keeps
// sending after a room fails. Once ctx ends, it sends to no more rooms.
//
// Each room, an alias or a room ID, is joined first, which accepts an invite
// to it and gives its room ID. A join of a room the account has already joined
// changes nothing.
//
// Parameters:
//   - ctx: bounds the requests.
//   - rooms: the room aliases or IDs.
//   - event: the encoded message event.
//
// Returns:
//   - error: the errors of the rooms that are empty or that the message could
//     not reach, and ctx's error when it ended the send, joined.
func (c *client) sendToExplicitRooms(ctx context.Context, rooms []string, event []byte) error {
	return httpclient.SendItems(
		ctx,
		rooms,
		roomBudget,
		func(ctx context.Context, room string) error {
			if room == "" {
				return ErrEmptyRoom
			}

			// Rooms identify the recipients, so the records leave them out.
			c.logger.Debug(ctx, "sending message")

			roomID, err := c.joinRoom(ctx, room)
			if err != nil {
				return fmt.Errorf("error joining room %v: %w", room, err)
			}

			if room != roomID {
				c.logger.Debug(ctx, "room alias resolved")
			}

			if err := c.sendMessageToRoom(ctx, event, roomID); err != nil {
				return fmt.Errorf("failed to send message to room '%v': %w", roomID, err)
			}

			return nil
		},
	)
}

// sendToJoinedRooms sends a message to all joined rooms, and keeps sending
// after a room fails. Once ctx ends, it sends to no more rooms.
//
// Parameters:
//   - ctx: bounds the requests.
//   - event: the encoded message event.
//
// Returns:
//   - error: the errors of the rooms the message could not reach and ctx's
//     error when it ended the send, joined. A failed lookup of the joined rooms
//     returns its own error. An account in no room returns [ErrNoJoinedRooms].
func (c *client) sendToJoinedRooms(ctx context.Context, event []byte) error {
	joinedRooms, err := c.getJoinedRooms(ctx)
	if err != nil {
		return fmt.Errorf("failed to get joined rooms: %w", err)
	}

	if len(joinedRooms) == 0 {
		return ErrNoJoinedRooms
	}

	return httpclient.SendItems(ctx, joinedRooms, httpclient.PerItem(defaultHTTPTimeout),
		func(ctx context.Context, roomID string) error {
			// Rooms identify the recipients, so the record leaves them out.
			c.logger.Debug(ctx, "sending message")

			if err := c.sendMessageToRoom(ctx, event, roomID); err != nil {
				return fmt.Errorf("failed to send message to room '%v': %w", roomID, err)
			}

			return nil
		})
}

// setAuthorizationHeader sets the Authorization header with Bearer token if access token is available.
//
// Parameters:
//   - req: the request.
func (c *client) setAuthorizationHeader(req *http.Request) {
	if c.accessToken == "" {
		return
	}

	if c.authorizedToken != c.accessToken {
		c.authorization = bearerPrefix + c.accessToken
		c.authorizedToken = c.accessToken
	}

	req.Header.Set(authorizationHeader, c.authorization)
}

// appendTransactionID appends a unique transaction ID to dst. The ID is the
// time in nanoseconds and random bytes in hex, joined by a dash.
//
// Parameters:
//   - dst: the buffer to append to.
//
// Returns:
//   - []byte: dst with the transaction ID appended.
func appendTransactionID(dst []byte) []byte {
	now := time.Now().UnixNano()

	var randBytes [transactionIDRandLen]byte

	// Read never returns an error, and it always fills the buffer.
	_, _ = rand.Read(randBytes[:])

	dst = strconv.AppendInt(dst, now, decimalBase)
	dst = append(dst, '-')

	return hex.AppendEncode(dst, randBytes[:])
}

// appendRoomSegment appends room to dst as one escaped path segment.
//
// A path segment holds the ! sigil of a room ID as is, so only the rest of the
// ID is escaped. An alias is escaped whole, so its # does not start a fragment.
//
// Parameters:
//   - dst: the buffer to append to.
//   - room: the room ID or alias.
//
// Returns:
//   - []byte: dst with the room appended.
func appendRoomSegment(dst []byte, room string) []byte {
	if rest, ok := strings.CutPrefix(room, roomIDSigil); ok {
		dst = append(dst, roomIDSigil...)
		room = rest
	}

	return append(dst, url.PathEscape(room)...)
}

// generateDeviceID generates a deterministic device ID based on the user and
// host. This ensures the same logical client reuses the same device across
// restarts, preventing device accumulation on the Matrix server.
//
// The device ID follows the Matrix spec's Opaque Identifier Grammar:
// characters from [0-9], [A-Z], [a-z], "-", ".", "_", and "~".
// The format is "SH" + 8 characters derived from SHA-256(user:host),
// totaling 10 characters as recommended by the Matrix spec.
//
// The host is normalized to exclude default ports (443 for HTTPS, 80 for HTTP)
// to prevent device churn when ports are omitted or explicitly included.
//
// Parameters:
//   - user: the user name or full Matrix ID.
//   - host: the homeserver host, with an optional port.
//
// Returns:
//   - string: the device ID.
func generateDeviceID(user, host string) string {
	// Normalize host by removing default ports to prevent device churn.
	// url.Host may include a port (e.g., "matrix.example.com:443"), but we want
	// consistent device IDs regardless of whether the default port is explicit.
	normalizedHost := normalizeHostForDeviceID(host)

	// Create a deterministic hash from user and host.
	// Using user + ":" + host ensures different users on the same host
	// get different device IDs, and the same user on different hosts
	// also gets different device IDs.
	hash := sha256.Sum256([]byte(user + ":" + normalizedHost))

	// Encode hash bytes to a device ID using the Opaque Identifier Grammar.
	// We use base32-like encoding with the allowed character set.
	// The hash provides sufficient entropy for uniqueness per user+host.
	deviceID := deviceIDPrefix
	for i := 0; i < deviceIDHashBytes && len(deviceID) < deviceIDLength; i++ {
		// Map each byte to a character in the allowed set.
		// Using modulo with a character set size ensures we stay within bounds.
		deviceID += string(opaqueIDCharset[hash[i]%opaqueIDCharsetLen])
	}

	return deviceID
}

// normalizeHostForDeviceID normalizes a host string by removing default ports.
//
// This prevents device churn when the port is omitted or explicitly included
// in the URL, as in matrix.example.com:443 and matrix.example.com. An IPv6
// host keeps its brackets either way, so [2001:db8::1]:443 and [2001:db8::1]
// give the same host.
//
// Parameters:
//   - host: the host, with an optional port.
//
// Returns:
//   - string: the host without a default port, or the host as given when it
//     does not split.
func normalizeHostForDeviceID(host string) string {
	hostname, port, err := serviceurl.SplitHost(&url.URL{Host: host})
	if err != nil {
		return host
	}

	// Port 443 is the default for HTTPS and 80 for HTTP. Both are dropped
	// whatever the scheme, so existing device IDs stay the same.
	if port == "443" || port == "80" {
		port = ""
	}

	return serviceurl.JoinHost(hostname, port)
}

// retryFits reports whether a retry may follow a wait. It may when the
// homeserver asked for a wait and the wait ends before ctx's deadline. A room
// request's deadline is the room's share of the send's budget, so its wait
// cannot take time from later rooms. A wait spends the time of every request
// that shares ctx, such as the message after a room join, or the rooms after
// a login.
//
// Parameters:
//   - ctx: the context of the request, whose deadline bounds the wait.
//   - wait: the wait the homeserver asks for, or a negative wait for none.
//
// Returns:
//   - bool: true when the retry may follow the wait.
func retryFits(ctx context.Context, wait time.Duration) bool {
	if wait < 0 {
		return false
	}

	deadline, hasDeadline := ctx.Deadline()

	return !hasDeadline || wait < time.Until(deadline)
}

// retryWait returns the wait that a rate-limited response asks for. The
// Retry-After header comes first, in seconds or as an HTTP date, as the spec
// prefers it. The deprecated retry_after_ms of the error body is the
// fallback, and a value too long for a [time.Duration] becomes the longest
// wait.
//
// Parameters:
//   - res: the response, of which only the status and headers are read.
//   - resError: the decoded error body.
//
// Returns:
//   - time.Duration: the wait, zero or more. It is negative for any status but
//     429, and when neither gives one.
func retryWait(res *http.Response, resError *apiResError) time.Duration {
	if res.StatusCode != http.StatusTooManyRequests {
		return noRetry
	}

	if wait, ok := httpclient.RetryAfter(res.Header); ok {
		return wait
	}

	if resError.RetryAfterMS > 0 {
		wait, _ := httpclient.Duration(float64(resError.RetryAfterMS), time.Millisecond)

		return wait
	}

	return noRetry
}

// newClient creates a Matrix API client for one send.
//
// Parameters:
//   - host: the homeserver host, with an optional port.
//   - scheme: the URL scheme of the requests, http or https.
//   - httpClient: the HTTP client that sends the requests.
//   - logger: the service's logger, which receives the client's progress
//     records. Nil discards them.
//
// Returns:
//   - *client: the client, without an access token.
//
//nolint:exhaustruct_v5 // The access token is set after the client is created.
func newClient(host, scheme string, httpClient types.HTTPClient, logger *standard.Logger) *client {
	if logger == nil {
		logger = &standard.Logger{}
	}

	return &client{
		logger:     logger,
		httpClient: httpClient,
		baseURL:    (&url.URL{Scheme: scheme, Host: host}).String(),
		host:       host,
	}
}

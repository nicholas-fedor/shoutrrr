package discord

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"mime/multipart"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/internal/httpclient"
	"github.com/nicholas-fedor/shoutrrr/internal/jsonopts"
	"github.com/nicholas-fedor/shoutrrr/internal/meta"
	"github.com/nicholas-fedor/shoutrrr/internal/redact"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// HTTPClient defines the interface for HTTP operations.
//
// Deprecated: The service takes a [types.HTTPClient], which HTTPClient is an
// alias of. Use [types.HTTPClient].
//
//go:fix inline
type HTTPClient = types.HTTPClient

// Sleeper defines the interface for sleep operations.
type Sleeper interface {
	// Sleep waits for d.
	//
	// Parameters:
	//   - d: how long to wait.
	Sleep(d time.Duration)
}

// RealSleeper is the default implementation using time.Sleep.
type RealSleeper struct{}

// DefaultHTTPClient is an HTTP client that sends through an [http.Client]
// with a timeout. The zero value is ready to use.
//
// Deprecated: The service builds its own default client and bounds each send
// by its send budget. Inject an *http.Client with [Service.SetHTTPClient]
// instead.
type DefaultHTTPClient struct {
	// client sends the requests, with [defaultHTTPTimeout] as its timeout, or
	// is nil to send through a new client with that timeout.
	client *http.Client
}

// errorBody is the JSON body of a Discord error response, such as
// {"message": "Unknown Webhook", "code": 10015}.
type errorBody struct {
	// RetryAfter is the wait in seconds before the next request, which a 429
	// response gives with a fraction. It is nil when the body has no
	// retry_after or holds null.
	RetryAfter *float64 `json:"retry_after"`
	// Code is Discord's JSON error code, or nil when the body has none.
	Code *int `json:"code"`
	// Message describes the error, or is empty when the body has none.
	Message string `json:"message"`
	// Errors is the object that names each invalid field of a 50035 Invalid
	// Form Body response, kept as raw JSON so a malformed one cannot fail the
	// decoding of the other fields. It is nil when the body has none.
	Errors jsontext.Value `json:"errors"`
}

// errorReply is what reading the body of an error response gave.
type errorReply struct {
	// readErr is the error of a read that failed, or nil.
	readErr error
	// body is the decoded body. It is the zero value for one that breaks off or
	// is not Discord's error JSON.
	body errorBody
}

// createdMessage is the part of the message that Discord returns with
// wait=true that a send reads.
type createdMessage struct {
	// ChannelID is the channel the message was sent in. For the message that
	// created a thread in a forum or media channel, it is that thread.
	ChannelID string `json:"channel_id"`
}

// fieldError is one entry of an _errors list in a Discord error response,
// such as {"code": "BASE_TYPE_MAX_LENGTH", "message": "Must be 4096 or fewer
// in length."}. Its message is left out, since it can quote the request.
type fieldError struct {
	// Code names the error, such as BASE_TYPE_REQUIRED.
	Code string `json:"code"`
}

// HTTP settings for requests to Discord.
const (
	// defaultHTTPTimeout is the timeout of [DefaultHTTPClient].
	defaultHTTPTimeout = 30 * time.Second

	// errorBodyTimeout is the longest that a send waits for a body that only adds
	// detail to its error. A server that stalls while sending it must not use up
	// the send's time.
	errorBodyTimeout = 5 * time.Second
	// errorBodyShare divides the time left before the send's deadline. A send
	// waits for a body that only adds detail for one such part at most.
	errorBodyShare = 2
	// closeTimeout is the longest that a retry waits for the body of the response
	// before it to be closed.
	closeTimeout = 50 * time.Millisecond
	// serverErrorStatusCode is the HTTP status code for server errors (5xx).
	serverErrorStatusCode = 500
	// maxFieldErrors is the most invalid fields an error names.
	maxFieldErrors = 5
	// fieldErrorsKey is the key of the list of errors at each level of a
	// Discord errors object.
	fieldErrorsKey = "_errors"

	// filePartOverhead is the room a multipart form sets aside for the
	// boundary and headers of each file part, beside its name and data. What
	// the headers leave unused holds the form's closing boundary.
	filePartOverhead = 256
)

// Retry limits and backoff for sends.
const (
	// maxRetries is the most retries after the first attempt for a send that
	// gets a rate limit or server error response.
	maxRetries = 5
	// baseBackoff is the wait before the first retry.
	baseBackoff = time.Second
	// maxBackoff caps the wait between retries.
	maxBackoff = 64 * time.Second
	// maxRetryTimeout limits how long a send keeps retrying. It is checked
	// before and after each wait for a rate limit or server error. It does not
	// cut short a request in flight or the transport retries within an attempt.
	maxRetryTimeout = 5 * time.Minute
	// backoffBase is the factor by which the wait grows with each retry.
	backoffBase = 2
)

// Sleep waits for d with [time.Sleep].
//
// Parameters:
//   - d: how long to wait.
func (RealSleeper) Sleep(d time.Duration) {
	time.Sleep(d)
}

// SleepContext waits for d or until ctx is done, whichever comes first.
//
// Parameters:
//   - ctx: ends the wait early when it is done.
//   - d: how long to wait.
//
// Returns:
//   - error: the context's error when it ends the wait, or nil after waiting d.
func (RealSleeper) SleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return fmt.Errorf("waiting: %w", ctx.Err())
	case <-timer.C:
		return nil
	}
}

// NewDefaultHTTPClient creates a new default HTTP client with a reasonable timeout.
//
// Returns:
//   - *DefaultHTTPClient: a client with [defaultHTTPTimeout] as its timeout.
//
// Deprecated: The service builds its own default client and bounds each send
// by its send budget. Inject an *http.Client with [Service.SetHTTPClient]
// instead.
func NewDefaultHTTPClient() *DefaultHTTPClient {
	return &DefaultHTTPClient{
		client: &http.Client{
			Timeout: defaultHTTPTimeout, // Default timeout for Discord requests
		},
	}
}

// Do performs the HTTP request.
//
// Parameters:
//   - req: the request to send.
//
// Returns:
//   - *http.Response: the response.
//   - error: the transport failure, with the request URL redacted.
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

// newMultipartRequest creates a multipart POST request with the payload in
// the payload_json field as JSON and each file in a files[n] part.
//
// Parameters:
//   - ctx: the context of the request.
//   - requestURL: the webhook URL.
//   - payload: the webhook payload.
//   - files: the files to attach, in the order of the payload's attachments.
//
// Returns:
//   - *http.Request: the request, with the multipart form as its body.
//   - error: the failure encoding the form or creating the request.
func newMultipartRequest(
	ctx context.Context,
	requestURL string,
	payload *webhookPayload,
	files []types.File,
) (*http.Request, error) {
	var body bytes.Buffer

	writer := multipart.NewWriter(&body)

	// The payload is encoded straight into its form field.
	part, err := writer.CreateFormField("payload_json")
	if err != nil {
		return nil, fmt.Errorf("creating payload_json field: %w", err)
	}

	err = json.MarshalWrite(part, payload, jsonopts.Default)
	if err != nil {
		return nil, fmt.Errorf("marshaling payload to JSON: %w", err)
	}

	// The form makes room for the file parts once the payload is in it. Each
	// file's data is then copied into the form once, with no reallocation at
	// the size of the files.
	size := 0
	for _, file := range files {
		size += len(file.Name) + len(file.Data) + filePartOverhead
	}

	body.Grow(size)

	for i, file := range files {
		part, err = writer.CreateFormFile("files["+strconv.Itoa(i)+"]", file.Name)
		if err != nil {
			return nil, fmt.Errorf("creating form file for %s: %w", file.Name, err)
		}

		_, err = part.Write(file.Data)
		if err != nil {
			return nil, fmt.Errorf("writing file data for %s: %w", file.Name, err)
		}
	}

	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("closing multipart writer: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, requestURL, &body)
	if err != nil {
		return nil, fmt.Errorf("creating HTTP request: %w", redact.URLError(err))
	}

	req.Header.Set("Content-Type", writer.FormDataContentType())

	return req, nil
}

// fieldErrors lists the invalid fields named by the body's errors object.
//
// Discord nests the object by field path, such as embeds, then 0, then
// description, with an _errors list at each level that has errors. Each entry
// is the path joined with dots, a colon, and the entry's code, or the code
// alone for an _errors list at the top. A part of the object that does not
// have this shape is skipped.
//
// Returns:
//   - []string: up to five entries in the order the body lists them, or nil
//     when the body has no errors object.
func (b errorBody) fieldErrors() []string {
	if len(b.Errors) == 0 {
		return nil
	}

	var found []string

	// A malformed errors object only ends the list early.
	walkFieldErrors(jsontext.NewDecoder(bytes.NewReader(b.Errors)), "", &found)

	return found
}

// reason returns the body's message, code, and invalid fields as an error
// can quote them, such as "Invalid Form Body (code 50035):
// embeds.0.description: BASE_TYPE_MAX_LENGTH".
//
// The code follows the message when the body has one. The invalid fields
// follow for a body with an errors object: up to five, in the order Discord
// lists them, each as its path and Discord's code for the error, or the code
// alone for an error about the whole request. Discord's per-field messages
// are left out, since they can quote the request.
//
// The message and the list of fields are each kept to one line and to 500
// characters, without the credentials of the request.
//
// Parameters:
//   - req: the request to the webhook URL, whose path ends with the token.
//
// Returns:
//   - string: the reason, or empty when the body has no message.
func (b errorBody) reason(req *http.Request) string {
	_, token, _ := strings.CutLast(req.URL.Path, "/")

	message := redact.ServerText(b.Message, req, token)
	if message == "" {
		return ""
	}

	if b.Code != nil {
		message += fmt.Sprintf(" (code %d)", *b.Code)
	}

	if fields := b.fieldErrors(); len(fields) > 0 {
		message += ": " + redact.ServerText(strings.Join(fields, ", "), req, token)
	}

	return message
}

// retryAfter returns the wait that the body asks for.
//
// Returns:
//   - time.Duration: the wait, zero or more.
//   - bool: whether the body has a usable retry_after.
func (b errorBody) retryAfter() (time.Duration, bool) {
	if b.RetryAfter == nil {
		return 0, false
	}

	return httpclient.Duration(*b.RetryAfter, time.Second)
}

// isTransientError reports whether a transport error may pass on a retry.
//
// Only a [net.OpError] from dialing the connection is transient, which covers
// a connection the server refused or a dial that timed out, on every
// platform. The request never left, so sending it again is safe. Any other
// failure may come after the webhook POST reached Discord, where sending it
// again could post the message twice: a failed read or write, a timeout while
// awaiting the answer, and a TLS alert. The HTTP transport already retries a
// request on a reused connection that failed before any of it was written. A
// canceled context is not transient either, even inside a dial it canceled.
//
// Parameters:
//   - err: the transport error, or nil.
//
// Returns:
//   - bool: whether a retry may succeed.
func isTransientError(err error) bool {
	if errors.Is(err, context.Canceled) {
		return false
	}

	opErr, ok := errors.AsType[*net.OpError](err)

	return ok && opErr.Op == "dial"
}

// executeWithTransportRetry executes an HTTP request with transport-level retries.
//
// The first attempt sends req, and each retry sends a copy of it with a fresh
// body. A failed dial is retried up to three times with an exponential
// backoff, since the request never reached Discord.
//
// Parameters:
//   - ctx: the context of each request and wait.
//   - httpClient: sends the requests.
//   - req: the request to send, with a body that GetBody can replay.
//   - sleeper: waits between attempts.
//
// Returns:
//   - *http.Response: the response, whatever its status.
//   - error: the last transport error, with the URL redacted. Otherwise the
//     failure replaying the body or waiting.
func executeWithTransportRetry(
	ctx context.Context,
	httpClient types.HTTPClient,
	req *http.Request,
	sleeper Sleeper,
) (*http.Response, error) {
	const maxTransportRetries = 3

	res, err := httpClient.Do(req)

	for retry := 0; retry < maxTransportRetries && isTransientError(err); retry++ {
		if waitErr := sleepContext(ctx, sleeper, backoff(retry)); waitErr != nil {
			return nil, fmt.Errorf("making HTTP POST request: %w", waitErr)
		}

		next, replayErr := retryRequest(ctx, req)
		if replayErr != nil {
			return nil, replayErr
		}

		req = next
		res, err = httpClient.Do(req)
	}

	if err != nil {
		return nil, fmt.Errorf("making HTTP POST request: %w", redact.URLError(err))
	}

	return res, nil
}

// retryRequest returns a copy of req for another attempt.
//
// The transport closes the body of each request it sends and may do so after
// Do returns. The copy therefore gets a fresh body from GetBody instead of
// sharing the sent one.
//
// Parameters:
//   - ctx: the context of the copy.
//   - req: the request already sent.
//
// Returns:
//   - *http.Request: the copy, with a fresh body when req has one.
//   - error: the failure getting a fresh body.
func retryRequest(ctx context.Context, req *http.Request) (*http.Request, error) {
	next := req.Clone(ctx)
	if req.GetBody == nil {
		return next, nil
	}

	body, err := req.GetBody()
	if err != nil {
		return nil, fmt.Errorf("replaying request body: %w", err)
	}

	next.Body = body

	return next, nil
}

// waitForRetry waits until a request that got a 429 or a server error may be
// sent again.
//
// A 429 waits as long as Discord asks. The Retry-After header comes first, in
// whole seconds or until an HTTP date. The body's retry_after in seconds with a
// fraction comes second. A server error waits an exponential backoff, as does a
// 429 without either. A 429 without the header takes until its body arrives,
// which only the end of ctx or of the 5 minutes cuts short.
//
// Parameters:
//   - ctx: bounds the wait.
//   - req: the request to the webhook URL.
//   - res: the 429 or 5xx response.
//   - attempt: the attempt that got the response, from zero.
//   - startTime: when the send started, for the retry time limit.
//   - sleeper: waits between attempts.
//
// Returns:
//   - error: nil when the next attempt may start. Otherwise an error wrapping
//     the reason there is no retry, such as [ErrMaxRetries] or the context's
//     error, and the response's status error.
func waitForRetry(
	ctx context.Context,
	req *http.Request,
	res *http.Response,
	attempt int,
	startTime time.Time,
	sleeper Sleeper,
) error {
	var (
		body    errorBody
		readErr error
	)

	wait := backoff(attempt)
	bodyRead := false

	if res.StatusCode == http.StatusTooManyRequests {
		asked, found := httpclient.RetryAfter(res.Header)

		// A retry must not start before Discord allows it, so the body that may
		// say when gets all the time in which a retry could start.
		if !found && attempt < maxRetries {
			body, readErr = readErrorBody(ctx, res, maxRetryTimeout-time.Since(startTime))
			bodyRead = true
			asked, found = body.retryAfter()
		}

		if found {
			wait = asked
		}
	}

	err := checkRetry(ctx, wait, attempt, startTime)

	switch {
	case bodyRead:
		// Reading the body also closes it.
	case err != nil:
		body, readErr = readErrorBody(ctx, res, detailLimit(ctx))
	default:
		closeErrorBody(res)

		// Closing may have used up the time that the wait needs.
		err = checkRetry(ctx, wait, attempt, startTime)
	}

	if err == nil {
		err = sleepContext(ctx, sleeper, wait)
	}

	if err == nil {
		// The wait may have ended late, and a sleeper may ignore the context.
		timeUp, ctxErr := time.Since(startTime) > maxRetryTimeout, ctx.Err()

		switch {
		case timeUp && ctxErr != nil:
			err = fmt.Errorf("%w: context canceled during wait: %w", ErrMaxRetries, ctxErr)
		case timeUp:
			err = fmt.Errorf("%w: max retry timeout %v passed during the wait", ErrMaxRetries, maxRetryTimeout)
		case ctxErr != nil:
			err = fmt.Errorf("context canceled during wait: %w", ctxErr)
		default:
		}
	}

	if err != nil {
		return fmt.Errorf("%w: %w", err, statusError(req, res, body, readErr))
	}

	return nil
}

// sendWithRetry executes an HTTP request with exponential backoff retries.
//
// A rate limit or server error response is retried up to 5 times within 5
// minutes. A 200 or 204 response is a success, and any other status fails at
// once.
//
// It also reports whether the request may have created a message. Discord
// creates none for a rate limit, for an error status below 500, for a request
// that failed before it was sent or at the dial, and for a 502, which Discord
// documents as no gateway being available to process the request. Any other
// server error may follow a saved message, as may a transport failure after
// the dial. Server errors are still retried, as Discord's own libraries do,
// so in rare cases a retry posts the message twice.
//
// Parameters:
//   - ctx: bounds the requests and the waits between them.
//   - req: the request, which each attempt sends with a context from ctx. The
//     send sets its User-Agent, and each retry sends a copy of it, so its body
//     must be replayable through its GetBody, which
//     [http.NewRequestWithContext] sets for a byte buffer, a byte reader, or a
//     string reader.
//   - httpClient: sends the requests.
//   - sleeper: waits between attempts.
//   - reply: receives the message Discord created, or is nil when the send
//     does not need it.
//
// Returns:
//   - bool: whether the request may have created a message. It is true on
//     success, after a transport failure that was not a failed dial, and
//     after any attempt got a server error other than 502.
//   - error: nil on success. For an error status, an error that names it and
//     wraps [ErrRateLimited] for a 429 or [ErrUnexpectedStatus] for any other.
//     It also wraps [ErrMaxRetries] when the retries ran out or the 5 minutes
//     ended during a wait. Otherwise the request or wait failure.
func sendWithRetry(
	ctx context.Context,
	req *http.Request,
	httpClient types.HTTPClient,
	sleeper Sleeper,
	reply *createdMessage,
) (bool, error) {
	startTime := time.Now()

	req.Header.Set("User-Agent", meta.UserAgent())

	// mayHaveCreated becomes true once an attempt gets a server error that
	// may follow a saved message, and every later failure reports it.
	mayHaveCreated := false

	// The wait before each retry fails once the attempts or the time run out,
	// which ends the loop.
	for attempt := 0; ; attempt++ {
		if attempt > 0 {
			var err error
			if req, err = retryRequest(ctx, req); err != nil {
				return mayHaveCreated, err
			}
		}

		created, retry, err := sendAttempt(ctx, req, httpClient, sleeper, reply, attempt, startTime)
		mayHaveCreated = mayHaveCreated || created

		if !retry {
			return mayHaveCreated, err
		}
	}
}

// sendAttempt makes one attempt of a send and, when it may be retried, waits
// until the next one may start.
//
// The attempt's context ends when sendAttempt returns. That releases the
// connection of a response body that is still being read or closed, which the
// next attempt may need.
//
// Parameters:
//   - ctx: bounds the request and the wait after it.
//   - req: the request, which is sent with the attempt's context.
//   - httpClient: sends the request.
//   - sleeper: performs the waits.
//   - reply: receives the message Discord created, or is nil.
//   - attempt: the attempt, from zero.
//   - startTime: when the send started, for the retry time limit.
//
// Returns:
//   - created: whether the attempt may have created a message.
//   - retry: whether the next attempt may start.
//   - err: nil on success and when retry is true. Otherwise the reason that the
//     send failed.
//
//nolint:nonamedreturns // Same-type returns need names.
func sendAttempt(
	ctx context.Context,
	req *http.Request,
	httpClient types.HTTPClient,
	sleeper Sleeper,
	reply *createdMessage,
	attempt int,
	startTime time.Time,
) (created, retry bool, err error) {
	attemptCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	//nolint:bodyclose // Each case below closes the body, some in the background.
	res, err := executeWithTransportRetry(attemptCtx, httpClient, req.WithContext(attemptCtx), sleeper)
	if err != nil {
		// A failed dial never sent the request.
		return !isTransientError(err), false, err
	}

	if res == nil {
		return true, false, ErrUnknownAPIError
	}

	switch {
	case res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= serverErrorStatusCode:
		created = res.StatusCode >= serverErrorStatusCode && res.StatusCode != http.StatusBadGateway
		err = waitForRetry(ctx, req, res, attempt, startTime, sleeper)

		return created, err == nil, err
	case res.StatusCode != http.StatusNoContent && res.StatusCode != http.StatusOK:
		body, readErr := readErrorBody(ctx, res, detailLimit(ctx))

		return false, false, statusError(req, res, body, readErr)
	default:
		body := httpbody.Limit(res.Body, res.ContentLength)

		// The body holds the message Discord created. A reply that cannot be
		// decoded names no thread, but the message was still created.
		if reply != nil && httpbody.DecodeJSON(body, reply) != nil {
			*reply = createdMessage{ChannelID: ""}
		}

		_ = body.Close()

		return true, false, nil
	}
}

// checkRetry reports whether another attempt may start after a wait.
//
// Parameters:
//   - ctx: the send's context, whose deadline bounds the wait.
//   - wait: how long to wait before retrying.
//   - attempt: the attempt that failed, from zero.
//   - startTime: when the send started, for the retry time limit.
//
// Returns:
//   - error: nil when the retry may go ahead. [ErrMaxRetries] after the last
//     attempt, the context's error when it is already done, or an error
//     wrapping [errRetryTooLate] when the wait cannot finish in time.
func checkRetry(ctx context.Context, wait time.Duration, attempt int, startTime time.Time) error {
	if attempt >= maxRetries {
		return ErrMaxRetries
	}

	// A context that is already done reports its own error
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("context canceled before retry: %w", err)
	}

	if wait > maxRetryTimeout-time.Since(startTime) {
		return fmt.Errorf("%w: wait time %v would exceed max retry timeout %v", errRetryTooLate, wait, maxRetryTimeout)
	}

	// The context would cancel a retry that starts past the send's deadline.
	if deadline, ok := ctx.Deadline(); ok && wait > time.Until(deadline) {
		return fmt.Errorf("%w: wait time %v would exceed the send deadline", errRetryTooLate, wait)
	}

	return nil
}

// sleepContext waits for duration with sleeper.
//
// A sleeper that implements SleepContext, such as [RealSleeper], stops waiting
// when ctx is done. Other sleepers wait the full duration. A nil sleeper waits
// as [RealSleeper] does.
//
// Parameters:
//   - ctx: the send's context.
//   - sleeper: performs the wait, or nil.
//   - duration: how long to wait.
//
// Returns:
//   - error: the context's error when it is done before or during the wait, or nil
//     after waiting.
func sleepContext(ctx context.Context, sleeper Sleeper, duration time.Duration) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("context canceled before wait: %w", err)
	}

	if sleeper == nil {
		sleeper = RealSleeper{}
	}

	if contextSleeper, ok := sleeper.(interface {
		SleepContext(ctx context.Context, d time.Duration) error
	}); ok {
		if err := contextSleeper.SleepContext(ctx, duration); err != nil {
			return fmt.Errorf("context canceled during wait: %w", err)
		}

		return nil
	}

	sleeper.Sleep(duration)

	return nil
}

// readErrorBody decodes the JSON body of an error response, then closes it.
//
// The body is closed in the background once it is decoded, so a slow close does
// not hold up the send. A read that takes longer than limit is left behind with
// its close, and ends with the request's context.
//
// Parameters:
//   - ctx: ends the wait for the body early when it is done.
//   - res: the response, whose body is read up to [httpbody.MaxSize]+1 bytes.
//   - limit: how long to wait for the body.
//
// Returns:
//   - errorBody: the body, or the zero value when any of it cannot be read in
//     time or decoded.
//   - error: an error wrapping [httpbody.ErrReadFailed] for a body that breaks
//     off, or when ctx ends the wait. The end of limit gives none, because the
//     send itself still has time.
func readErrorBody(ctx context.Context, res *http.Response, limit time.Duration) (errorBody, error) {
	decoded := make(chan errorReply, 1)

	// Only this goroutine closes the body. A client need not allow a second close,
	// or let a close interrupt a read.
	go func() {
		limited := httpbody.Limit(res.Body, res.ContentLength)

		body, err := httpbody.DecodeErrorReply[errorBody](limited)

		decoded <- errorReply{body: body, readErr: err}

		_ = limited.Close()
	}()

	timer := time.NewTimer(limit)
	defer timer.Stop()

	select {
	case reply := <-decoded:
		return reply.body, reply.readErr
	case <-ctx.Done():
	case <-timer.C:
	}

	none := errorBody{RetryAfter: nil, Code: nil, Message: "", Errors: nil}

	// The limit can end together with ctx, whose error then counts.
	if ctxErr := ctx.Err(); ctxErr != nil {
		return none, fmt.Errorf("%w: %w", httpbody.ErrReadFailed, ctxErr)
	}

	return none, nil
}

// closeErrorBody closes the body of an error response without decoding it, which
// lets the next attempt reuse the connection.
//
// Closing first reads the rest of a body of declared length. It goes on in the
// background after 50 milliseconds, so a server that stalls while sending the
// body does not hold up the retry.
//
// Parameters:
//   - res: the response.
func closeErrorBody(res *http.Response) {
	closed := make(chan struct{})

	go func() {
		defer close(closed)

		_ = httpbody.Limit(res.Body, res.ContentLength).Close()
	}()

	timer := time.NewTimer(closeTimeout)
	defer timer.Stop()

	select {
	case <-closed:
	case <-timer.C:
	}
}

// detailLimit returns how long a send waits for a body that only adds detail to
// its error.
//
// Parameters:
//   - ctx: the send's context.
//
// Returns:
//   - time.Duration: 5 seconds, or half of the time left before the deadline of
//     ctx when that is shorter. The other half is left for the error to be
//     reported and for later messages.
func detailLimit(ctx context.Context) time.Duration {
	deadline, ok := ctx.Deadline()
	if !ok {
		return errorBodyTimeout
	}

	return min(errorBodyTimeout, time.Until(deadline)/errorBodyShare)
}

// statusError returns the error for a response whose status is not a success.
//
// Discord answers with a JSON body that gives the reason, such as
// {"message": "Unknown Webhook", "code": 10015}. The error names the status,
// then that message and code when the body has them. For a request with
// invalid fields, up to five of those fields follow, each with Discord's code
// for its error. The error never quotes a body that is not Discord's error
// JSON.
//
// Parameters:
//   - req: the request to the webhook URL.
//   - res: the response.
//   - body: the decoded body of the response.
//   - readErr: the error of reading the body, or nil.
//
// Returns:
//   - error: an error wrapping [ErrRateLimited] for a 429, or
//     [ErrUnexpectedStatus] for any other status. It also wraps readErr.
func statusError(req *http.Request, res *http.Response, body errorBody, readErr error) error {
	sentinel := ErrUnexpectedStatus
	if res.StatusCode == http.StatusTooManyRequests {
		sentinel = ErrRateLimited
	}

	return httpbody.RefusalError(sentinel, res.StatusCode, body.reason(req), readErr)
}

// walkFieldErrors reads one value of a Discord errors object and appends the
// errors it names to found, up to five.
//
// An object's _errors member lists the errors at path, and each other member
// is the next segment of the path. A value that is not an object adds
// nothing, and neither does an _errors member that is not a list. In a list,
// an entry that is not an object with a code is skipped.
//
// Parameters:
//   - dec: the decoder, positioned before the value.
//   - path: the field path of the value, empty at the top.
//   - found: the entries so far, each "path: CODE" or "CODE" at the top.
//
// Returns:
//   - bool: whether the value could be read as JSON.
func walkFieldErrors(dec *jsontext.Decoder, path string, found *[]string) bool {
	if dec.PeekKind() != jsontext.KindBeginObject {
		return dec.SkipValue() == nil
	}

	if _, err := dec.ReadToken(); err != nil {
		return false
	}

	for dec.PeekKind() != jsontext.KindEndObject {
		name, err := dec.ReadToken()
		if err != nil {
			return false
		}

		if name.String() != fieldErrorsKey {
			child := name.String()
			if path != "" {
				child = path + "." + child
			}

			if !walkFieldErrors(dec, child, found) {
				return false
			}

			continue
		}

		list, err := dec.ReadValue()
		if err != nil {
			return false
		}

		var entries []jsontext.Value
		if json.Unmarshal(list, &entries, jsonopts.Default) != nil {
			continue
		}

		// Each entry decodes on its own, so a malformed one skips only itself.
		for _, raw := range entries {
			var entry fieldError
			if json.Unmarshal(raw, &entry, jsonopts.Default) != nil || entry.Code == "" || len(*found) == maxFieldErrors {
				continue
			}

			if path == "" {
				*found = append(*found, entry.Code)
			} else {
				*found = append(*found, path+": "+entry.Code)
			}
		}
	}

	_, err := dec.ReadToken()

	return err == nil
}

// backoff returns the exponential backoff before a retry, which doubles from
// 1 second with each attempt, up to 64 seconds.
//
// Parameters:
//   - attempt: the attempt that failed, from zero.
//
// Returns:
//   - time.Duration: the wait.
func backoff(attempt int) time.Duration {
	return time.Duration(min(math.Pow(backoffBase, float64(attempt))*float64(baseBackoff), float64(maxBackoff)))
}

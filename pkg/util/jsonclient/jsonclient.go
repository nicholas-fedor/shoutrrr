package jsonclient

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/internal/httpclient"
	"github.com/nicholas-fedor/shoutrrr/internal/jsonopts"
	"github.com/nicholas-fedor/shoutrrr/internal/redact"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Client defines the interface for JSON HTTP operations.
type Client interface {
	// Get fetches url using GET and unmarshals the response into response.
	//
	// Parameters:
	//   - url: the URL to fetch.
	//   - response: the value the JSON response is decoded into.
	//
	// Returns:
	//   - error: an [Error] for a status outside 200 to 299 or invalid JSON,
	//     or the request error.
	Get(url string, response any) error
	// Post sends request as JSON to url and unmarshals the response into
	// response.
	//
	// Parameters:
	//   - url: the URL to post to.
	//   - request: the request body. A string is sent as is, and any other
	//     value is encoded as JSON. Pass a struct through a pointer, since a
	//     struct value is copied before it is encoded.
	//   - response: the value the JSON response is decoded into.
	//
	// Returns:
	//   - error: an [Error] for a status outside 200 to 299 or invalid JSON,
	//     or the request error.
	Post(url string, request, response any) error
	// Headers returns the headers set on every request, each with all of its
	// values. Changing them changes the requests that follow.
	//
	// Returns:
	//   - http.Header: the headers.
	Headers() http.Header
	// ErrorResponse reports whether err is an [Error] for a status of 400 or
	// more whose body decodes as JSON into response. Only an error status
	// carries the server's error. The body of any other status, such as a
	// redirect the HTTP client did not follow, is left undecoded.
	//
	// Parameters:
	//   - err: the error of a request.
	//   - response: the value the error's body is decoded into.
	//
	// Returns:
	//   - bool: whether the body decoded into response.
	ErrorResponse(err error, response any) bool
}

// ContextClient is a [Client] whose requests honor a context.
//
// The context bounds the whole request, so a canceled context or an expired
// deadline stops the request and its error matches the context's error.
type ContextClient interface {
	Client

	// GetContext fetches url using GET and unmarshals the response into
	// response.
	//
	// Parameters:
	//   - ctx: cancellation and deadline for the request.
	//   - url: the URL to fetch.
	//   - response: the value the JSON response is decoded into.
	//
	// Returns:
	//   - error: an [Error] for a status outside 200 to 299 or invalid JSON,
	//     or the request error, which matches ctx's error when ctx ends the
	//     request.
	GetContext(ctx context.Context, url string, response any) error
	// PostContext sends request as JSON to url and unmarshals the response
	// into response.
	//
	// Parameters:
	//   - ctx: cancellation and deadline for the request.
	//   - url: the URL to post to.
	//   - request: the request body. A string is sent as is, and any other
	//     value is encoded as JSON. Pass a struct through a pointer, since a
	//     struct value is copied before it is encoded.
	//   - response: the value the JSON response is decoded into.
	//
	// Returns:
	//   - error: an [Error] for a status outside 200 to 299 or invalid JSON,
	//     or the request error, which matches ctx's error when ctx ends the
	//     request.
	PostContext(ctx context.Context, url string, request, response any) error
}

// Error contains additional HTTP/JSON details.
type Error struct {
	// err is the underlying error, such as [ErrUnexpectedStatus] or the
	// decoding error.
	err error
	// Body holds up to [httpbody.MaxSize] bytes of the body of a response
	// whose status is outside 200 to 299. It is empty for a 2xx reply. The text
	// is the server's own and can repeat a credential of the request, so the
	// error message leaves it out.
	Body string
	// StatusCode is the response status code.
	StatusCode int
}

// client wraps an HTTP client for JSON operations.
type client struct {
	// httpClient sends the requests, handled as [Do] handles its client.
	httpClient types.HTTPClient
	// headers are set on every request.
	headers http.Header
}

// ContentType defines the default MIME type for JSON requests.
const ContentType = "application/json"

// ErrUnexpectedStatus indicates a response status outside 200 to 299, such as
// an error status or a redirect that the HTTP client did not follow.
var ErrUnexpectedStatus = errors.New("got unexpected HTTP status")

// DefaultClient provides a singleton JSON client using http.DefaultClient.
//
// Deprecated: Use NewWithHTTPClient with an explicit client instead.
// This will continue to use http.DefaultClient.
var DefaultClient = NewWithHTTPClient(http.DefaultClient)

// defaultHTTPClient supplies the client that sends a request when the caller
// gives none. Every request without a client shares it.
var defaultHTTPClient httpclient.Holder

// Error returns the string representation of the error.
//
// Returns:
//   - string: the text of [Error.String].
func (je Error) Error() string {
	return je.String()
}

// String provides a human-readable description of the error.
//
// Returns:
//   - string: the underlying error's text, or the status code when there is
//     no underlying error.
func (je Error) String() string {
	if je.err == nil {
		return fmt.Sprintf("unknown error (HTTP %s)", redact.Status(je.StatusCode))
	}

	return je.err.Error()
}

// Unwrap returns the underlying error, such as [ErrUnexpectedStatus] or a JSON
// decoding error, so callers can match it with errors.Is and errors.As.
//
// Returns:
//   - error: the underlying error, or nil when there is none.
func (je Error) Unwrap() error {
	return je.err
}

// NewClient creates a new JSON client using the default http.Client.
//
// Returns:
//   - Client: a client that sends JSON requests through [http.DefaultClient].
//
// Deprecated: Use NewWithHTTPClient with an explicit client instead.
//
//go:fix inline
func NewClient() Client {
	return NewWithHTTPClient(http.DefaultClient)
}

// NewWithHTTPClient creates a new JSON client using the specified HTTP client.
//
// The returned client also implements [ContextClient]. Use [NewContextClient]
// to get that type directly.
//
// Parameters:
//   - httpClient: the HTTP client that sends the requests. Nil, or a nil
//     *http.Client, sends through a default client. A nil value of another
//     type is used as given, and a runtime panic from it fails the request
//     with [types.ErrNilHTTPClient].
//
// Returns:
//   - Client: a client that sends JSON requests through httpClient.
func NewWithHTTPClient(httpClient types.HTTPClient) Client {
	return NewContextClient(httpClient)
}

// NewContextClient creates a JSON client whose requests honor a context.
//
// Parameters:
//   - httpClient: the HTTP client that sends the requests, handled as for
//     [NewWithHTTPClient].
//
// Returns:
//   - ContextClient: a client that sends JSON requests through httpClient.
func NewContextClient(httpClient types.HTTPClient) ContextClient {
	return &client{
		httpClient: httpClient,
		headers: http.Header{
			"Content-Type": []string{ContentType},
		},
	}
}

// NewRequest builds a JSON request for [Do] with request encoded as its body.
//
// A nil request gives a request without a body or a Content-Type. Otherwise
// the request is built as [NewEncodedRequest] builds it.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - method: the HTTP method.
//   - url: the URL to send the request to.
//   - request: the value to encode as JSON, or nil for no body. Pass a struct
//     through a pointer, since a struct value is copied before it is encoded.
//     A string is encoded as a JSON string, unlike in [Client.Post], and a
//     []byte as a base64 JSON string. Build a request for a body that is
//     already encoded with [NewEncodedRequest].
//
// Returns:
//   - *http.Request: the request.
//   - error: the encoding error, or the error building the request, without
//     the URL.
func NewRequest(ctx context.Context, method, url string, request any) (*http.Request, error) {
	if request == nil {
		return buildRequest(ctx, method, url, http.NoBody)
	}

	data, err := encodeRequest(request)
	if err != nil {
		return nil, err
	}

	return NewEncodedRequest(ctx, method, url, data)
}

// NewEncodedRequest builds a request for [Do] whose body is already encoded,
// such as JSON the caller encoded itself.
//
// The body is sent as it is, without a copy. The request carries a
// Content-Type of application/json. The caller sets any other headers it
// needs on the request. Its header values belong to the request alone, so the
// caller may change them in place. A []byte body must not change until the
// request and any retries of it are done.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - method: the HTTP method.
//   - url: the URL to send the request to.
//   - body: the encoded request body.
//
// Returns:
//   - *http.Request: the request.
//   - error: the error building the request, without the URL.
func NewEncodedRequest[Body string | []byte](
	ctx context.Context,
	method, url string,
	body Body,
) (*http.Request, error) {
	req, err := buildRequest(ctx, method, url, encodedBody(body))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", ContentType)

	return req, nil
}

// Do sends req and decodes a reply with a status from 200 to 299 into
// response.
//
// Parameters:
//   - httpClient: the HTTP client that sends the request. Nil, or a nil
//     *http.Client, sends through a default client. A nil value of another
//     type is used as given, and a runtime panic from it fails the request
//     with [types.ErrNilHTTPClient].
//   - req: the request, such as one from [NewRequest].
//   - response: the value the JSON response is decoded into.
//
// Returns:
//   - error: an [Error] for a status outside 200 to 299 or invalid JSON, or
//     the request error, which matches the error of the request's context
//     when that context ends the request.
func Do(httpClient types.HTTPClient, req *http.Request, response any) error {
	res, err := defaultHTTPClient.Prefer(httpClient).Do(req)
	if err != nil {
		return fmt.Errorf("sending %s request: %w", req.Method, redact.URLError(err))
	}

	res.Body = httpbody.Limit(res.Body, res.ContentLength)
	defer func() { _ = res.Body.Close() }()

	return parseResponse(res, response)
}

// ErrorResponse reports whether err is an [Error] for a status of 400 or more
// whose body decodes as JSON into response. Only an error status carries the
// server's error. The body of any other status, such as a redirect the HTTP
// client did not follow, is left undecoded.
//
// Parameters:
//   - err: the error of a request.
//   - response: the value the error's body is decoded into.
//
// Returns:
//   - bool: whether the body decoded into response.
func ErrorResponse(err error, response any) bool {
	if errMsg, ok := errors.AsType[Error](err); ok && errMsg.StatusCode >= http.StatusBadRequest {
		return json.Unmarshal([]byte(errMsg.Body), response, jsonopts.Default) == nil
	}

	return false
}

// Get fetches a URL using GET and unmarshals the response into the provided object using DefaultClient.
//
// Parameters:
//   - url: the URL to fetch.
//   - response: the value the JSON response is decoded into.
//
// Returns:
//   - error: the error of [Client.Get] on [DefaultClient].
//
// Deprecated: Create a Client with NewWithHTTPClient and call Get on it instead.
func Get(url string, response any) error {
	if err := DefaultClient.Get(url, response); err != nil {
		return fmt.Errorf("getting JSON: %w", err)
	}

	return nil
}

// Post sends a request as JSON and unmarshals the response into the provided object using DefaultClient.
//
// Parameters:
//   - url: the URL to post to.
//   - request: the request body. A string is sent as is, and any other value is encoded as JSON.
//   - response: the value the JSON response is decoded into.
//
// Returns:
//   - error: the error of [Client.Post] on [DefaultClient].
//
// Deprecated: Create a Client with NewWithHTTPClient and call Post on it instead.
func Post(url string, request, response any) error {
	if err := DefaultClient.Post(url, request, response); err != nil {
		return fmt.Errorf("posting JSON: %w", err)
	}

	return nil
}

// ErrorResponse checks if an error is a JSON error for an error status and
// unmarshals its body into the response.
//
// Parameters:
//   - err: the error of a request.
//   - response: the value the error's body is decoded into.
//
// Returns:
//   - bool: whether err is an [Error] for a status of 400 or more whose body
//     decoded into response.
func (c *client) ErrorResponse(err error, response any) bool {
	return ErrorResponse(err, response)
}

// Get fetches a URL using GET and unmarshals the response into the provided object.
//
// It delegates to [client.GetContext] with [context.Background].
//
// Parameters:
//   - url: the URL to fetch.
//   - response: the value the JSON response is decoded into.
//
// Returns:
//   - error: an [Error] for a status outside 200 to 299 or invalid JSON, or the request error.
func (c *client) Get(url string, response any) error {
	return c.GetContext(context.Background(), url, response)
}

// GetContext fetches a URL using GET and unmarshals the response into the provided object.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - url: the URL to fetch.
//   - response: the value the JSON response is decoded into.
//
// Returns:
//   - error: an [Error] for a status outside 200 to 299 or invalid JSON, or the request error,
//     which matches ctx's error when ctx ends the request.
func (c *client) GetContext(ctx context.Context, url string, response any) error {
	req, err := buildRequest(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return err
	}

	c.setHeaders(req)

	return Do(c.httpClient, req, response)
}

// Headers returns the default headers for requests.
//
// Returns:
//   - http.Header: the headers set on every request.
func (c *client) Headers() http.Header {
	return c.headers
}

// Post sends a request as JSON and unmarshals the response into the provided object.
//
// It delegates to [client.PostContext] with [context.Background].
//
// Parameters:
//   - url: the URL to post to.
//   - request: the request body. A string is sent as is, and any other value is encoded as JSON.
//   - response: the value the JSON response is decoded into.
//
// Returns:
//   - error: an [Error] for a status outside 200 to 299 or invalid JSON, or the request error.
func (c *client) Post(url string, request, response any) error {
	return c.PostContext(context.Background(), url, request, response)
}

// PostContext sends a request as JSON and unmarshals the response into the provided object.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - url: the URL to post to.
//   - request: the request body. A string is sent as is, and any other value is encoded as JSON.
//   - response: the value the JSON response is decoded into.
//
// Returns:
//   - error: an [Error] for a status outside 200 to 299 or invalid JSON, or the request error,
//     which matches ctx's error when ctx ends the request.
func (c *client) PostContext(ctx context.Context, url string, request, response any) error {
	var body io.Reader

	if text, ok := request.(string); ok {
		body = encodedBody(text)
	} else {
		data, err := encodeRequest(request)
		if err != nil {
			return err
		}

		body = encodedBody(data)
	}

	req, err := buildRequest(ctx, http.MethodPost, url, body)
	if err != nil {
		return err
	}

	c.setHeaders(req)

	return Do(c.httpClient, req, response)
}

// setHeaders sets a copy of every header the client holds on req, replacing
// any values req has for them. A request never shares its header values with
// the client.
//
// Parameters:
//   - req: the request.
func (c *client) setHeaders(req *http.Request) {
	// Filling the header map the request already has, with the values in one
	// backing array as http.Header.Clone lays them out, saves allocating a
	// second map.
	count := 0
	for _, values := range c.headers {
		count += len(values)
	}

	backing := make([]string, count)

	for key, values := range c.headers {
		// A nil value stays nil, as http.Header.Clone keeps it.
		if values == nil {
			req.Header[key] = nil

			continue
		}

		copied := copy(backing, values)
		req.Header[key] = backing[:copied:copied]
		backing = backing[copied:]
	}
}

// buildRequest builds a request without headers.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - method: the HTTP method.
//   - url: the URL to send the request to.
//   - body: the request body.
//
// Returns:
//   - *http.Request: the request.
//   - error: the error building the request, without the URL.
func buildRequest(ctx context.Context, method, url string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, fmt.Errorf("creating %s request: %w", method, redact.URLError(err))
	}

	return req, nil
}

// encodedBody returns an encoded request body as a reader over it, without a
// copy.
//
// Parameters:
//   - body: the encoded body.
//
// Returns:
//   - io.Reader: the body, which knows its length and can be read again.
func encodedBody[Body string | []byte](body Body) io.Reader {
	if text, ok := any(body).(string); ok {
		return strings.NewReader(text)
	}

	return bytes.NewBuffer([]byte(body))
}

// parseResponse decodes a reply with a status from 200 to 299 into response,
// straight from its body, and fails any other status.
//
// Parameters:
//   - res: the response. At most [httpbody.MaxSize]+1 bytes of its body are
//     read.
//   - response: the value the JSON body is decoded into.
//
// Returns:
//   - error: an [Error]. For a status outside 200 to 299 it wraps
//     [ErrUnexpectedStatus] and holds up to [httpbody.MaxSize] bytes of the
//     body, which is not decoded. For a 2xx reply it wraps the decoding
//     error, or [httpbody.ErrReadFailed] for a body that breaks off or is
//     larger than [httpbody.MaxSize].
func parseResponse(res *http.Response, response any) error {
	// A redirect the HTTP client did not follow never reached the endpoint,
	// so only a 2xx status counts as an answer.
	if res.StatusCode >= http.StatusOK && res.StatusCode < http.StatusMultipleChoices {
		if err := httpbody.DecodeJSON(res.Body, response); err != nil {
			return Error{StatusCode: res.StatusCode, Body: "", err: err}
		}

		return nil
	}

	body, err := httpbody.Read(res.Body)
	if err != nil {
		err = fmt.Errorf("%w: %v: %w", ErrUnexpectedStatus, redact.Status(res.StatusCode), err)
	} else {
		err = fmt.Errorf("%w: %v", ErrUnexpectedStatus, redact.Status(res.StatusCode))
	}

	return Error{StatusCode: res.StatusCode, Body: string(body), err: err}
}

// encodeRequest encodes a request as JSON.
//
// Parameters:
//   - request: the request.
//
// Returns:
//   - []byte: the encoded request.
//   - error: the encoding error.
func encodeRequest(request any) ([]byte, error) {
	data, err := json.Marshal(request, jsonopts.Default)
	if err != nil {
		return nil, fmt.Errorf("marshaling request to JSON: %w", err)
	}

	return data, nil
}

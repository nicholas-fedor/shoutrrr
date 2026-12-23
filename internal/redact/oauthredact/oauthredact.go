package oauthredact

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/oauth2"

	"github.com/nicholas-fedor/shoutrrr/internal/jsonopts"
	"github.com/nicholas-fedor/shoutrrr/internal/redact"
)

// refusedError is a refused token request.
//
// It does not unwrap, because the original error's message can hold the whole
// reply. errors.As still finds the original, so a caller can read the reply on
// purpose.
type refusedError struct {
	// err is the original error.
	err *oauth2.RetrieveError
	// msg is the redacted message.
	msg string
}

// TokenError removes the credentials that the error of a token request can hold.
//
// The error of a refused request shows the provider's OAuth2 error code, description
// and help link, each as [redact.ServerText] prepares it. A reply without a code may be
// any page. Its error names only the HTTP status. Either way, errors.As finds an
// [oauth2.RetrieveError] with everything the provider sent. From any other error, the
// path of the token URL and the text quoted from the reply are removed.
//
// Parameters:
//   - err: the error that golang.org/x/oauth2 returned for the token request,
//     which may be nil.
//   - tokenURL: the URL the request was sent to.
//   - clientID: the OAuth2 client ID, which is no secret on its own.
//   - clientSecret: the OAuth2 client secret, or empty for none.
//   - grants: the other credentials the request carried, such as a refresh token.
//     Empty ones are ignored.
//
// Returns:
//   - error: the redacted error, or err when it is no refusal and there is nothing
//     to redact.
func TokenError(err error, tokenURL, clientID, clientSecret string, grants ...string) error {
	// A token error inside another error, such as one from a custom HTTP client,
	// belongs to a different request.
	switch tokenErr := err.(type) { //nolint:errorlint // The oauth2 package returns these errors unwrapped.
	case *oauth2.RetrieveError:
		// The oauth2 package keeps the request it sent to itself. This one holds the
		// same credentials.
		sent := &http.Request{URL: &url.URL{}, Header: http.Header{}}
		if target, err := url.Parse(tokenURL); err == nil {
			sent.URL = target
		}

		// The package sends the client's credentials in the body or in the
		// Authorization header, which holds both of them form-encoded.
		sent.SetBasicAuth(url.QueryEscape(clientID), url.QueryEscape(clientSecret))

		refused := readCode(tokenErr)

		return &refusedError{err: refused, msg: refusal(refused, sent, append([]string{clientSecret}, grants...))}
	case *url.Error:
		// The path of the token URL may identify the account, such as a
		// Microsoft tenant.
		return redact.URLError(err)
	default:
		// A custom HTTP client can name the token URL in the error of reading
		// the reply.
		return redact.URLError(redact.ReadError(err))
	}
}

// readCode reads the OAuth2 error from the JSON of a reply that golang.org/x/oauth2
// found no code in. That package reads a reply sent as text/plain as a form. It also
// gives up on JSON with a member of an unexpected type.
//
// Parameters:
//   - refused: the error of the refused request. It is not changed.
//
// Returns:
//   - *oauth2.RetrieveError: a copy of refused with the reply's code, description
//     and help link, or refused itself when it has a code or the reply holds none.
func readCode(refused *oauth2.RetrieveError) *oauth2.RetrieveError {
	if refused.ErrorCode != "" {
		return refused
	}

	var reply struct {
		// Code is the OAuth2 error code.
		Code string `json:"error"`
		// Description says what is wrong.
		Description string `json:"error_description"`
		// URI is the help link.
		URI string `json:"error_uri"`
	}

	if err := json.Unmarshal(refused.Body, &reply, jsonopts.Default); err != nil || reply.Code == "" {
		return refused
	}

	coded := *refused
	coded.ErrorCode = reply.Code
	coded.ErrorDescription = reply.Description
	coded.ErrorURI = reply.URI

	return &coded
}

// refusal returns the message for a refused token request.
//
// Parameters:
//   - refused: the error of the refused request. It is not changed.
//   - sent: a request with the URL and the Authorization header of the refused one.
//   - secrets: the other credentials the request carried.
//
// Returns:
//   - string: the redacted code, description and help link, or the HTTP status when
//     there is no printable code.
func refusal(refused *oauth2.RetrieveError, sent *http.Request, secrets []string) string {
	shown := *refused
	shown.ErrorCode = redact.ServerText(refused.ErrorCode, sent, secrets...)

	// Without a code, the message of the oauth2 package holds the whole reply. A code
	// with nothing printable counts as none.
	if shown.ErrorCode == "" {
		// The status text is Go's own, because a server can put anything in the
		// one it sends. Some codes have none.
		code := refused.Response.StatusCode

		return strings.TrimSpace(fmt.Sprintf("oauth2: cannot fetch token: %d %s", code, http.StatusText(code)))
	}

	shown.ErrorDescription = redact.ServerText(refused.ErrorDescription, sent, secrets...)
	shown.ErrorURI = redact.ServerText(refused.ErrorURI, sent, secrets...)

	return shown.Error()
}

// As stores the original error in target when target asks for it.
//
// Parameters:
//   - target: a pointer to the error type to find.
//
// Returns:
//   - bool: true when target is a pointer to an [oauth2.RetrieveError] pointer.
func (e *refusedError) As(target any) bool {
	tokenErr, ok := target.(**oauth2.RetrieveError)
	if ok {
		*tokenErr = e.err
	}

	return ok
}

// Error returns the redacted message.
//
// Returns:
//   - string: the message.
func (e *refusedError) Error() string {
	return e.msg
}

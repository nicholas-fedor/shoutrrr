// Package oauthredact removes credentials from the errors of OAuth2 token requests.
//
// A token request carries the client secret with a refresh token or a
// verification code. A provider, or a gateway in front of it, can repeat them in
// its reply, and golang.org/x/oauth2 puts parts of that reply in its errors.
// [TokenError] keeps what the provider says is wrong and leaves out the rest.
package oauthredact

// Package redact removes credentials from URLs and URL-bearing errors.
//
// Shoutrrr service URLs and the request URLs built from them often carry tokens,
// passwords and API keys in their userinfo, path or query. Errors from net/http
// and net/url embed those URLs, so anything that is returned to callers or logged
// passes through this package first. Only the scheme and host are kept.
//
// Errors from net/http can also quote what a server sent. [URLError] removes that
// text from the error of a request. [ReadError] removes it from the error of
// reading a response body. [JSONError] removes it from the error of decoding one.
// [ServerText] prepares the message that a provider gave in its reply. [Status]
// writes the status of a reply without the server's own text. The errors of an
// OAuth2 token request go through package oauthredact instead.
package redact

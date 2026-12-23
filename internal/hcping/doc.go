// Package hcping holds the rules of the Healthchecks Pinging API, which the
// Healthchecks and Watchgoose services both speak.
//
// [Ping.URL] builds a ping's URL from the address of a ping endpoint.
// [SplitPath] reads a check back out of such a URL's path. [NewRequest] builds
// the request of a ping. [CheckStatus] checks the status of the server's
// reply. [ReadReply] reads the reply's text. [Reason] tells which text an error
// may quote.
//
// [LevelState] is no rule of the API. It is the state Shoutrrr gives a ping
// for a message's level, kept here so that both services map levels alike.
//
// Upstream documentation: https://healthchecks.io/docs/http_api/
package hcping

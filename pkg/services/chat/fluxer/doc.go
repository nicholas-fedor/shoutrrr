// Package fluxer sends messages to a channel of a Fluxer instance through a
// webhook. It works with the instance that Fluxer runs at fluxer.com and with
// a self-hosted one.
//
// # URL Format
//
// The service URL is the webhook URL that Fluxer shows, with the service's
// scheme in place of https:
//
//	fluxer://host[:port][/basepath]/webhooks/webhook_id/token[?query]
//
// The base path is the path of the instance's API, which is /api on most
// instances. Requests name the API version v1, under which Fluxer documents
// every path, unless the base path already ends with a version.
//
// # Query Parameters
//
//   - title: the first line of the message.
//   - username: a name shown for each message in place of the webhook's own.
//   - avatar: the URL of an avatar shown for each message.
//   - thread_id: the ID of a thread in the webhook's channel to post in.
//   - disabletls: send over HTTP instead of HTTPS.
//   - skiptlsverify: skip TLS certificate verification.
//
// # Messages
//
// The title and the message are posted as the message's content, which Fluxer
// shows as Markdown. Fluxer takes at least 4000 UTF-16 code units of content
// from a webhook. A longer text is posted as several messages, split at spaces
// and line breaks where it can be.
//
// A mention in the text notifies no one. Fluxer notifies only the mentions a
// webhook message allows. The service allows none.
//
// # Errors
//
// A status other than success fails the send with [ErrUnexpectedStatus]. The
// error names the status, Fluxer's error code, and the fields that failed
// validation, as in "400 Bad Request: INVALID_FORM_BODY (content:
// CONTENT_EXCEEDS_MAX_LENGTH)".
//
// # Example
//
//	fluxer://fluxer.com/api/webhooks/1447000000000000000/TOKEN
//	fluxer://chat.example.com/api/webhooks/1447000000000000000/TOKEN?title=Backup
//	fluxer://chat.example.com:8080/api/webhooks/1447000000000000000/TOKEN?disabletls=Yes
//
// Upstream documentation: https://docs.fluxer.com/http-api/webhooks/
package fluxer

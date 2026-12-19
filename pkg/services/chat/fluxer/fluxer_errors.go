package fluxer

import "errors"

// Errors returned when reading the configuration or sending.
var (
	// ErrInvalidWebhookPath indicates a service URL whose path does not end
	// with /webhooks, a webhook ID, and a token.
	ErrInvalidWebhookPath = errors.New("path does not end with /webhooks, a webhook ID, and a token")

	// ErrHostMissing indicates a config without the host of a Fluxer instance.
	ErrHostMissing = errors.New("host missing from config")

	// ErrInvalidWebhookID indicates a webhook ID that is not a snowflake, a
	// number of up to 64 bits written in decimal.
	ErrInvalidWebhookID = errors.New("webhook ID is not a snowflake")

	// ErrInvalidThreadID indicates a thread ID that is not a snowflake.
	ErrInvalidThreadID = errors.New("thread ID is not a snowflake")

	// ErrMessageMissing indicates a send with neither a title nor a line of
	// text. Fluxer refuses a message without content.
	ErrMessageMissing = errors.New("no title or message to send")

	// ErrUnexpectedStatus indicates that Fluxer answered a request with a
	// status other than success.
	ErrUnexpectedStatus = errors.New("server returned unexpected status")
)

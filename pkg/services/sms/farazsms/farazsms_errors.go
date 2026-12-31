package farazsms

import "errors"

// Error definitions for the Faraz SMS service.
var (
	// ErrSendFailed indicates a failure in sending the SMS via Faraz SMS.
	ErrSendFailed = errors.New("failed to send SMS via Faraz SMS")
)

// Static errors for configuration validation.
var (
	// ErrAPIKeyMissing indicates a config without an API key.
	ErrAPIKeyMissing = errors.New("API key missing from config")
	// ErrLineNumberMissing indicates a config without a sender line number.
	ErrLineNumberMissing = errors.New("line number missing from config")
	// ErrRecipientsMissing indicates a config without recipient phone numbers.
	ErrRecipientsMissing = errors.New("recipient phone number(s) missing from config")
	// ErrInvalidNumberFormat indicates a number format other than english or persian.
	ErrInvalidNumberFormat = errors.New("number format must be english or persian")
	// ErrMessageMissing indicates a send without a title or message.
	ErrMessageMissing = errors.New("message body is empty")
)

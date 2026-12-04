package signal

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"strconv"
)

// sendMessagePayload is the JSON body posted to POST /v2/send.
type sendMessagePayload struct {
	// NotifySelf is false to keep the sender's own devices from being
	// notified, and left out otherwise.
	NotifySelf *bool `json:"notify_self,omitzero"`
	// Message is the message body, with the title before it.
	Message string `json:"message"`
	// Number is the source phone number.
	Number string `json:"number"`
	// TextMode is normal or styled, left out for the server default.
	TextMode string `json:"text_mode,omitempty"`
	// Recipients lists the phone numbers, group IDs, and usernames to send to.
	Recipients []string `json:"recipients"`
	// Base64Attachments holds the attachments as base64 or data: URIs, left
	// out when empty.
	Base64Attachments []string `json:"base64_attachments,omitempty"`
}

// sendErrorResponse is the error body from a failed send.
type sendErrorResponse struct {
	// Error describes the failure.
	Error string `json:"error"`
	// Account is the account the failure concerns, left out when none.
	Account string `json:"account,omitempty"`
	// ChallengeTokens lists the tokens of the challenges, such as a captcha,
	// that Signal requires before more messages are sent.
	ChallengeTokens []string `json:"challenge_tokens,omitempty"`
}

// sendResult is one signal-cli send in a successful /v2/send response.
type sendResult struct {
	// Timestamp is the time the message was sent, or nil when the response has none.
	Timestamp *timestamp `json:"timestamp"`
	// Errors lists the recipients the send could not reach.
	Errors *sendResultErrors `json:"errors,omitzero"`
}

// sendResults are the send results of a successful /v2/send response: an
// array with one result per signal-cli send, or a single result object.
type sendResults []sendResult

// sendResultErrors holds the failures of a send result.
type sendResultErrors struct {
	// Recipients lists each recipient the send could not reach.
	Recipients []recipientFailure `json:"recipients,omitempty"`
}

// recipientFailure is a recipient a send could not reach, identified by
// number, username, or UUID.
type recipientFailure struct {
	// Username is the recipient's Signal username, without the u: prefix.
	Username string `json:"username,omitempty"`
	// Number is the recipient's phone number.
	Number string `json:"number,omitempty"`
	// UUID is the recipient's Signal account ID.
	UUID string `json:"uuid,omitempty"`
	// Reason is the signal-cli result type, such as UNREGISTERED_FAILURE.
	Reason string `json:"reason,omitempty"`
}

// timestamp is a send time in milliseconds since the Unix epoch, which the
// API writes as a quoted number.
type timestamp int64

// UnmarshalJSONFrom reads a timestamp from a quoted or plain JSON number.
//
// Parameters:
//   - dec: the decoder positioned at the timestamp.
//
// Returns:
//   - error: when the value is not an integer.
func (ts *timestamp) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	token, err := dec.ReadToken()
	if err != nil {
		return fmt.Errorf("decoding timestamp: %w", err)
	}

	// A string token gives its unescaped text, and any other token its raw
	// text, which only a number parses from.
	text := token.String()

	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return fmt.Errorf("parsing timestamp %q: %w", text, err)
	}

	*ts = timestamp(n)

	return nil
}

// UnmarshalJSONFrom reads the send results from an array of results or from a
// single result object.
//
// Parameters:
//   - dec: the decoder positioned at the results.
//
// Returns:
//   - error: when the value is neither form.
func (r *sendResults) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	if dec.PeekKind() == jsontext.KindBeginObject {
		var result sendResult
		if err := json.UnmarshalDecode(dec, &result); err != nil {
			return err //nolint:wrapcheck // json wraps its own errors with their location.
		}

		*r = sendResults{result}

		return nil
	}

	return json.UnmarshalDecode(dec, (*[]sendResult)(r)) //nolint:wrapcheck // json wraps its own errors with their location.
}

// describe names the recipient by number, username, or UUID, with the
// failure reason.
//
// Returns:
//   - string: the recipient and reason, such as "+15551234567 (UNREGISTERED_FAILURE)".
func (f recipientFailure) describe() string {
	recipient := f.Number
	if recipient == "" {
		recipient = f.Username
	}

	if recipient == "" {
		recipient = f.UUID
	}

	return recipient + " (" + f.Reason + ")"
}

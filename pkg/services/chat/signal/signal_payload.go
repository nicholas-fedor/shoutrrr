package signal

import (
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/msgtext"
)

// createPayload builds the JSON payload for POST /v2/send.
//
// Parameters:
//   - message: the message text
//   - config: the service configuration
//
// Returns:
//   - sendMessagePayload: the payload struct to be sent
func createPayload(message string, config *Config) sendMessagePayload {
	payload := sendMessagePayload{
		Message:           composeMessage(config.Title, message, config.TextMode == TextModeStyled),
		Number:            config.Source,
		Recipients:        apiRecipients(config.Recipients),
		Base64Attachments: parseAttachments(config.Attachments),
		TextMode:          config.TextMode.payloadValue(),
	}

	if !config.NotifySelf {
		payload.NotifySelf = new(false)
	}

	return payload
}

// composeMessage prepends an optional title to the message body.
//
// Parameters:
//   - title: the optional title
//   - message: the message body
//   - styled: whether styled markup should wrap the title
//
// Returns:
//   - string: the composed message
func composeMessage(title, message string, styled bool) string {
	if title != "" && styled {
		title = "**" + title + "**"
	}

	return msgtext.Titled(title, message)
}

// apiRecipients maps URL recipients to REST API recipient strings.
//
// Usernames keep the u: prefix in the URL and drop it in the payload. Without
// a username, the recipients themselves are returned. It never writes to the
// recipients.
//
// Parameters:
//   - recipients: parsed URL recipients
//
// Returns:
//   - []string: recipients suitable for POST /v2/send
func apiRecipients(recipients []string) []string {
	var out []string

	for i, recipient := range recipients {
		rest, ok := strings.CutPrefix(recipient, usernamePrefix)
		if !ok || rest == "" {
			if out != nil {
				out[i] = recipient
			}

			continue
		}

		if out == nil {
			out = make([]string, len(recipients))
			copy(out, recipients[:i])
		}

		out[i] = rest
	}

	if out == nil {
		return recipients
	}

	return out
}

// parseAttachments splits a config attachments value into API attachment strings.
//
// Parameters:
//   - raw: comma-separated raw base64, or a single data URI
//
// Returns:
//   - []string: attachment entries, or nil when empty
func parseAttachments(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}

	if strings.Contains(raw, "data:") {
		return []string{raw}
	}

	parts := strings.Split(raw, ",")
	attachments := make([]string, 0, len(parts))

	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			attachments = append(attachments, part)
		}
	}

	if len(attachments) == 0 {
		return nil
	}

	return attachments
}

package fluxer

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/httpbody"
	"github.com/nicholas-fedor/shoutrrr/internal/jsonopts"
	"github.com/nicholas-fedor/shoutrrr/internal/redact"
)

// webhookPayload is the body of a request that executes a webhook.
type webhookPayload struct {
	// Content is the message's text.
	Content string `json:"content"`
	// Username is a name for this message only. It is left out to keep the
	// webhook's own name.
	Username string `json:"username,omitzero"`
	// AvatarURL is an avatar for this message only. It is left out to keep the
	// webhook's own avatar.
	AvatarURL string `json:"avatar_url,omitzero"` //nolint:tagliatelle // Fluxer names the field.
}

// errorBody is the body of an error reply.
type errorBody struct {
	// Code is Fluxer's stable error code, such as UNKNOWN_WEBHOOK.
	Code string `json:"code"`
	// Errors holds the request fields that failed validation, as raw JSON. A
	// value of another shape then does not hide the code.
	Errors jsontext.Value `json:"errors"`
}

// fieldError is one request field that failed validation.
type fieldError struct {
	// Path is the field as a dotted path, such as embeds.0.title.
	Path string `json:"path"`
	// Code is the validation error code, such as CONTENT_EXCEEDS_MAX_LENGTH.
	Code string `json:"code"`
}

// Parts of an encoded payload.
const (
	// payloadContent starts a payload, up to the content.
	payloadContent = `{"content":`
	// payloadUsername comes before the username.
	payloadUsername = `,"username":`
	// payloadAvatarURL comes before the avatar URL.
	payloadAvatarURL = `,"avatar_url":`
	// payloadRoom is the room for a payload's member names, quotes, and braces.
	payloadRoom = len(payloadContent) + len(payloadUsername) + len(payloadAvatarURL) + len(`""""""}`)
	// payloadEscapeShare is the share of the text that the buffer adds as room
	// for escapes, one byte for every 16.
	payloadEscapeShare = 16
)

// Limits on what an error quotes from a reply.
const (
	// maxFieldErrors is the most failed fields an error names.
	maxFieldErrors = 5
	// maxNameLength is the most bytes of an error code or a field path that an
	// error quotes.
	maxNameLength = 64
)

// encode returns the payload as JSON.
//
// The bytes are the ones json.Marshal writes for the payload with the
// library's JSON options. Writing them here keeps the payload off the heap.
//
// Returns:
//   - []byte: the JSON object.
func (p *webhookPayload) encode() []byte {
	// Text with more escapes than the room allows for grows the buffer.
	text := len(p.Content) + len(p.Username) + len(p.AvatarURL)
	buf := append(make([]byte, 0, payloadRoom+text+text/payloadEscapeShare), payloadContent...)

	//nolint:errcheck // An invalid byte is written as U+FFFD, as json.Marshal writes it here.
	buf, _ = jsontext.AppendQuote(buf, p.Content)

	if p.Username != "" {
		buf = append(buf, payloadUsername...)

		//nolint:errcheck // An invalid byte is written as U+FFFD, as json.Marshal writes it here.
		buf, _ = jsontext.AppendQuote(buf, p.Username)
	}

	if p.AvatarURL != "" {
		buf = append(buf, payloadAvatarURL...)

		//nolint:errcheck // An invalid byte is written as U+FFFD, as json.Marshal writes it here.
		buf, _ = jsontext.AppendQuote(buf, p.AvatarURL)
	}

	return append(buf, '}')
}

// reason returns what the error body says went wrong, as Fluxer's error code
// followed by up to five failed fields with their validation codes.
//
// The reason quotes only codes and field paths. Fluxer's messages are written
// in the locale of the request and may repeat values of the request.
//
// Returns:
//   - string: the reason, such as "INVALID_FORM_BODY (content:
//     CONTENT_EXCEEDS_MAX_LENGTH)". It is empty for a body without a code or a
//     failed field.
func (b *errorBody) reason() string {
	var reason strings.Builder

	if isName(b.Code) {
		reason.WriteString(b.Code)
	}

	// A value that is not a list names no failed field.
	var entries []jsontext.Value
	if len(b.Errors) == 0 || json.Unmarshal(b.Errors, &entries, jsonopts.Default) != nil {
		return reason.String()
	}

	var field fieldError

	named := 0

	for _, entry := range entries {
		if named == maxFieldErrors {
			break
		}

		field = fieldError{Path: "", Code: ""}

		// Each entry is decoded by itself. A malformed one is then skipped
		// without hiding the others.
		if json.Unmarshal(entry, &field, jsonopts.Default) != nil || !isName(field.Path) {
			continue
		}

		switch {
		case named > 0:
			reason.WriteString(", ")
		case reason.Len() > 0:
			reason.WriteString(" (")
		default:
			reason.WriteString("(")
		}

		reason.WriteString(field.Path)

		if isName(field.Code) {
			reason.WriteString(": ")
			reason.WriteString(field.Code)
		}

		named++
	}

	if named > 0 {
		reason.WriteString(")")
	}

	return reason.String()
}

// statusError returns the error for a reply whose status is not a success.
//
// Parameters:
//   - req: the request to the webhook URL, whose path ends with the token.
//   - res: the reply. Its body is read for Fluxer's error.
//
// Returns:
//   - error: an error wrapping [ErrUnexpectedStatus] that names the status and
//     the reason the reply gives, without the credentials of the request. A
//     reply that is not Fluxer's error JSON, or that cannot be read, gives the
//     status alone.
func statusError(req *http.Request, res *http.Response) error {
	var body errorBody

	// The status decides the outcome. A reply that cannot be decoded changes
	// only what the error can quote.
	if httpbody.DecodeJSON(res.Body, &body) == nil {
		// A webhook token has the form of a code, so a reply can repeat it as one.
		_, token, _ := strings.CutLast(req.URL.Path, "/")
		if reason := redact.ServerText(body.reason(), req, token); reason != "" {
			return fmt.Errorf("%w: %s: %s", ErrUnexpectedStatus, redact.Status(res.StatusCode), reason)
		}
	}

	return fmt.Errorf("%w: %s", ErrUnexpectedStatus, redact.Status(res.StatusCode))
}

// isName reports whether text is safe to quote as an error code or a field
// path. Such a name holds ASCII letters, digits, underscores, dots, and
// hyphens, and is at most 64 bytes long.
//
// Parameters:
//   - text: the text from a reply.
//
// Returns:
//   - bool: whether text is such a name.
func isName(text string) bool {
	if text == "" || len(text) > maxNameLength {
		return false
	}

	for i := range len(text) {
		char := text[i]

		switch {
		case char >= 'a' && char <= 'z', char >= 'A' && char <= 'Z', char >= '0' && char <= '9':
		case char == '_', char == '.', char == '-':
		default:
			return false
		}
	}

	return true
}

package smtp

import (
	"bytes"
	"encoding/base64"
	"errors"
	"net/smtp"
	"net/textproto"
	"slices"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/redact"
)

// recordedAuth is an [smtp.Auth] that keeps the responses it gives, so an error can
// leave them out.
type recordedAuth struct {
	smtp.Auth

	// responses holds each response that is not empty, in the order the client sent
	// them. The client encodes them in base64.
	responses [][]byte
	// storage holds the responses without an allocation for each. Its length is the
	// most that a login takes, which is a username and a password.
	storage [2][]byte
}

// Limits on the search for the login in a reply.
const (
	// cutMark ends the text of a reply that [redact.ServerText] has cut.
	cutMark = " [...]"
	// maxReplyText is the size in bytes up to which an error shows a reply. A line of a
	// reply holds at most 512 bytes, so a real reply is far smaller.
	maxReplyText = 64 << 10
	// minPartSize is the length from which a part of a sent value is removed from a
	// reply. Shorter parts give away too little, and ordinary words would match them.
	minPartSize = 6
)

// Next gives the response to a challenge and keeps it. A server that asks for a third
// response is refused, because some mechanisms would answer it without end.
//
// Parameters:
//   - fromServer: the decoded challenge.
//   - more: whether the server expects a response.
//
// Returns:
//   - []byte: the response, which is nil when the exchange is over.
//   - error: an error for a third response, or the error of the mechanism.
func (a *recordedAuth) Next(fromServer []byte, more bool) ([]byte, error) {
	if more && len(a.responses) == len(a.storage) {
		return nil, errUnexpectedServerChallenge
	}

	response, err := a.Auth.Next(fromServer, more)
	if len(response) > 0 {
		a.responses = append(a.responses, response)
	}

	return response, err //nolint:wrapcheck // The mechanism's own error is the result.
}

// Start begins the exchange and keeps the initial response.
//
// Parameters:
//   - server: the server's name, TLS state and mechanisms.
//
// Returns:
//   - string: the name of the mechanism.
//   - []byte: the initial response, which is empty for a mechanism without one.
//   - error: the error of the mechanism, such as for a connection without TLS.
func (a *recordedAuth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	name, response, err := a.Auth.Start(server)

	a.responses = a.storage[:0]
	if len(response) > 0 {
		a.responses = append(a.responses, response)
	}

	return name, response, err //nolint:wrapcheck // The mechanism's own error is the result.
}

// replyError removes the login from an error that holds a server's reply. It also puts
// the reply on one line and cuts it to 500 characters.
//
// A server can repeat the command it refuses, whole or shortened, or name the password
// in its own words. The rest of the reply stays, because it says what went wrong. A
// server knows the login, so it can still write it in a form that is not recognized,
// such as with other characters in between.
//
// Parameters:
//   - err: the error of an SMTP command, which may be nil.
//   - responses: the responses that authentication has sent so far, or nil before it.
//
// Returns:
//   - error: a *textproto.Error with the same code for a refused command, or a
//     textproto.ProtocolError for a malformed reply. Any other error is returned as it
//     is, because it holds no reply.
func (c *Config) replyError(err error, responses [][]byte) error {
	if refused, ok := errors.AsType[*textproto.Error](err); ok {
		return &textproto.Error{Code: refused.Code, Msg: c.replyText(refused.Msg, responses)}
	}

	if malformed, ok := errors.AsType[textproto.ProtocolError](err); ok {
		return textproto.ProtocolError(c.replyText(string(malformed), responses)) //nolint:wrapcheck // The conversion makes a new error.
	}

	return err
}

// replyText removes the login from the text of a server's reply. It leaves out the
// whole text when that is larger than 64 KiB.
//
// Parameters:
//   - text: the text.
//   - responses: the responses that authentication has sent so far.
//
// Returns:
//   - string: the text on one line of at most 500 characters.
func (c *Config) replyText(text string, responses [][]byte) string {
	// The search for the login is slow in a large text. The deadline of the send does
	// not stop it.
	if len(text) > maxReplyText {
		return "the reply is too long to show"
	}

	// sent lists the generated values, whose parts match no ordinary words. A password
	// that a user chose can hold such words, so only whole copies of it are removed.
	sent := make([]string, 0, len(responses)+1)

	for _, response := range responses {
		sent = append(sent, base64.StdEncoding.EncodeToString(response))

		// A weak password can be guessed from the challenge and the digest, which
		// follows the username.
		if c.Auth == AuthTypes.CRAMMD5 {
			sent = append(sent, string(response[bytes.LastIndexByte(response, ' ')+1:]))
		}
	}

	// A line of a reply holds at most 512 bytes, so a server has to shorten or split a
	// long access token.
	if c.Auth == AuthTypes.OAuth2 {
		sent = append(sent, c.Password)
	}

	// The error for a malformed reply quotes it as a Go string.
	quoted := strconv.Quote(c.Password)
	credentials := append([]string{c.Password, quoted[1 : len(quoted)-1]}, sent...)

	// A sent value can be too short for the search for parts, which ignores the letter
	// case.
	for _, value := range sent {
		credentials = append(credentials, strings.ToUpper(value), strings.ToLower(value))
	}

	// A server that breaks lines at a fixed length can break one inside a credential.
	// Joining the lines puts the credential together again.
	joined := strings.ReplaceAll(text, "\n", "")
	if slices.ContainsFunc(credentials, func(credential string) bool {
		return strings.Count(joined, credential) > strings.Count(text, credential)
	}) {
		text = joined
	}

	// Whole credentials go first. A part of a response can also occur inside the
	// password, and the rest of the password would then stay. This also cuts the text,
	// so the slower search for parts does not run on a whole reply.
	text = redact.ServerText(text, nil, credentials...)

	// A placeholder can be longer than the part it replaces, so the text is cut again.
	return redact.ServerText(removeParts(text, sent), nil)
}

// removeParts replaces each part of a sent value in text that has at least 6
// characters. A server can shorten what it repeats or write it in upper case. A
// shorter part goes too when it is at the end of a text that was cut, because the cut
// can have shortened it.
//
// Parameters:
//   - text: the text of a reply.
//   - sent: the values to look for, such as the responses in base64.
//
// Returns:
//   - string: the text with a placeholder for each part.
func removeParts(text string, sent []string) string {
	lowered := strings.ToLower(strings.Join(sent, ""))

	var cleaned strings.Builder

	for text != "" {
		// size ends up one byte past the longest part at the start of text.
		size := minPartSize
		for size <= len(text) && strings.Contains(lowered, strings.ToLower(text[:size])) {
			size++
		}

		if size == minPartSize {
			cleaned.WriteByte(text[0])
			text = text[1:]

			continue
		}

		cleaned.WriteString(redact.Placeholder)

		text = text[size-1:]
	}

	kept, cut := strings.CutSuffix(cleaned.String(), cutMark)
	if !cut {
		return kept
	}

	// Every value contains an empty tail, which ends the loop.
	tail := kept[max(0, len(kept)-minPartSize+1):]
	for !strings.Contains(lowered, strings.ToLower(tail)) {
		tail = tail[1:]
	}

	return strings.TrimSuffix(kept, tail) + cutMark
}

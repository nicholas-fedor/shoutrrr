package smtp

import (
	"bytes"
	"encoding/base64"
	"errors"
	"net/smtp"
	"net/textproto"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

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
	// maxReplyText is the size in bytes up to which an error shows a reply. A line of a
	// reply holds at most 512 bytes, so this is enough for 32 full lines.
	maxReplyText = 16 << 10
	// maxSearch limits the size of a reply times the size of the login. The largest
	// reply can be searched for 24 KiB, which is twice what RFC 4954 calls enough for a
	// line of a login.
	maxSearch = maxReplyText * 24 << 10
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
		// The error quotes the reply as a Go string.
		reason, quoted, _ := strings.Cut(string(malformed), `"`)

		reply, unquoteErr := strconv.Unquote(`"` + quoted)
		if unquoteErr != nil {
			return textproto.ProtocolError(c.replyText(string(malformed), responses)) //nolint:wrapcheck // The conversion makes a new error.
		}

		return textproto.ProtocolError(reason + strconv.Quote(c.replyText(reply, responses))) //nolint:wrapcheck // The conversion makes a new error.
	}

	return err
}

// replyText removes the login from the text of a server's reply. It leaves out the
// whole text when that is larger than 16 KiB. The limit is lower in proportion with a
// login of more than 24 KiB.
//
// Parameters:
//   - text: the text.
//   - responses: the responses that authentication has sent so far.
//
// Returns:
//   - string: the text on one line of at most 500 characters.
func (c *Config) replyText(text string, responses [][]byte) string {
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

	size := 0
	for _, value := range sent {
		size += len(value)
	}

	// The search compares the whole text with the whole login. The deadline of the send
	// does not stop it.
	if len(text) > maxReplyText || int64(len(text))*int64(size) > maxSearch {
		return "the reply is too long to be searched for the login"
	}

	// The login is removed before the text is cut, because the cut can leave a part that
	// is too short to be recognized.
	return redact.ServerText(text, nil, slices.Concat([]string{c.Password}, sent, c.spellings(text, sent))...)
}

// spellings finds the login in the text of a server's reply. That covers each copy of the
// password or of a sent value, and each part of a sent value that has at least 6
// characters.
//
// A server can break a line anywhere, so white space and unprintable characters do not
// matter. It can also shorten a sent value or write it in upper case.
//
// Parameters:
//   - text: the text.
//   - sent: the values that authentication has sent, such as the responses in base64.
//
// Returns:
//   - []string: each copy and part as text spells it. Those that overlap are one.
func (c *Config) spellings(text string, sent []string) []string {
	solid, offsets := withoutSpace(text)
	lowered := lowerASCII(solid)

	// ServerText finds the escaped password too, but not where a part covers its start.
	passwords := []string{c.Password, url.QueryEscape(c.Password), url.PathEscape(c.Password)}
	for i, password := range passwords {
		passwords[i], _ = withoutSpace(password)
	}

	partial := make([]string, 0, len(sent))

	for _, response := range sent {
		value, _ := withoutSpace(response)
		partial = append(partial, lowerASCII(value))
	}

	// spans holds where each match starts and ends in solid.
	var spans [][2]int

	// A part is not looked for inside another one, which ends at partEnd.
	partEnd := 0

	for start := range len(solid) {
		size := 0

		for _, value := range passwords {
			if strings.HasPrefix(solid[start:], value) {
				size = max(size, len(value))
			}
		}

		if start >= partEnd {
			for _, value := range partial {
				partEnd = max(partEnd, start+partSize(lowered[start:], value))
			}

			size = max(size, partEnd-start)
		}

		if size == 0 {
			continue
		}

		if last := len(spans) - 1; last >= 0 && start < spans[last][1] {
			spans[last][1] = max(spans[last][1], start+size)
		} else {
			spans = append(spans, [2]int{start, start + size})
		}
	}

	found := make([]string, 0, len(spans))
	for _, span := range spans {
		found = append(found, text[offsets[span[0]]:offsets[span[1]-1]+1])
	}

	return found
}

// partSize finds a part of value at the start of text.
//
// Parameters:
//   - text: the text.
//   - value: the value.
//
// Returns:
//   - int: the size of the longest part, which is 0 when it has fewer than 6 characters
//     and is not the whole value.
func partSize(text, value string) int {
	if len(value) < minPartSize {
		if strings.HasPrefix(text, value) {
			return len(value)
		}

		return 0
	}

	size := 0
	for next := minPartSize; next <= len(text) && strings.Contains(value, text[:next]); next++ {
		size = next
	}

	return size
}

// withoutSpace leaves out what [redact.ServerText] shows as a space, which is white space,
// unprintable characters and invalid bytes.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - string: the rest of the text.
//   - []int: where each byte of it is in text.
func withoutSpace(text string) (string, []int) {
	solid := make([]byte, 0, len(text))
	offsets := make([]int, 0, len(text))

	for start, char := range text {
		if char == ' ' || char == utf8.RuneError || !unicode.IsPrint(char) {
			continue
		}

		for offset := start; offset < start+utf8.RuneLen(char); offset++ {
			solid = append(solid, text[offset])
			offsets = append(offsets, offset)
		}
	}

	return string(solid), offsets
}

// lowerASCII writes the ASCII letters of text in lower case. The size of the text stays
// the same, which other letters could change.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - string: the text in lower case.
func lowerASCII(text string) string {
	lowered := []byte(text)
	for i, char := range lowered {
		if 'A' <= char && char <= 'Z' {
			lowered[i] = char - 'A' + 'a'
		}
	}

	return string(lowered)
}

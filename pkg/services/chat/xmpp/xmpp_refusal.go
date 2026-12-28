package xmpp

import (
	"cmp"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"strings"

	"mellium.im/sasl"
	"mellium.im/xmpp/stanza"
	"mellium.im/xmpp/stream"

	"github.com/nicholas-fedor/shoutrrr/internal/redact"
)

// xmlError is an error that a server sent as an XML element. The library's own type for
// a refused login is internal, so it can only be recognized by its element.
type xmlError interface {
	error
	// TokenReader returns the tokens of the element.
	TokenReader() xml.TokenReader
}

// credentials holds what a session sent to log in, so an error can leave it out.
type credentials struct {
	// password is the password of the login.
	password string
	// messages holds the messages of the login before their encoding in base64.
	messages [][]byte
}

// loginError prepares the error of a failed login, which includes opening the stream
// and binding a resource. A refused login is marked with [ErrAuthenticationFailed].
//
// Parameters:
//   - err: the library's error.
//
// Returns:
//   - error: the error without the credentials.
func (c *credentials) loginError(err error) error {
	// This comes first, because any use of the nil pointer that it replaces would panic.
	err = c.serverError(err)

	if reason, refused := c.saslRefusal(err); refused {
		return fmt.Errorf("%w: %w", ErrAuthenticationFailed, redact.WithMessage(err, reason))
	}

	//nolint:exhaustruct_v5 // Only the condition is compared.
	if errors.Is(err, stream.NotAuthorized) || errors.Is(err, stanza.Error{Condition: stanza.NotAuthorized}) {
		return fmt.Errorf("%w: %w", ErrAuthenticationFailed, err)
	}

	return fmt.Errorf("negotiating XMPP session: %w", err)
}

// record makes a mechanism keep the messages it sends, which hold the password or a
// proof of it.
//
// Parameters:
//   - mechanism: the SASL mechanism.
//
// Returns:
//   - sasl.Mechanism: the mechanism that keeps its messages.
func (c *credentials) record(mechanism sasl.Mechanism) sasl.Mechanism {
	start, next := mechanism.Start, mechanism.Next

	mechanism.Start = func(negotiator *sasl.Negotiator) (bool, []byte, any, error) {
		more, message, cache, err := start(negotiator)
		c.messages = append(c.messages, message)

		return more, message, cache, err
	}
	mechanism.Next = func(negotiator *sasl.Negotiator, challenge []byte, data any) (bool, []byte, any, error) {
		more, message, cache, err := next(negotiator, challenge, data)
		c.messages = append(c.messages, message)

		return more, message, cache, err
	}

	return mechanism
}

// saslRefusal reads the reason of a server that refuses the login.
//
// Parameters:
//   - err: the library's error.
//
// Returns:
//   - string: the server's own text without the credentials, or the name of the SASL
//     condition when nothing of the text can be shown.
//   - bool: true when err is such a refusal, whatever its condition.
func (c *credentials) saslRefusal(err error) (string, bool) {
	refusal, ok := errors.AsType[xmlError](err)
	if !ok {
		return "", false
	}

	var failure struct {
		XMLName   xml.Name `xml:"urn:ietf:params:xml:ns:xmpp-sasl failure"`
		Condition struct {
			XMLName xml.Name `xml:""`
		} `xml:",any"`
		Text string `xml:"text"`
	}

	// Stanza and stream errors have another element, which does not decode.
	if xml.NewTokenDecoder(refusal.TokenReader()).Decode(&failure) != nil {
		return "", false
	}

	// The library drops a condition that RFC 6120 does not define.
	return cmp.Or(redact.ServerText(failure.Text, nil, c.secrets()...), failure.Condition.XMLName.Local, "unknown reason"), true
}

// secrets lists what an error leaves out.
//
// Parameters:
//   - passwords: the passwords to leave out besides that of the login.
//
// Returns:
//   - []string: the spellings of each password with the form of each message that the
//     server received and the proof in it, which is empty for a message without one.
func (c *credentials) secrets(passwords ...string) []string {
	secrets := xmlSpellings(c.password)

	for _, password := range passwords {
		secrets = append(secrets, xmlSpellings(password)...)
	}

	for _, message := range c.messages {
		// A weak password can be guessed from the proof of SCRAM, because the server
		// gives the salt to everyone who starts a login.
		_, proof, _ := strings.Cut(string(message), ",p=")

		secrets = append(secrets, base64.StdEncoding.EncodeToString(message), proof)
	}

	return secrets
}

// serverError removes credentials from the server's own text in an error. It also puts
// that text on one line and cuts it to 500 characters.
//
// Only that text is searched. A password can be an ordinary word that the library uses
// too. The text of a stream error is not part of the message.
//
// Parameters:
//   - err: the library's error, which may be nil.
//   - passwords: other passwords that the server knows, such as that of a room.
//
// Returns:
//   - error: a [stanza.Error] without the credentials for a stanza error. An error in the
//     server's XML leaves out the names that it quotes, because a password with "<" or "&"
//     can be read as one. Any other error is returned as it is.
func (c *credentials) serverError(err error, passwords ...string) error {
	if malformed, ok := errors.AsType[*xml.SyntaxError](err); ok {
		// The parser quotes the server only after one of these characters.
		quote := strings.IndexAny(malformed.Msg, "<&:")
		if quote < 0 {
			return err
		}

		reason := strings.TrimRight(malformed.Msg[:quote], " ") + " " + redact.Placeholder

		return redact.WithMessage(err, strings.Replace(err.Error(), malformed.Msg, reason, 1))
	}

	refusal, ok := stanzaError(err)
	if !ok {
		return err
	}

	secrets := c.secrets(passwords...)
	texts := make(map[string]string, len(refusal.Text))

	for lang, text := range refusal.Text {
		// Without any text, the message of the error is its condition.
		if text = redact.ServerText(text, nil, secrets...); text != "" {
			texts[lang] = text
		}
	}

	refusal.Text = texts

	return refusal
}

// stanzaError finds the stanza error in an error. The library's answer to binding a
// resource holds a pointer, which is nil when the server gives no reason.
//
// Parameters:
//   - err: the library's error, which may be nil.
//
// Returns:
//   - stanza.Error: the stanza error, with the condition undefined-condition for a nil
//     pointer.
//   - bool: true when err has a stanza error.
func stanzaError(err error) (stanza.Error, bool) {
	if refusal, ok := errors.AsType[stanza.Error](err); ok {
		return refusal, true
	}

	refusal, refused := errors.AsType[*stanza.Error](err)
	if refused && refusal != nil {
		return *refusal, true
	}

	//nolint:exhaustruct_v5 // The server gave nothing else.
	return stanza.Error{Condition: stanza.UndefinedCondition}, refused
}

// xmlSpellings lists how a password can appear in the decoded text of a server.
//
// Parameters:
//   - password: the password, which may be empty.
//
// Returns:
//   - []string: the password itself, its escaped forms for a server that escapes it twice,
//     and what the parser reads for a server that does not escape it.
func xmlSpellings(password string) []string {
	var escaped strings.Builder

	_ = xml.EscapeText(&escaped, []byte(password)) //nolint:errcheck // A builder does not fail.

	named := strings.NewReplacer("&#34;", "&quot;", "&#39;", "&apos;").Replace(escaped.String())

	var read string

	// A password that is not well-formed makes the server's whole reply unreadable.
	_ = xml.Unmarshal([]byte("<text>"+password+"</text>"), &read) //nolint:errcheck // Nothing is read then.

	return []string{password, escaped.String(), named, read}
}

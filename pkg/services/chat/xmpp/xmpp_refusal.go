package xmpp

import (
	"cmp"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"regexp"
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

// referencePattern matches a complete character or entity reference, such as "&#39;" or
// "&quot;". The query of a URL can hold the start of one, as in "?a=1&section=2".
var referencePattern = regexp.MustCompile(`&(?:#\d+|#[xX][0-9A-Fa-f]+|[A-Za-z][A-Za-z0-9]*);`)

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
//     condition when nothing of the text can be shown. It is undefined-condition
//     without either.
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
	return cmp.Or(serverText(failure.Text, c.secrets()), failure.Condition.XMLName.Local, string(stanza.UndefinedCondition)), true
}

// secrets lists what an error leaves out.
//
// Parameters:
//   - passwords: the passwords to leave out besides that of the login.
//
// Returns:
//   - []string: the forms of each password, then each message of the login in base64
//     with its SCRAM proof, which is empty for a message without one.
func (c *credentials) secrets(passwords ...string) []string {
	secrets := passwordForms(c.password)

	for _, password := range passwords {
		secrets = append(secrets, passwordForms(password)...)
	}

	for _, message := range c.messages {
		// A weak password can be guessed from the proof of SCRAM, because the server
		// gives the salt to everyone who starts a login.
		_, proof, _ := strings.Cut(string(message), ",p=")

		secrets = append(secrets, base64.StdEncoding.EncodeToString(message), proof)
	}

	return secrets
}

// serverError removes credentials from the server's own text in an error.
//
// Only that text is searched. A password can be an ordinary word that the library uses
// too. The text of a stream error is not part of the message.
//
// Parameters:
//   - err: the library's error, which may be nil.
//   - passwords: other passwords that the server knows, such as that of a room.
//
// Returns:
//   - error: a [stanza.Error] without the credentials for a stanza error. An error of the
//     XML parser leaves out what it quotes from the server. Any other error is returned
//     as it is.
func (c *credentials) serverError(err error, passwords ...string) error {
	refusal, ok := stanzaError(err)
	if !ok {
		return parserError(err)
	}

	secrets := c.secrets(passwords...)
	texts := make(map[string]string, len(refusal.Text))

	for lang, text := range refusal.Text {
		// Without any text, the message of the error is its condition.
		if text = serverText(text, secrets); text != "" {
			texts[lang] = text
		}
	}

	refusal.Text = texts

	return refusal
}

// parserError leaves out what the XML parser quotes from the server, because it can be
// a password or a part of one.
//
// Parameters:
//   - err: the library's error, which may be nil.
//
// Returns:
//   - error: err with a placeholder for the quoted part when it is an error of the parser,
//     otherwise err as it is.
func parserError(err error) error {
	// The server's own text in a refused login can look like an error of the parser.
	if _, sent := errors.AsType[xmlError](err); sent || err == nil {
		return err
	}

	message := err.Error()

	if malformed, ok := errors.AsType[*xml.SyntaxError](err); ok {
		// The parser quotes the server only after one of these characters.
		quote := strings.IndexAny(malformed.Msg, "<&:")
		if quote < 0 {
			return err
		}

		reason := strings.TrimRight(malformed.Msg[:quote], " ") + " " + redact.Placeholder

		return redact.WithMessage(err, strings.Replace(message, malformed.Msg, reason, 1))
	}

	// The errors about the XML version and encoding have no type of their own. That of a
	// room's answer has other text before it.
	parser := strings.Index(message, "xml: ")
	if parser < 0 {
		return err
	}

	start, end := strings.Index(message[parser:], `"`), strings.LastIndex(message, `"`)
	if start < 0 {
		return err
	}

	return redact.WithMessage(err, message[:parser+start]+redact.Placeholder+message[end+1:])
}

// passwordForms lists how a password can appear in the server's text after its references
// are replaced.
//
// Parameters:
//   - password: the password, which may be empty.
//
// Returns:
//   - []string: the password itself and what the parser reads for a server that does not
//     escape it, each also with its own references replaced.
func passwordForms(password string) []string {
	var read string

	// A password that is not well-formed makes the server's whole reply unreadable.
	_ = xml.Unmarshal([]byte("<text>"+password+"</text>"), &read) //nolint:errcheck // Nothing is read then.

	// A semicolon after the password can complete a reference at its end.
	completed := func(form string) string {
		return strings.TrimSuffix(replaceReferences(form+";"), ";")
	}

	return []string{
		password, replaceReferences(password), completed(password),
		read, replaceReferences(read), completed(read),
	}
}

// replaceReferences replaces each complete character or entity reference with its
// character.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - string: the text with the characters.
func replaceReferences(text string) string {
	return referencePattern.ReplaceAllStringFunc(text, html.UnescapeString)
}

// stanzaError finds the stanza error in an error. The library's answer to binding a
// resource holds a pointer, which is nil when the server gives no reason.
//
// Parameters:
//   - err: the library's error, which may be nil.
//
// Returns:
//   - stanza.Error: a copy of the stanza error, with undefined-condition when the server
//     gives no condition.
//   - bool: true when err has a stanza error.
func stanzaError(err error) (stanza.Error, bool) {
	refusal, refused := errors.AsType[stanza.Error](err)
	if !refused {
		var bound *stanza.Error

		if bound, refused = errors.AsType[*stanza.Error](err); bound != nil {
			refusal = *bound
		}
	}

	refusal.Condition = cmp.Or(refusal.Condition, stanza.UndefinedCondition)

	return refusal, refused
}

// serverText removes credentials from the server's own text. It also puts the text on one
// line and cuts it to 500 characters.
//
// Parameters:
//   - text: the text after the parser decoded it.
//   - secrets: the credentials to leave out.
//
// Returns:
//   - string: the text, which is empty when nothing of it can be shown.
func serverText(text string, secrets []string) string {
	// A server that escapes its text twice leaves references in it, and a character has
	// several of them.
	return redact.ServerText(replaceReferences(text), nil, secrets...)
}

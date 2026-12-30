package xmpp

import (
	"cmp"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"slices"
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

// These limits bound the time that a server can take up with its text, because the search
// for a credential does not stop at the deadline of the send.
const (
	// maxEncodings is how many encodings of a text or a credential are undone to compare
	// them. Each one more can quadruple the work.
	maxEncodings = 3
	// maxText is how many bytes of text an error can come with. Longer text is not shown.
	maxText = 64 << 10
)

var (
	// controlPattern matches a reference to a character from U+0080 to U+009F. HTML reads
	// most of these numbers as other characters, such as the euro sign.
	controlPattern = regexp.MustCompile(`&#(?:0*1(?:2[89]|[345]\d)|x0*[89][0-9A-Fa-f]);`)

	// escapePattern matches a character that is encoded for a URL.
	escapePattern = regexp.MustCompile(`%[0-9A-Fa-f]{2}`)

	// headerPattern matches the start of the library's errors about the header of the
	// server's stream. Its groups are the text before and after what the server sent.
	headerPattern = regexp.MustCompile(
		`(?s)^(xmpp: stream (?:location|origin) |expected .*? got ).+( does not match previously set |: invalid-namespace)`,
	)

	// quotePattern matches the start of the errors that quote the server without a type to
	// recognize them by. They are about the XML version and encoding, the domain of an
	// address and the iteration count of SCRAM.
	quotePattern = regexp.MustCompile(`xml: |idna: invalid label |strconv\.Atoi: parsing `)

	// referencePattern matches a reference that every XML parser replaces. HTML has more,
	// and some of them need no semicolon.
	referencePattern = regexp.MustCompile(`&(?:amp|lt|gt|quot|apos|#\d+|#x[0-9A-Fa-f]+);`)

	// stanzaConditions lists the conditions of a stanza error that RFC 6120 defines.
	stanzaConditions = []stanza.Condition{
		stanza.BadRequest,
		stanza.Conflict,
		stanza.FeatureNotImplemented,
		stanza.Forbidden,
		stanza.Gone,
		stanza.InternalServerError,
		stanza.ItemNotFound,
		stanza.JIDMalformed,
		stanza.NotAcceptable,
		stanza.NotAllowed,
		stanza.NotAuthorized,
		stanza.PolicyViolation,
		stanza.RecipientUnavailable,
		stanza.Redirect,
		stanza.RegistrationRequired,
		stanza.RemoteServerNotFound,
		stanza.RemoteServerTimeout,
		stanza.ResourceConstraint,
		stanza.ServiceUnavailable,
		stanza.SubscriptionRequired,
		stanza.UndefinedCondition,
		stanza.UnexpectedRequest,
	}

	// streamConditions lists the conditions of a stream error that RFC 6120 defines.
	streamConditions = []string{
		stream.BadFormat.Err,
		stream.BadNamespacePrefix.Err,
		stream.Conflict.Err,
		stream.ConnectionTimeout.Err,
		stream.HostGone.Err,
		stream.HostUnknown.Err,
		stream.ImproperAddressing.Err,
		stream.InternalServerError.Err,
		stream.InvalidFrom.Err,
		stream.InvalidNamespace.Err,
		stream.InvalidXML.Err,
		stream.NotAuthorized.Err,
		stream.NotWellFormed.Err,
		stream.PolicyViolation.Err,
		stream.RemoteConnectionFailed.Err,
		stream.Reset.Err,
		stream.ResourceConstraint.Err,
		stream.RestrictedXML.Err,
		stream.SeeOtherHost.Err,
		stream.SystemShutdown.Err,
		stream.UndefinedCondition.Err,
		stream.UnsupportedEncoding.Err,
		stream.UnsupportedFeature.Err,
		stream.UnsupportedStanzaType.Err,
		stream.UnsupportedVersion.Err,
	}
)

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

	return fmt.Errorf("negotiating XMPP session: %w", headerError(err))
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
//   - []string: each password with its references replaced and with what the parser reads
//     when a server does not escape it, then each message of the login in base64 with its
//     SCRAM proof. Some can be empty.
func (c *credentials) secrets(passwords ...string) []string {
	passwords = append([]string{c.password}, passwords...)
	secrets := make([]string, 0, 3*len(passwords)+2*len(c.messages))

	for _, password := range passwords {
		secrets = append(secrets, password, referencePattern.ReplaceAllStringFunc(password, parseText), parseText(password))
	}

	for _, message := range c.messages {
		// A weak password can be guessed from the proof of SCRAM, because the server
		// gives the salt to everyone who starts a login.
		_, proof, _ := strings.Cut(string(message), ",p=")

		secrets = append(secrets, base64.StdEncoding.EncodeToString(message), proof)
	}

	return slices.Compact(secrets)
}

// serverError removes credentials from the server's own text in an error.
//
// Only that text is searched. A password can be an ordinary word that the library uses
// too. The text of a stream error is not part of the message. Its condition is the name of
// an element, which the server can choose freely.
//
// Parameters:
//   - err: the library's error, which may be nil.
//   - passwords: other passwords that the server knows, such as that of a room.
//
// Returns:
//   - error: a [stanza.Error] without the credentials for a stanza error. An error of a
//     parser leaves out what it quotes from the server. The message of a stream error is
//     undefined-condition when RFC 6120 does not define its condition. Any other error
//     is returned as it is.
func (c *credentials) serverError(err error, passwords ...string) error {
	refusal, ok := stanzaError(err)
	if !ok {
		ended, sent := errors.AsType[stream.Error](err)
		if sent && !slices.Contains(streamConditions, ended.Err) {
			return redact.WithMessage(err, stream.UndefinedCondition.Err)
		}

		return parserError(err)
	}

	secrets := c.secrets(passwords...)
	texts := make(map[string]string, len(refusal.Text))
	length := 0

	for lang, text := range refusal.Text {
		// The server can split a long text into many languages.
		if length += len(text); length > maxText {
			clear(texts)

			break
		}

		// Without any text, the message of the error is its condition.
		if text = serverText(text, secrets); text != "" {
			texts[lang] = text
		}
	}

	refusal.Text = texts

	return refusal
}

// headerError leaves out what the library quotes from the header of the server's stream,
// because it can be a password. The library changes the letters of an address, so a
// password cannot be recognized in it.
//
// Parameters:
//   - err: the library's error.
//
// Returns:
//   - error: err with a placeholder for the quoted part when it is an error about the
//     header, otherwise err as it is.
func headerError(err error) error {
	// The server's own text in a stanza error can look like an error about the header.
	if _, sent := errors.AsType[stanza.Error](err); sent {
		return err
	}

	message := err.Error()

	cleaned := headerPattern.ReplaceAllString(message, "${1}"+redact.Placeholder+"${2}")
	if cleaned == message {
		return err
	}

	return redact.WithMessage(err, cleaned)
}

// parserError leaves out what the parsers of XML, addresses and SCRAM challenges quote
// from the server, because it can be a password or a part of one.
//
// Parameters:
//   - err: the library's error, which may be nil.
//
// Returns:
//   - error: err with a placeholder for the quoted part when it is an error of a parser,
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

	// The error of a room's answer has other text before that of the parser.
	parser := quotePattern.FindStringIndex(message)
	if parser == nil {
		return err
	}

	start, end := strings.Index(message[parser[0]:], `"`), strings.LastIndex(message, `"`)
	if start < 0 {
		return err
	}

	return redact.WithMessage(err, message[:parser[0]+start]+redact.Placeholder+message[end+1:])
}

// parseText reads text as the XML parser reads the content of an element.
//
// Parameters:
//   - text: the text, which can hold references and elements.
//
// Returns:
//   - string: what the parser reads, or the text as it is when the parser rejects it.
func parseText(text string) string {
	var read string

	if xml.Unmarshal([]byte("<text>"+text+"</text>"), &read) != nil {
		return text
	}

	return read
}

// stanzaError finds the stanza error in an error. The library's answer to binding a
// resource holds a pointer, which is nil when the server gives no reason.
//
// Parameters:
//   - err: the library's error, which may be nil.
//
// Returns:
//   - stanza.Error: a copy of the stanza error, with undefined-condition when the server
//     gives no condition or one that RFC 6120 does not define.
//   - bool: true when err has a stanza error.
func stanzaError(err error) (stanza.Error, bool) {
	refusal, refused := errors.AsType[stanza.Error](err)
	if !refused {
		var bound *stanza.Error

		if bound, refused = errors.AsType[*stanza.Error](err); bound != nil {
			refusal = *bound
		}
	}

	// The condition is the name of an element, which the server can choose freely.
	if !slices.Contains(stanzaConditions, refusal.Condition) {
		refusal.Condition = stanza.UndefinedCondition
	}

	return refusal, refused
}

// serverText removes credentials from the server's own text. It also puts the text on one
// line and cuts it to 500 characters.
//
// Parameters:
//   - text: the text after the parser decoded it.
//   - secrets: the credentials to leave out. Empty ones are ignored.
//
// Returns:
//   - string: the text, which is empty when nothing of it can be shown. That includes a
//     text with a credential that is encoded for XML or a URL, or that the server decoded
//     as HTML or a URL. With a credential that is only white space, or decodes to it, it
//     includes any other text that has something encoded. It also includes a text over
//     64 KiB.
func serverText(text string, secrets []string) string {
	if len(text) > maxText {
		return ""
	}

	line := foldSpaces(text)

	for _, secret := range secrets {
		if secret == "" {
			continue
		}

		// Another credential stays in the text, because it can be a part of the encoded
		// form of this one. There are too many ways to encode a character to find where
		// that form is.
		plain, rest := foldSpaces(secret), line
		if plain != "" {
			rest = strings.ReplaceAll(line, plain, " ")
		}

		texts := decodings(rest)

		// The last character of the credential can also start its own encoded form, such as
		// that of an ampersand. The rest of that form would stay in the text after the placeholder.
		if rest != line && slices.ContainsFunc(decodings(line), func(decoded string) bool {
			return strings.Contains(decoded, plain) &&
				!slices.Contains(texts, foldSpaces(strings.ReplaceAll(decoded, plain, " ")))
		}) {
			return ""
		}

		// The credential can hold references and escapes of its own, which the server or
		// the search decodes.
		for _, form := range decodings(secret) {
			// White space is in every text, so it can only be told apart when it is encoded.
			if form == "" && len(texts) > 1 {
				return ""
			}

			if form != "" && slices.ContainsFunc(texts, func(decoded string) bool {
				return strings.Contains(decoded, form)
			}) {
				return ""
			}
		}
	}

	return redact.ServerText(text, nil, secrets...)
}

// decodings undoes up to three encodings of a text for XML or a URL, in any order.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - []string: the text and each different text that comes from decoding it, all with
//     single spaces.
func decodings(text string) []string {
	texts := []string{foldSpaces(text)}
	decodedCount := 0

	for range maxEncodings {
		// Each round only decodes the texts that the round before it added.
		added := texts[decodedCount:]
		decodedCount = len(texts)

		for _, encoded := range added {
			for _, decode := range []func(string) string{html.UnescapeString, unescapeXML, unescapePath, unescapeQuery} {
				if decoded := foldSpaces(decode(encoded)); !slices.Contains(texts, decoded) {
					texts = append(texts, decoded)
				}
			}
		}
	}

	return texts
}

// foldSpaces replaces each run of white space with one space and leaves out a run at
// either end.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - string: the text with single spaces.
func foldSpaces(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// unescapeXML decodes text that is encoded for XML. It differs from decoding HTML only in
// the control characters from U+0080 to U+009F.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - string: the decoded text.
func unescapeXML(text string) string {
	return html.UnescapeString(controlPattern.ReplaceAllStringFunc(text, parseText))
}

// unescapePath decodes text that is encoded for the path of a URL. A percent sign that
// starts no valid escape stays, because the text around a URL can hold one.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - string: the decoded text.
func unescapePath(text string) string {
	return escapePattern.ReplaceAllStringFunc(text, func(escape string) string {
		character, _ := url.PathUnescape(escape) //nolint:errcheck // The pattern matches only valid escapes.

		return character
	})
}

// unescapeQuery decodes text that is encoded for the query of a URL, where a plus sign is
// a space.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - string: the decoded text.
func unescapeQuery(text string) string {
	return unescapePath(strings.ReplaceAll(text, "+", " "))
}

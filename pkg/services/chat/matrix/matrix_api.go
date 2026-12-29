package matrix

import (
	"encoding/json/jsontext"
	"errors"
	"html"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/pkg/format"
)

// Type definitions for Matrix API message types.
type (
	// messageType represents the type of a Matrix message.
	messageType string
	// flowType represents the type of a Matrix login flow.
	flowType string
	// identifierType represents the type of Matrix user identifier.
	identifierType string
)

// apiResLoginFlows represents the response from the Matrix login flows endpoint.
type apiResLoginFlows struct {
	// Flows lists the login flows the homeserver supports.
	Flows []flow `json:"flows"`
}

// apiReqLogin represents a login request to the Matrix API.
type apiReqLogin struct {
	// Type is the login flow.
	Type flowType `json:"type"`
	// Identifier identifies the user.
	Identifier identifier `json:"identifier"`

	// Password is the user's password.
	Password string `json:"password"`
	// DeviceID reuses this device ID, so repeated logins do not add devices,
	// and is left out when empty.
	DeviceID string `json:"device_id,omitempty"`
}

// apiResLogin represents the response from a successful Matrix login request.
type apiResLogin struct {
	// AccessToken authenticates the later requests.
	AccessToken string `json:"access_token"`
	// HomeServer is the homeserver's server name.
	HomeServer string `json:"home_server"`
	// UserID is the logged-in user's full Matrix ID.
	UserID string `json:"user_id"`
	// DeviceID is the ID of the device the login created or reused.
	DeviceID string `json:"device_id"`
}

// apiReqSend is the content of the m.room.message event that sends a message.
type apiReqSend struct {
	// Body is the message as plain text.
	Body string
	// FormattedBody is the message as HTML, or empty for a plain text message.
	FormattedBody string
}

// apiResRoom represents the response from joining a Matrix room.
type apiResRoom struct {
	// RoomID is the ID of the joined room.
	RoomID string `json:"room_id"`
}

// apiResJoinedRooms represents the response containing the list of joined rooms.
type apiResJoinedRooms struct {
	// Rooms lists the IDs of the rooms the user has joined.
	Rooms []string `json:"joined_rooms"`
}

// apiResVersions represents the response listing the specification versions
// the homeserver supports.
type apiResVersions struct {
	// Versions lists the supported versions, such as v1.15.
	Versions []string `json:"versions"`
}

// apiResError represents an error response from the Matrix API.
type apiResError struct {
	// Message describes the error.
	Message string `json:"error"`
	// Code is the Matrix error code as the homeserver sent it, such as
	// M_FORBIDDEN. It can repeat a credential, so it is only compared.
	Code string `json:"errcode"`
	// ShownCode is Code without the credentials of the request, for the text
	// of the error.
	ShownCode string `json:"-"`
	// RetryAfterMS is how many milliseconds a rate-limited client waits before
	// it tries again. The spec deprecates it in favor of the Retry-After
	// header.
	RetryAfterMS int64 `json:"retry_after_ms"`
}

// flow represents a Matrix login flow type.
type flow struct {
	// Type is the login flow type, such as m.login.password.
	Type flowType `json:"type"`
}

// identifier represents a Matrix user identifier for authentication.
type identifier struct {
	// Type is the identifier type, m.id.user for a user name.
	Type identifierType `json:"type"`
	// User is the user name or full Matrix ID.
	User string `json:"user"`
}

// Matrix client-server API paths, request settings, and protocol values.
const (
	// apiLogin is the login endpoint path.
	apiLogin = "/_matrix/client/v3/login"
	// apiRoomJoin is the join endpoint, /_matrix/client/v3/join/{roomIdOrAlias},
	// without the escaped room.
	apiRoomJoin = "/_matrix/client/v3/join/"
	// apiRooms starts the message send endpoint,
	// /_matrix/client/v3/rooms/{roomId}/send/m.room.message/{txnId}, before the
	// escaped room ID.
	apiRooms = "/_matrix/client/v3/rooms/"
	// apiSendMessage is the part of the message send endpoint between the room
	// ID and the transaction ID.
	apiSendMessage = "/send/m.room.message/"
	// apiJoinedRooms is the joined rooms endpoint path.
	apiJoinedRooms = "/_matrix/client/v3/joined_rooms"
	// apiVersions is the endpoint that lists the specification versions the
	// homeserver supports. It takes no access token.
	apiVersions = "/_matrix/client/versions"

	// contentType is the JSON encoding the API takes.
	contentType = "application/json"

	// msgTypeText is the Matrix message type for text messages.
	msgTypeText messageType = "m.text"
	// formatHTML is the format of a formatted body that holds HTML.
	formatHTML = "org.matrix.custom.html"
	// eventStart is the JSON of a message event up to its plain body.
	eventStart = `{"msgtype":"` + string(msgTypeText) + `","body":`
	// eventFormatted is the JSON between the plain body of a message event
	// and its formatted body.
	eventFormatted = `,"format":"` + formatHTML + `","formatted_body":`
	// eventEscapeShare is the number of bytes of text for which an encoded
	// event keeps one byte of room for an escaped character.
	eventEscapeShare = 16
	// eventEscapeRoom is the room an encoded event keeps for escaped
	// characters whatever the length of its text.
	eventEscapeRoom = 8
	// flowLoginPassword is the Matrix login flow type for password authentication.
	flowLoginPassword flowType = "m.login.password"
	// idTypeUser is the Matrix identifier type for username-based authentication.
	idTypeUser identifierType = "m.id.user"

	// errCodeUnknownToken is the error code of a request whose access token
	// the homeserver does not recognize. The homeserver answers so for a token
	// that expired or was revoked, and for one that another login to the same
	// device replaced.
	errCodeUnknownToken = "M_UNKNOWN_TOKEN"
	// errCodeUnrecognized is the error code of a request for an endpoint the
	// homeserver does not support. A homeserver that offers only the OAuth 2.0
	// login API answers the login flows request so.
	errCodeUnrecognized = "M_UNRECOGNIZED"

	// roomIDSigil starts every Matrix room ID.
	roomIDSigil = "!"
	// aliasSigil starts every Matrix room alias.
	aliasSigil = "#"
)

// Error returns the error code and message of the Matrix API error response.
//
// Returns:
//   - string: the text, such as "M_FORBIDDEN: You are not in this room", or the
//     code alone when there is no message.
func (e *apiResError) Error() string {
	if e.Message == "" {
		return e.ShownCode
	}

	return e.ShownCode + ": " + e.Message
}

// encode returns the event content as JSON.
//
// The bytes are the ones json.Marshal writes for the event with the options
// the package encodes with. Writing them here keeps the event off the heap.
//
// Returns:
//   - []byte: the JSON object.
func (e apiReqSend) encode() []byte {
	// An escaped line break or quote is one byte longer than in the text. The
	// size allows for 8 such bytes and one more for every 16 bytes of text.
	// Text that needs more grows the buffer.
	text := len(e.Body) + len(e.FormattedBody)
	size := len(eventStart) + len(`""}`) + text + text/eventEscapeShare + eventEscapeRoom

	if e.FormattedBody != "" {
		size += len(eventFormatted) + len(`""`)
	}

	buf := append(make([]byte, 0, size), eventStart...)

	//nolint:errcheck // An invalid byte is written as U+FFFD, as json.Marshal writes it here.
	buf, _ = jsontext.AppendQuote(buf, e.Body)

	if e.FormattedBody != "" {
		buf = append(buf, eventFormatted...)

		//nolint:errcheck // An invalid byte is written as U+FFFD, as json.Marshal writes it here.
		buf, _ = jsontext.AppendQuote(buf, e.FormattedBody)
	}

	return append(buf, '}')
}

// hasErrorCode reports whether err is the homeserver's error with the Matrix
// error code code.
//
// Parameters:
//   - err: the error of a request.
//   - code: the Matrix error code, such as M_UNKNOWN_TOKEN.
//
// Returns:
//   - bool: whether err is a Matrix error with that code.
func hasErrorCode(err error, code string) bool {
	resError, ok := errors.AsType[*apiResError](err)

	return ok && resError.Code == code
}

// newMessageEvent returns the content of the event that sends a message.
//
// The formatted body is an HTML message as written, or the HTML that a Markdown
// message renders to, fitted to what Matrix clients show. The plain body is the
// text of that HTML. A message without a title whose HTML has no tags but
// paragraphs and line breaks needs no formatting, so it is sent as plain text,
// and so is Markdown that nests deeper than Matrix allows. A title goes before
// the message. It is a line followed by a blank line in the plain body and a
// heading in the formatted body.
//
// Parameters:
//   - title: the title, or blank for none.
//   - message: the message.
//   - written: the format the message is written in.
//
// Returns:
//   - apiReqSend: the event content.
func newMessageEvent(title, message string, written messageFormat) apiReqSend {
	event := apiReqSend{Body: message, FormattedBody: ""}
	rendered, fits := "", true

	switch written {
	case FormatHTML:
		rendered = message
	case FormatMarkdown:
		//nolint:errcheck // Markdown to HTML is a conversion that ConvertFormat supports.
		markdownHTML, _ := format.ConvertFormat(message, "markdown", "html")
		rendered, fits = fitMarkdownHTML(markdownHTML)
	case FormatText:
	default:
	}

	title = strings.TrimSpace(title)

	if rendered != "" {
		//nolint:errcheck // HTML to text is a conversion that ConvertFormat supports.
		event.Body, _ = format.ConvertFormat(rendered, "html", "text")

		// A title is a heading, which plain text cannot show.
		if fits && (title != "" || !onlyParagraphs(rendered)) {
			event.FormattedBody = rendered
		}
	}

	if title != "" {
		event.Body = title + "\n\n" + event.Body

		if event.FormattedBody != "" {
			event.FormattedBody = "<h1>" + html.EscapeString(title) + "</h1>" + event.FormattedBody
		}
	}

	return event
}

package mqtt

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/mqtt-client/websocket"

	coder "github.com/coder/websocket"
	mqttclient "github.com/nicholas-fedor/mqtt-client"

	"github.com/nicholas-fedor/shoutrrr/internal/redact"
)

// PublishError reports that the broker refused a message. Only MQTT 5 has such an answer,
// and only at QoS 1 and 2.
type PublishError struct {
	// ReasonString is the broker's own explanation, which can be empty. It holds the
	// text on one line of at most 500 characters, without the password of the login.
	ReasonString string
	// ReasonCode is the reason code of the broker, which is 0x80 or higher.
	ReasonCode byte
}

// Error definitions for the MQTT service.
var (
	// ErrTopicRequired is returned when a configuration URL lacks a required topic path.
	// The topic is mandatory for publishing messages and must be provided in the URL path.
	ErrTopicRequired = errors.New("topic is required")

	// ErrInvalidTopic is returned for a topic that an MQTT topic name cannot
	// be, so a broker would reject every publish to it. Such a topic holds a
	// wildcard (+ or #) or a null character. A topic that is not valid UTF-8
	// or is longer than 65535 bytes is rejected too.
	ErrInvalidTopic = errors.New("invalid topic")

	// ErrInvalidClientID is returned for a client ID that an MQTT string
	// cannot hold, so the broker would refuse every connection. Such a client
	// ID holds a null character or is not valid UTF-8. A client ID longer than
	// 65535 bytes is rejected too.
	ErrInvalidClientID = errors.New("invalid client ID")

	// ErrInvalidWebSocketPath is returned for a WebSocket path that does not start
	// with a slash, or that holds a query or a fragment.
	ErrInvalidWebSocketPath = errors.New("invalid WebSocket path: must start with / and must not contain ? or #")

	// ErrMessageTooLarge is returned for a message whose packet is larger
	// than the broker accepts, without sending it. An MQTT 5 broker announces
	// its Maximum Packet Size when a connection opens. It would disconnect a
	// client that sends a larger packet. An MQTT 3.1.1 broker announces none.
	ErrMessageTooLarge = errors.New("message is too large for the broker")

	// ErrInvalidQoS is returned when a QoS value is outside the valid range (0-2).
	// MQTT protocol only supports QoS levels 0, 1, and 2.
	ErrInvalidQoS = errors.New("invalid QoS value: must be 0, 1, or 2")

	// ErrPasswordWithoutUsername is returned by the deprecated
	// [Config.ValidateCredentials] for a password without a username.
	//
	// Deprecated: The service sends a password without a username, which MQTT 5
	// allows. The connection fails when the broker speaks only MQTT 3.1.1, which
	// has no such login.
	ErrPasswordWithoutUsername = errors.New(
		"password provided without username: username is required when using password authentication",
	)
)

// Error implements the error interface for PublishError.
// It formats the reason code in hex and appends the reason string when the
// broker provided one.
//
// Returns:
//   - string: the error message.
func (e PublishError) Error() string {
	// Build the base error message with hex-formatted reason code
	msg := fmt.Sprintf("MQTT publish failed: reason code 0x%02X", e.ReasonCode)

	// Append the reason string if provided by the broker
	if e.ReasonString != "" {
		msg = fmt.Sprintf("%s - %s", msg, e.ReasonString)
	}

	return msg
}

// brokerError removes the credential of the login from the explanation in a refusal of the
// broker, which can repeat it. It also puts that text on one line and cuts it to 500
// characters.
//
// Parameters:
//   - err: the error of the client, which may be nil.
//   - credential: the password of the login, or the username of one without a password.
//
// Returns:
//   - error: err when it holds no refusal. Otherwise an error with the cleaned message,
//     which matches the same errors with errors.Is.
func brokerError(err error, credential string) error {
	refusal, refused := errors.AsType[*mqttclient.ReasonError](err)
	if !refused {
		return err
	}

	// Only the broker's own words are searched. The credential can be an ordinary word
	// that the client uses too, such as password.
	cleaned := *refusal
	cleaned.Reason = redact.ServerText(refusal.Reason, nil, credential)
	cleaned.ServerReference = redact.ServerText(refusal.ServerReference, nil, credential)

	return redact.WithMessage(err, strings.ReplaceAll(err.Error(), refusal.Error(), cleaned.Error()))
}

// closeError removes the credential of the login from the server's reason for ending a
// WebSocket connection, which can repeat it. It also puts that reason on one line and cuts
// it to 500 characters.
//
// Parameters:
//   - err: the error of the connection, which may be nil.
//   - credential: the password of the login, or the username of one without a password.
//
// Returns:
//   - error: err when it holds no such reason, or one that needs no change. Otherwise an
//     error with the cleaned message, which matches the same errors with errors.Is.
func closeError(err error, credential string) error {
	var reason string

	if closing, ok := errors.AsType[*websocket.CloseError](err); ok {
		reason = closing.Reason
	} else if orderly, ok := errors.AsType[coder.CloseError](err); ok {
		// A server that goes away in the middle of a message gives only this error.
		reason = orderly.Reason
	} else {
		return err
	}

	cleaned := redact.ServerText(reason, nil, credential)

	// An error with another message counts as an error of the network. After a failed write,
	// the client reports that failure in place of such an error, so the reason would be lost.
	if cleaned == reason {
		return err
	}

	// The message has the reason in quotes. Only the reason is searched, because the
	// credential can be a word that the library uses too, such as status.
	return redact.WithMessage(err, strings.ReplaceAll(err.Error(), strconv.Quote(reason), strconv.Quote(cleaned)))
}

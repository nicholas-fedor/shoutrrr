package healthchecks

import (
	"errors"

	"github.com/nicholas-fedor/shoutrrr/internal/hcping"
)

// Errors returned when reading the configuration or sending.
var (
	// ErrHostMissing indicates a config without the host of a ping endpoint.
	ErrHostMissing = errors.New("host missing from config")

	// ErrKeyMissing indicates a config whose path names no check.
	ErrKeyMissing = hcping.ErrKeyMissing

	// ErrInvalidUUID indicates a path of one segment that is not a check UUID.
	ErrInvalidUUID = hcping.ErrInvalidUUID

	// ErrUnexpectedSlug indicates a path with a segment after a check UUID,
	// such as a ping URL that ends with a state.
	ErrUnexpectedSlug = hcping.ErrUnexpectedSlug

	// ErrInvalidPingKey indicates a ping key with a character other than a
	// letter, a digit, a hyphen, or an underscore.
	ErrInvalidPingKey = hcping.ErrInvalidPingKey

	// ErrInvalidSlug indicates a check slug with a character other than a
	// lower-case letter, a digit, a hyphen, or an underscore.
	ErrInvalidSlug = hcping.ErrInvalidSlug

	// ErrInvalidState indicates a state that is not success, start, fail, log,
	// or an exit status from 0 to 255.
	ErrInvalidState = hcping.ErrInvalidState

	// ErrInvalidRunID indicates a run ID that is not a UUID.
	ErrInvalidRunID = hcping.ErrInvalidRunID

	// ErrCreateWithoutSlug indicates a config that asks to create a check it
	// names by UUID.
	ErrCreateWithoutSlug = hcping.ErrCreateWithoutSlug

	// ErrPingIgnored indicates a ping that Healthchecks answered with success
	// but did not record, such as one to a check UUID it does not know.
	ErrPingIgnored = errors.New("healthchecks ignored the ping")

	// ErrPingUnconfirmed indicates a success reply that does not say what
	// became of the ping, such as the sign-in page of a proxy in front of the
	// server.
	ErrPingUnconfirmed = errors.New("server reply does not confirm the ping")

	// ErrUnexpectedStatus indicates a reply from Healthchecks with a status
	// other than success.
	ErrUnexpectedStatus = hcping.ErrUnexpectedStatus
)

package watchgoose

import "github.com/nicholas-fedor/shoutrrr/internal/hcping"

// Errors returned when reading the configuration or sending.
var (
	// ErrKeyMissing indicates a config without a check UUID or ping key.
	ErrKeyMissing = hcping.ErrKeyMissing

	// ErrInvalidUUID indicates a config without a slug whose key is not a
	// check UUID.
	ErrInvalidUUID = hcping.ErrInvalidUUID

	// ErrUnexpectedSlug indicates a config that names a check by UUID and
	// holds a slug too, such as a URL with a state in its path.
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

	// ErrUnexpectedStatus indicates a reply from Watchgoose with a status other
	// than success.
	ErrUnexpectedStatus = hcping.ErrUnexpectedStatus
)

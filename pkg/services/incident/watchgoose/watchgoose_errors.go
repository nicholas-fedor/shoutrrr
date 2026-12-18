package watchgoose

import "errors"

// Errors returned when reading the configuration or sending.
var (
	// ErrKeyMissing indicates a config without a check UUID or ping key.
	ErrKeyMissing = errors.New("check UUID or ping key missing from config")

	// ErrInvalidUUID indicates a config without a slug whose key is not a
	// check UUID.
	ErrInvalidUUID = errors.New("key without a check slug is not a check UUID")

	// ErrUnexpectedSlug indicates a config that names a check by UUID and
	// holds a slug too, such as a URL with a state in its path.
	ErrUnexpectedSlug = errors.New("a check UUID takes no slug or state after it")

	// ErrInvalidSlug indicates a check slug with a character other than a
	// lower-case letter, a digit, a hyphen, or an underscore.
	ErrInvalidSlug = errors.New("check slug may hold only a-z, 0-9, hyphens, and underscores")

	// ErrInvalidState indicates a state that is not success, start, fail, log,
	// or an exit status from 0 to 255.
	ErrInvalidState = errors.New("state is not success, start, fail, log, or an exit status from 0 to 255")

	// ErrInvalidRunID indicates a run ID that is not a UUID.
	ErrInvalidRunID = errors.New("run ID is not a UUID")

	// ErrCreateWithoutSlug indicates a config that asks to create a check it
	// names by UUID.
	ErrCreateWithoutSlug = errors.New("only a ping key and slug can create a check")

	// ErrUnexpectedStatus indicates a reply from Watchgoose with a status other
	// than success.
	ErrUnexpectedStatus = errors.New("watchgoose returned unexpected status")
)

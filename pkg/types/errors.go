package types

import "errors"

// Errors shared by every service.
var (
	// ErrServiceNotInitialized indicates a send on a service whose Initialize has
	// not run, so the service has no configuration to send with.
	ErrServiceNotInitialized = errors.New("service not initialized")
	// ErrNilHTTPClient indicates a request through an injected HTTP client that
	// is a nil pointer or another nil value of a type other than *http.Client,
	// and that panicked with a runtime error, such as a nil pointer
	// dereference. A nil *http.Client selects the service's default client
	// instead.
	ErrNilHTTPClient = errors.New("injected HTTP client is nil")
)

// ErrInvalidProp indicates a generator property that the generator rejects
// before it asks anything.
//
// Such a property names no setting the generator reads or repeats one in another
// spelling. It can also hold a value the generator cannot use for a setting that
// no question asks for. A property that answers a question is checked like a
// typed answer and asked again when it is not valid.
var ErrInvalidProp = errors.New("invalid property")

// ErrInvalidArgs indicates generator arguments that the generator rejects
// before it asks anything.
//
// An argument the generator needs is missing, or more were given than it reads.
// A named file that cannot be read is a generation failure instead.
var ErrInvalidArgs = errors.New("invalid generator arguments")

// ErrUnsupportedService indicates a service that a generator cannot build a
// config for. The OAuth2 generator builds SMTP configs only, so it rejects a
// Discord service.
var ErrUnsupportedService = errors.New("service not supported by the generator")

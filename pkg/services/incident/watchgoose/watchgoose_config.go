package watchgoose

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/standard"
)

// Config holds the check a ping goes to and what the ping says.
type Config struct {
	// EnumlessConfig provides the empty enum set. No field is an enum.
	standard.EnumlessConfig

	// urlKeys records the keys that the URL set.
	urlKeys

	// Key is the check's UUID, or the project's ping key when Slug names the
	// check.
	Key string `desc:"Check UUID, or the project's ping key before a check slug" sensitive:"true" url:"host"`
	// Slug is the check's slug in the project of the ping key. It is empty for
	// a check named by its UUID.
	Slug string `desc:"Check slug, after a ping key" optional:"" url:"path"`
	// State is the signal a ping sends. It is success, start, fail, or log, in
	// any case, or an exit status from 0 to 255. An empty state is success.
	State string `desc:"Ping state: success (the default), start, fail, log, or an exit status from 0 to 255" key:"state" levelmapped:"true" optional:""`
	// RunID is a UUID that pairs a start ping with the ping that ends the run,
	// so Watchgoose measures run times when runs overlap.
	RunID string `desc:"Run ID, a UUID that pairs a start ping with the ping that ends the run" key:"rid" optional:""`
	// Title is sent as the first line of the ping's log.
	Title string `desc:"Title, sent as the first line of the ping's log" key:"title" optional:""`
	// Create makes Watchgoose create the check on its first ping. Only a check
	// named by ping key and slug can be created.
	Create bool `default:"No" desc:"Create the check on its first ping (ping key URLs only)" key:"create"`
}

// urlKeys records the keys that a config's URL set. It is an alias, which
// keeps the field that embeds it unexported.
type urlKeys = format.URLKeys

// Service identity.
const (
	// Scheme identifies this service in configuration URLs.
	Scheme = "watchgoose"
)

// Parts of a ping URL.
const (
	// pingBase is the address every ping URL starts with.
	pingBase = "https://watchgoose.com/ping/"
	// createQuery is the query parameter that creates a missing check.
	createQuery = "create=1"
	// runIDQuery starts the query parameter that holds the run ID.
	runIDQuery = "rid="
)

// Ping states, as the state key holds them.
const (
	// stateSuccess signals that the job finished. It is the default.
	stateSuccess = "success"
	// stateStart signals that the job started.
	stateStart = "start"
	// stateFail signals that the job failed.
	stateFail = "fail"
	// stateLog adds to the check's log without changing its status.
	stateLog = "log"
)

// Sizes of the values a ping URL holds.
const (
	// uuidLength is the length of a UUID in its canonical text form.
	uuidLength = 36
	// uuidHyphens is the number of hyphens in a UUID.
	uuidHyphens = 4
	// exitStatusBits is the size of an exit status, which runs from 0 to 255.
	exitStatusBits = 8
	// decimal is the base an exit status is written in.
	decimal = 10
	// caseBit is the bit that an ASCII letter in lower case has set.
	caseBit = 0x20
)

// GetURL returns a URL representation of the current configuration.
//
// Returns:
//   - *url.URL: the service URL, with the key as its host and the slug as its
//     path.
func (c *Config) GetURL() *url.URL {
	resolver := format.NewPropKeyResolver(c)

	path := ""
	if c.Slug != "" {
		path = "/" + c.Slug
	}

	return &url.URL{
		Scheme:   Scheme,
		Host:     c.Key,
		Path:     path,
		RawQuery: format.BuildQuery(&resolver),
	}
}

// SetURL replaces the configuration with the one a service URL holds. An option
// the URL leaves out takes its default.
//
// Parameters:
//   - serviceURL: the service URL to read.
//
// Returns:
//   - error: an error wrapping [serviceurl.ErrInvalidQuery] for a malformed
//     query, a query parameter error, or the error from the config's checks,
//     such as [ErrKeyMissing].
func (c *Config) SetURL(serviceURL *url.URL) error {
	resolver := format.NewPropKeyResolver(c)

	return c.setURL(&resolver, serviceURL)
}

// pingURL checks the configuration and returns the URL its ping is sent to.
//
// Reading a service URL and each send both run it. A config built in code
// then fails before a request, as its URL would when read.
//
// Returns:
//   - string: the ping URL.
//   - error: [ErrKeyMissing], [ErrInvalidUUID], [ErrUnexpectedSlug],
//     [ErrInvalidSlug], [ErrInvalidState], [ErrInvalidRunID], or
//     [ErrCreateWithoutSlug] for the check each one names. A ping key that a
//     URL cannot hold as its host gives an error wrapping
//     [serviceurl.ErrInvalidHost]. One that is not one path segment gives an
//     error wrapping [serviceurl.ErrInvalidPathSegment].
func (c *Config) pingURL() (string, error) {
	if c.Key == "" {
		return "", ErrKeyMissing
	}

	if c.RunID != "" && !isUUID(c.RunID) {
		return "", ErrInvalidRunID
	}

	var target strings.Builder

	target.Grow(c.pingURLSize())
	target.WriteString(pingBase)

	if c.Slug == "" {
		if !isUUID(c.Key) {
			return "", ErrInvalidUUID
		}

		if c.Create {
			return "", ErrCreateWithoutSlug
		}

		// Watchgoose finds a check only by its UUID in lower case. Every byte
		// of a UUID is a hexadecimal digit or a hyphen. Setting the case bit
		// lower-cases a letter and leaves the other bytes as they are.
		var lower [uuidLength]byte
		for i := range lower {
			lower[i] = c.Key[i] | caseBit
		}

		target.Write(lower[:])
	} else {
		if isUUID(c.Key) {
			return "", ErrUnexpectedSlug
		}

		if !isSlug(c.Slug) {
			return "", ErrInvalidSlug
		}

		if err := serviceurl.ValidateHostToken(c.Key); err != nil {
			return "", fmt.Errorf("ping key: %w", err)
		}

		if err := serviceurl.ValidatePathSegment(c.Key); err != nil {
			return "", fmt.Errorf("ping key: %w", err)
		}

		target.WriteString(url.PathEscape(c.Key))
		target.WriteByte('/')
		target.WriteString(c.Slug)
	}

	if err := writeState(&target, c.State); err != nil {
		return "", err
	}

	separator := byte('?')

	if c.Create {
		target.WriteByte(separator)
		target.WriteString(createQuery)

		separator = '&'
	}

	if c.RunID != "" {
		target.WriteByte(separator)
		target.WriteString(runIDQuery)
		target.WriteString(c.RunID)
	}

	return target.String(), nil
}

// pingURLSize returns how many bytes the ping URL of the configuration takes
// at most. Only a ping key that needs an escape makes the URL longer.
//
// Returns:
//   - int: the size.
func (c *Config) pingURLSize() int {
	size := len(pingBase) + len(c.Key)

	if c.Slug != "" {
		size += len("/") + len(c.Slug)
	}

	if c.State != "" {
		size += len("/" + stateStart)
	}

	if c.Create {
		size += len("?" + createQuery)
	}

	if c.RunID != "" {
		size += len("?"+runIDQuery) + len(c.RunID)
	}

	return size
}

// setURL replaces the configuration with the one a service URL holds.
//
// Parameters:
//   - resolver: the resolver that sets the config's fields from the query.
//   - serviceURL: the service URL to read.
//
// Returns:
//   - error: the error [Config.SetURL] documents.
func (c *Config) setURL(resolver *format.PropKeyResolver, serviceURL *url.URL) error {
	c.Key = serviceURL.Host
	c.Slug = strings.Trim(serviceURL.Path, "/")

	query, err := serviceurl.ParseQuery(serviceURL)
	if err != nil {
		return err
	}

	// The options start from their defaults. An option the URL leaves out
	// then keeps no value an earlier URL set.
	if err := resolver.SetDefaultProps(c); err != nil {
		return fmt.Errorf("setting default props: %w", err)
	}

	if err := format.ApplyQuery(resolver, query); err != nil {
		return err
	}

	_, err = c.pingURL()

	return err
}

// writeState adds a state to the path of a ping URL. Success adds nothing. Any
// other state adds a slash and its name or exit status.
//
// Parameters:
//   - target: the ping URL so far, which ends with the check.
//   - state: the state, in any case, or an empty string for success.
//
// Returns:
//   - error: [ErrInvalidState] for any other state.
func writeState(target *strings.Builder, state string) error {
	switch name := strings.ToLower(state); name {
	case "", stateSuccess:
	case stateStart, stateFail, stateLog:
		target.WriteByte('/')
		target.WriteString(name)
	default:
		status, err := strconv.ParseUint(state, decimal, exitStatusBits)
		if err != nil {
			return ErrInvalidState
		}

		var digits [len("255")]byte

		target.WriteByte('/')
		target.Write(strconv.AppendUint(digits[:0], status, decimal))
	}

	return nil
}

// isUUID reports whether text is a UUID in its canonical form, 32 hexadecimal
// digits in any case, in five groups joined by hyphens.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - bool: whether text is a UUID.
func isUUID(text string) bool {
	// Hyphens join the five groups of a UUID.
	if len(text) != uuidLength || text[8] != '-' || text[13] != '-' || text[18] != '-' || text[23] != '-' {
		return false
	}

	hyphens := 0

	for i := range len(text) {
		switch char := text[i]; {
		case char == '-':
			hyphens++
		case '0' <= char && char <= '9', 'a' <= char && char <= 'f', 'A' <= char && char <= 'F':
		default:
			return false
		}
	}

	return hyphens == uuidHyphens
}

// isSlug reports whether text can be a check's slug, which holds lower-case
// letters, digits, hyphens, and underscores.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - bool: whether text is a slug. An empty text is none.
func isSlug(text string) bool {
	if text == "" {
		return false
	}

	for i := range len(text) {
		switch char := text[i]; {
		case 'a' <= char && char <= 'z', '0' <= char && char <= '9', char == '-', char == '_':
		default:
			return false
		}
	}

	return true
}

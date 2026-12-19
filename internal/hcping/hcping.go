package hcping

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nicholas-fedor/shoutrrr/internal/meta"
	"github.com/nicholas-fedor/shoutrrr/internal/redact"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Ping names a check and what one ping tells the server about it.
type Ping struct {
	// Key is the check's UUID, or the project's ping key when Slug names the
	// check.
	Key string
	// Slug is the check's slug in the project of the ping key. It is empty for
	// a check named by its UUID.
	Slug string
	// State is the signal the ping sends. It is success, start, fail, or log,
	// in any case, or an exit status from 0 to 255. An empty state is success.
	State string
	// RunID is a UUID that pairs a start ping with the ping that ends the run.
	// It is empty for a ping without one.
	RunID string
	// Create makes the server create the check on its first ping. Only a check
	// named by ping key and slug can be created.
	Create bool
}

// Ping states, as [Ping.State] holds them.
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

// Query parameters of a ping URL.
const (
	// createQuery is the query parameter that creates a missing check.
	createQuery = "create=1"
	// runIDQuery starts the query parameter that holds the run ID.
	runIDQuery = "rid="
)

// Sizes of the values a ping URL holds.
const (
	// uuidLength is the length of a UUID in its canonical text form.
	uuidLength = 36
	// exitStatusBits is the size of an exit status, which runs from 0 to 255.
	exitStatusBits = 8
	// decimal is the base an exit status is written in.
	decimal = 10
	// stackURLSize is the longest ping URL, in bytes, that is built without a
	// buffer on the heap.
	stackURLSize = 192
)

// Bit patterns for checking the bytes of a word together.
const (
	// caseBit is the bit that an ASCII letter in lower case has set.
	caseBit = 0x20
	// lowBits has the lowest bit of each byte of a word set. Multiplying it by
	// a byte value writes that value into every byte.
	lowBits = 0x0101010101010101
	// highBit is the highest bit of a byte, which no ASCII byte has set.
	highBit = 0x80
	// highBits has the highest bit of each byte of a word set.
	highBits = lowBits * highBit
	// hyphenToZero turns a hyphen into the digit zero when XORed with it.
	hyphenToZero = '-' ^ '0'
)

// Settings for a ping request and for reading a server's reply.
const (
	// plainText is the media type Healthchecks.io and Watchgoose give the
	// replies whose text names an outcome.
	plainText = "text/plain"
	// htmlText is the media type a self-hosted Healthchecks server gives
	// them, which is the default of the framework it is built on.
	htmlText = "text/html"
	// charsetUTF8 follows the media type in the content types the servers
	// send.
	charsetUTF8 = "; charset=utf-8"
	// contentType is the type of a ping's body, which the server keeps as text.
	contentType = plainText + charsetUTF8
	// maxReplyLength is the longest reply, in bytes, whose text is a reason.
	maxReplyLength = 100
)

// Errors that [Ping.URL] returns.
var (
	// ErrKeyMissing indicates a ping without a check UUID or ping key.
	ErrKeyMissing = errors.New("check UUID or ping key missing from config")

	// ErrInvalidUUID indicates a ping without a slug whose key is not a check
	// UUID.
	ErrInvalidUUID = errors.New("key without a check slug is not a check UUID")

	// ErrUnexpectedSlug indicates a ping that names a check by UUID and holds
	// a slug too, such as one read from a URL with a state in its path.
	ErrUnexpectedSlug = errors.New("a check UUID takes no slug or state after it")

	// ErrInvalidPingKey indicates a ping key with a character other than a
	// letter, a digit, a hyphen, or an underscore.
	ErrInvalidPingKey = errors.New("ping key may hold only letters, digits, hyphens, and underscores")

	// ErrInvalidSlug indicates a check slug with a character other than a
	// lower-case letter, a digit, a hyphen, or an underscore.
	ErrInvalidSlug = errors.New("check slug may hold only a-z, 0-9, hyphens, and underscores")

	// ErrInvalidState indicates a state that is not success, start, fail, log,
	// or an exit status from 0 to 255.
	ErrInvalidState = errors.New("state is not success, start, fail, log, or an exit status from 0 to 255")

	// ErrInvalidRunID indicates a run ID that is not a UUID.
	ErrInvalidRunID = errors.New("run ID is not a UUID")

	// ErrCreateWithoutSlug indicates a ping that asks to create a check it
	// names by UUID.
	ErrCreateWithoutSlug = errors.New("only a ping key and slug can create a check")
)

// ErrUnexpectedStatus indicates a reply to a ping with a status other than
// success. [CheckStatus] returns it.
var ErrUnexpectedStatus = errors.New("server returned unexpected status")

// URL checks the ping and returns its ping URL. The URL is the address of the
// ping endpoint followed by the check, the state, and the query, such as
// "https://hc-ping.com/PING_KEY/database-backup/start?create=1".
//
// A check UUID is written in lower case, the only form every server finds a
// check by.
//
// Parameters:
//   - endpoint: the address of the ping endpoint in one or more parts, which
//     are joined as they are. The last one ends with a slash.
//
// Returns:
//   - string: the ping URL.
//   - error: [ErrKeyMissing], [ErrInvalidRunID], [ErrInvalidUUID],
//     [ErrCreateWithoutSlug], [ErrUnexpectedSlug], [ErrInvalidPingKey],
//     [ErrInvalidSlug], or [ErrInvalidState] for the check each one names.
func (p *Ping) URL(endpoint ...string) (string, error) {
	if p.Key == "" {
		return "", ErrKeyMissing
	}

	if p.RunID != "" && !isUUID(p.RunID) {
		return "", ErrInvalidRunID
	}

	byUUID := p.Slug == ""

	switch {
	case byUUID && !isUUID(p.Key):
		return "", ErrInvalidUUID
	case byUUID && p.Create:
		return "", ErrCreateWithoutSlug
	case byUUID:
	case isUUID(p.Key):
		return "", ErrUnexpectedSlug
	case !isPingKey(p.Key):
		return "", ErrInvalidPingKey
	case !isSlug(p.Slug):
		return "", ErrInvalidSlug
	default:
	}

	// A ping URL of the usual length is built on the stack. Its text is then
	// the only allocation. A longer one grows onto the heap.
	var stack [stackURLSize]byte

	target := stack[:0]
	for _, part := range endpoint {
		target = append(target, part...)
	}

	target = append(target, p.Key...)

	if byUUID {
		// Every byte of a UUID is a hexadecimal digit or a hyphen. Setting the
		// case bit lower-cases a letter and leaves the other bytes as they are.
		key := target[len(target)-uuidLength:]
		for i := range key {
			key[i] |= caseBit
		}
	} else {
		target = append(target, '/')
		target = append(target, p.Slug...)
	}

	target, err := appendState(target, p.State)
	if err != nil {
		return "", err
	}

	separator := byte('?')

	if p.Create {
		target = append(target, separator)
		target = append(target, createQuery...)

		separator = '&'
	}

	if p.RunID != "" {
		target = append(target, separator)
		target = append(target, runIDQuery...)
		target = append(target, p.RunID...)
	}

	return string(target), nil
}

// CheckStatus checks the status of a server's reply to a ping.
//
// Parameters:
//   - res: the reply. The start of its body is read when its status is not a
//     success.
//
// Returns:
//   - error: nil for a success status. Any other status gives an error
//     wrapping [ErrUnexpectedStatus], which names the status and the reason
//     [ReadReason] finds in the reply.
func CheckStatus(res *http.Response) error {
	if res.StatusCode >= http.StatusOK && res.StatusCode < http.StatusMultipleChoices {
		return nil
	}

	// The status decides the outcome here. A reply that cannot be read changes
	// only what the error can quote.
	reason, err := ReadReason(res.Header, res.Body)
	if err != nil || reason == "" {
		return fmt.Errorf("%w: %s", ErrUnexpectedStatus, res.Status)
	}

	return fmt.Errorf("%w: %s: %s", ErrUnexpectedStatus, res.Status, reason)
}

// LevelState returns the state that a message's level gives a ping whose
// state nothing else set. A message at the Error level is a fail ping.
//
// Parameters:
//   - params: the send params, or nil.
//
// Returns:
//   - string: the state.
//   - bool: whether the level gives one.
func LevelState(params *types.Params) (string, bool) {
	if params == nil {
		return "", false
	}

	if level, ok := params.Level(); ok && level == types.Error {
		return stateFail, true
	}

	return "", false
}

// NewRequest builds the request of one ping, a POST with the ping's log as its
// body.
//
// Parameters:
//   - ctx: cancellation and deadline for the request.
//   - target: the ping URL.
//   - log: the text the server keeps as the ping's log, or empty for none.
//
// Returns:
//   - *http.Request: the request.
//   - error: an error for a ping URL that no request can hold, without the URL
//     in its text.
func NewRequest(ctx context.Context, target, log string) (*http.Request, error) {
	// A ping without a log needs no body reader.
	var body io.Reader = http.NoBody
	if log != "" {
		body = strings.NewReader(log)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, body)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", redact.URLError(err))
	}

	// Both header values share one allocation. The first is cut to its own
	// capacity. An append to it then cannot write into the second.
	values := [...]string{contentType, meta.UserAgent()}
	req.Header["Content-Type"] = values[:1:1]
	req.Header["User-Agent"] = values[1:]

	return req, nil
}

// ReadReason reads a server's reply to a ping and returns the text that names
// the ping's outcome, such as "OK" or "not found".
//
// A server answers a ping with a few words of text. Any other reply, such as
// an HTML error page, gives no reason.
//
// Parameters:
//   - header: the reply's header.
//   - body: the reply's body, of which at most 101 bytes are read.
//
// Returns:
//   - string: the reason, without the whitespace around it. It is empty when
//     the reply is not one line of printable text of at most 100 bytes. It is
//     also empty for a reply of a type other than text/plain and text/html. A
//     text/html reply that holds a tag gives none either.
//   - error: the error of a read that failed before the reply ended, such as
//     the error of a context that ended or io.ErrUnexpectedEOF for a
//     connection that closed early. The reason is then empty, since the text
//     read so far may be part of another.
func ReadReason(header http.Header, body io.Reader) (string, error) {
	mediaType := mediaTypeOf(header.Get("Content-Type"))
	if mediaType != plainText && mediaType != htmlText {
		return "", nil
	}

	// One byte past the limit tells a longer reply from one at the limit.
	var buffer [maxReplyLength + 1]byte

	read := 0

	// The loop tells the end of a reply from a failed read. io.ReadFull gives
	// io.ErrUnexpectedEOF for a short reply and for a body cut off alike.
	for read < len(buffer) {
		count, err := body.Read(buffer[read:])
		read += count

		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return "", fmt.Errorf("reading reply: %w", err)
		}
	}

	if read == len(buffer) {
		return "", nil
	}

	reply := bytes.TrimSpace(buffer[:read])
	if !utf8.Valid(reply) {
		return "", nil
	}

	reason := string(reply)

	if strings.ContainsFunc(reason, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return "", nil
	}

	// Text that is sent as HTML and holds the start or the end of a tag is
	// markup.
	if mediaType == htmlText && strings.ContainsAny(reason, "<>") {
		return "", nil
	}

	return reason, nil
}

// SplitPath reads the check out of the path of a ping URL, as [Ping.URL]
// writes it after an endpoint.
//
// A path that ends with a UUID names a check by it. Any other path ends with a
// ping key and a slug. The segments before them are the base path of the ping
// endpoint. Slashes around the path are ignored.
//
// Parameters:
//   - path: the path of the ping URL.
//
// Returns:
//   - base: the base path, without a slash at either end. It is empty for an
//     endpoint at the root of its host.
//   - key: the check's UUID, or the ping key before a slug. It is the whole
//     path when the path is one segment.
//   - slug: the check's slug, or an empty string after a UUID or in a path of
//     one segment.
func SplitPath(path string) (base, key, slug string) { //nolint:nonamedreturns // Same-type returns need names.
	path = strings.Trim(path, "/")

	// A UUID holds no slash. One that follows a slash is then the last segment.
	if start := len(path) - uuidLength; start > 0 && path[start-1] == '/' && isUUID(path[start:]) {
		return path[:start-1], path[start:], ""
	}

	// A path of one or two segments has no base path.
	first, rest, _ := strings.Cut(path, "/")
	if strings.IndexByte(rest, '/') < 0 {
		return "", first, rest
	}

	rest, slug, _ = strings.CutLast(path, "/")
	base, key, _ = strings.CutLast(rest, "/")

	return base, key, slug
}

// appendState adds a state to the path of a ping URL. Success adds nothing. Any
// other state adds a slash and its name or exit status.
//
// Parameters:
//   - target: the ping URL so far, which ends with the check.
//   - state: the state, in any case, or an empty string for success.
//
// Returns:
//   - []byte: the ping URL with the state.
//   - error: [ErrInvalidState] for any other state.
func appendState(target []byte, state string) ([]byte, error) {
	if state == "" {
		return target, nil
	}

	// Every exit status starts with a digit. No state's name does.
	if '0' <= state[0] && state[0] <= '9' {
		status, err := strconv.ParseUint(state, decimal, exitStatusBits)
		if err != nil {
			return nil, ErrInvalidState
		}

		return strconv.AppendUint(append(target, '/'), status, decimal), nil
	}

	// The longest name fills the buffer. A longer state is no name.
	var buffer [len(stateSuccess)]byte
	if len(state) > len(buffer) {
		return nil, ErrInvalidState
	}

	// Setting the case bit lower-cases an ASCII letter. It turns no other
	// byte into a letter. Only a name in ASCII letters then reads as a name.
	name := buffer[:len(state)]
	for i := range name {
		name[i] = state[i] | caseBit
	}

	switch string(name) {
	case stateSuccess:
		return target, nil
	case stateStart, stateFail, stateLog:
		return append(append(target, '/'), name...), nil
	default:
		return nil, ErrInvalidState
	}
}

// isPingKey reports whether text can be a project's ping key, which holds
// letters, digits, hyphens, and underscores.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - bool: whether text is a ping key. An empty text is none.
func isPingKey(text string) bool {
	if text == "" {
		return false
	}

	for i := range len(text) {
		switch char := text[i]; {
		case 'a' <= char && char <= 'z', 'A' <= char && char <= 'Z', '0' <= char && char <= '9', char == '-', char == '_':
		default:
			return false
		}
	}

	return true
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

	// The text is checked 8 bytes at a time. Each word has its hyphens turned
	// into zeros first. Every byte of a UUID is then a hexadecimal digit. The
	// last two words overlap, because 36 bytes are no whole number of words.
	invalid := notHexBits(word(text[0:])) |
		notHexBits(word(text[8:])^(hyphenToZero|hyphenToZero<<40)) |
		notHexBits(word(text[16:])^(hyphenToZero<<16|hyphenToZero<<56)) |
		notHexBits(word(text[24:])) |
		notHexBits(word(text[28:]))

	return invalid == 0
}

// mediaTypeOf returns the media type of a content type, without its
// parameters.
//
// Parameters:
//   - contentType: the value of a Content-Type header.
//
// Returns:
//   - string: the media type in lower case, such as "text/plain". It is empty
//     for a content type that cannot be parsed.
func mediaTypeOf(contentType string) string {
	// The servers send these two, which need no parsing.
	switch contentType {
	case plainText + charsetUTF8:
		return plainText
	case htmlText + charsetUTF8:
		return htmlText
	default:
	}

	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return ""
	}

	return mediaType
}

// notHexBits finds the bytes of a word that are no hexadecimal digit.
//
// Parameters:
//   - chars: the word, as [word] returns it.
//
// Returns:
//   - uint64: a word with the highest bit of a byte set where that byte of
//     chars is no hexadecimal digit. The bits are exact when every byte is
//     ASCII. A word with a byte outside ASCII never gives zero, because the
//     sums read no such byte as a digit.
func notHexBits(chars uint64) uint64 {
	// Adding the highest bit less a bound to an ASCII byte sets the byte's
	// highest bit when the byte is at or above the bound. Adding one less
	// sets it when the byte is above the bound. No sum of an ASCII byte
	// carries into the next byte.
	digit := (chars + lowBits*(highBit-'0')) & ^(chars + lowBits*(highBit-1-'9'))
	lower := chars | lowBits*caseBit
	letter := (lower + lowBits*(highBit-'a')) & ^(lower + lowBits*(highBit-1-'f'))

	return ^(digit | letter) & highBits
}

// word returns the first 8 bytes of a text as one number, with the first byte
// lowest.
//
// Parameters:
//   - text: the text, of 8 bytes or more.
//
// Returns:
//   - uint64: the word.
func word(text string) uint64 {
	// One bounds check covers the eight reads.
	_ = text[7]

	return uint64(text[0]) | uint64(text[1])<<8 | uint64(text[2])<<16 | uint64(text[3])<<24 |
		uint64(text[4])<<32 | uint64(text[5])<<40 | uint64(text[6])<<48 | uint64(text[7])<<56
}

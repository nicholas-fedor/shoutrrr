package serviceurl

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Limits and formats of a URL host.
const (
	// maxPort is the highest TCP port number.
	maxPort = 65535
	// decimalBase is the base a URL writes its port number in.
	decimalBase = 10
	// hostBufferSize is the stack room for writing a URL host.
	//
	// It holds a DNS name of 253 bytes and a port of up to six bytes with its
	// colon, rounded up to a multiple of 8 bytes. A longer URL host is written
	// on the heap.
	hostBufferSize = 264
)

// Errors for a URL whose host, path, or query does not parse, or for a
// value that does not fit its part of a URL.
var (
	// ErrInvalidHost indicates a URL host that is not a hostname, an IPv4
	// address, or an IPv6 address in brackets.
	ErrInvalidHost = errors.New("invalid URL host")
	// ErrInvalidPort indicates a URL port that is not a decimal number, or one
	// outside 1 to 65535 where a port number is read.
	ErrInvalidPort = errors.New("invalid URL port")
	// ErrInvalidQuery indicates a URL query with a malformed escape or a
	// semicolon separator.
	ErrInvalidQuery = errors.New("invalid URL query")
	// ErrInvalidPathSegment indicates a value that is not one path segment, as
	// [ValidatePathSegment] checks it, or a path with a "." or ".." segment.
	ErrInvalidPathSegment = errors.New("invalid URL path segment")
)

// hostTokenBytes marks the ASCII bytes that read back unchanged from a URL
// host. These are letters, digits, and the punctuation that [url.URL.String]
// writes unescaped. "%" reads back too, written as "%25". The colon and the
// brackets are not marked, since they read back as a port or an IPv6 address.
// A byte outside ASCII is not marked.
var hostTokenBytes = func() [256]bool {
	var table [256]bool

	for c := range table {
		table[c] = 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' ||
			strings.IndexByte(`-._~!$&'()*+,;=<>"%`, byte(c)) >= 0
	}

	return table
}()

// Userinfo returns the user info of a URL with an optional user and password.
// Unlike [url.UserPassword], an empty password writes no password, and an
// empty user and password give no user info at all.
//
// Parameters:
//   - user: the user name, or an empty string for none.
//   - password: the password, or an empty string for none.
//
// Returns:
//   - *url.Userinfo: the user info, or nil when the user and password are both
//     empty.
func Userinfo(user, password string) *url.Userinfo {
	if password != "" {
		return url.UserPassword(user, password)
	} else if user != "" {
		return url.User(user)
	}

	return nil
}

// SplitHost splits the Host of serviceURL into its hostname and port.
//
// An IPv6 address must be enclosed in brackets, which the returned hostname
// leaves out, and brackets may enclose only an IPv6 address, as [url.Parse]
// requires. [url.Parse] accepts an unbracketed IPv6 address such as ::1 but
// splits it at its last colon, and [url.URL.Hostname] and [url.URL.Port] keep a
// non-numeric port of a hand-built URL in the hostname, so both are rejected
// here rather than read as a different host.
//
// A port must pass [ValidatePort].
//
// Parameters:
//   - serviceURL: the URL whose Host to split.
//
// Returns:
//   - host: the hostname, without brackets, or "" when the URL has none.
//   - port: the decimal port, or "" when the URL has none.
//   - err: [ErrInvalidHost] for an unbracketed host with several colons or a
//     character a URL host cannot hold, a malformed bracket, or brackets
//     around anything but an IPv6 address. An error wrapping [ErrInvalidPort]
//     for a port that is not a number from 1 to 65535.
func SplitHost(serviceURL *url.URL) (host, port string, err error) { //nolint:nonamedreturns // Same-type returns need names.
	host, port, err = splitURLHost(serviceURL.Host)
	if err != nil {
		return "", "", err
	}

	if _, err := ParsePort(port); err != nil {
		return "", "", err
	}

	return host, port, nil
}

// SplitHostPortNumber splits the Host of serviceURL into its hostname and
// port number, reading it as [SplitHost] does.
//
// Parameters:
//   - serviceURL: the URL whose Host to split.
//
// Returns:
//   - string: the hostname, without brackets, or "" when the URL has none.
//   - uint16: the port, or 0 when the URL has none.
//   - error: the error [SplitHost] returns for the Host.
func SplitHostPortNumber(serviceURL *url.URL) (string, uint16, error) {
	host, port, err := splitURLHost(serviceURL.Host)
	if err != nil {
		return "", 0, err
	}

	number, err := ParsePort(port)
	if err != nil {
		return "", 0, err
	}

	return host, number, nil
}

// ParsePort reads the text of a URL port as a TCP port number, which must pass
// [ValidatePort].
//
// Parameters:
//   - port: the decimal port, or "" when the URL has none.
//
// Returns:
//   - uint16: the port, or 0 when port is empty.
//   - error: an error wrapping [ErrInvalidPort] for a port that is not a number
//     from 1 to 65535.
func ParsePort(port string) (uint16, error) {
	if port == "" {
		return 0, nil
	}

	number, err := strconv.ParseUint(port, decimalBase, 16)
	if err != nil {
		return 0, fmt.Errorf("%w: %q must be 1 to 65535", ErrInvalidPort, port)
	}

	if err := ValidatePort(int(number)); err != nil {
		return 0, err
	}

	return uint16(number), nil
}

// ValidatePort checks that a port number can reach a server. A port is a
// 16-bit number and port 0 is reserved, so it must be 1 to 65535.
//
// Parameters:
//   - port: the port.
//
// Returns:
//   - error: an error wrapping [ErrInvalidPort] for a port outside 1 to 65535,
//     or nil.
func ValidatePort(port int) error {
	if port < 1 || port > maxPort {
		return fmt.Errorf("%w: %d must be 1 to 65535", ErrInvalidPort, port)
	}

	return nil
}

// ValidateHostToken checks a token that a service URL carries as its host as
// written, such as an API key or a webhook ID.
//
// The token must read back unchanged from the URL that [url.URL.String] writes
// for it. A colon or a bracket would read back as a port or an IPv6 address.
// Other ASCII characters that a URL host cannot hold, such as a slash or a
// space, make the URL fail to parse. Characters outside ASCII are written
// escaped and read back unchanged.
//
// Parameters:
//   - token: the token.
//
// Returns:
//   - error: [ErrInvalidHost] for a token that would not read back unchanged,
//     or nil.
func ValidateHostToken(token string) error {
	for i := range len(token) {
		if c := token[i]; c < utf8.RuneSelf && !hostTokenBytes[c] {
			return ErrInvalidHost
		}
	}

	return nil
}

// ValidatePathSegment checks a value that a service sends as one segment of a
// request path, such as a webhook token.
//
// A value is one segment when it is not empty, holds no slash, and is not "."
// or "..". Escaping with [url.PathEscape] keeps a question mark or hash in the
// segment, but "." and ".." need no escape and would walk the path. A slash
// would fill two segments of the service URL the value came from.
//
// Parameters:
//   - value: the value.
//
// Returns:
//   - error: [ErrInvalidPathSegment] for a value that is not one segment, or
//     nil.
func ValidatePathSegment(value string) error {
	if value == "" || value == "." || value == ".." || strings.IndexByte(value, '/') >= 0 {
		return ErrInvalidPathSegment
	}

	return nil
}

// SplitEscapedPath splits an escaped URL path, such as the one
// [url.URL.EscapedPath] returns, at its slashes and decodes each segment. An
// escaped slash, %2F, stays inside its segment, where splitting the decoded
// path would read it as a separator. A leading slash gives an empty first
// segment, as [strings.Split] does.
//
// Parameters:
//   - escapedPath: the escaped path.
//
// Returns:
//   - []string: the decoded segments. A segment with a malformed escape is
//     kept as written.
func SplitEscapedPath(escapedPath string) []string {
	segments := strings.Split(escapedPath, "/")

	for i, segment := range segments {
		// A segment without a % has nothing to decode.
		if strings.IndexByte(segment, '%') < 0 {
			continue
		}

		if decoded, err := url.PathUnescape(segment); err == nil {
			segments[i] = decoded
		}
	}

	return segments
}

// JoinEscapedPath writes each value as one segment of a URL path, after a
// slash. It returns the path both decoded and escaped. Set them as the Path
// and RawPath of a [url.URL], so a slash in a value goes out as %2F and
// [SplitEscapedPath] reads the value back whole. No values give the path "/".
//
// Parameters:
//   - values: the values, one per segment.
//
// Returns:
//   - path: the decoded path, for [url.URL.Path].
//   - rawPath: the path with each value escaped by [url.PathEscape], for
//     [url.URL.RawPath]. It is empty when no value needs an escape, as
//     [url.URL] leaves it for a path its own encoding writes.
func JoinEscapedPath(values []string) (path, rawPath string) { //nolint:nonamedreturns // Same-type returns need names.
	if len(values) == 0 {
		return "/", ""
	}

	size := len(values)
	for _, value := range values {
		size += len(value)
	}

	var decoded, escaped strings.Builder

	decoded.Grow(size)

	// The escaped path starts at the first value that escaping changes, as a
	// copy of the decoded path so far. An escape always lengthens a value.
	escaping := false

	for _, value := range values {
		escapedValue := url.PathEscape(value)
		if !escaping && len(escapedValue) != len(value) {
			escaping = true

			escaped.Grow(size)
			escaped.WriteString(decoded.String())
		}

		decoded.WriteByte('/')
		decoded.WriteString(value)

		if escaping {
			escaped.WriteByte('/')
			escaped.WriteString(escapedValue)
		}
	}

	return decoded.String(), escaped.String()
}

// FixedHost returns the host to use for a service whose provider has only the given
// hosts. A name in another letter case gives the host as the provider writes it.
//
// Any other host is returned unchanged. The caller must reject it, because it would
// receive the service's credentials.
//
// Parameters:
//   - host: the configured host. An empty one gives the default.
//   - defaultHost: the provider's default host.
//   - others: the provider's other hosts.
//
// Returns:
//   - string: the host.
func FixedHost(host, defaultHost string, others ...string) string {
	if host == "" || strings.EqualFold(host, defaultHost) {
		return defaultHost
	}

	for _, other := range others {
		if strings.EqualFold(host, other) {
			return other
		}
	}

	return host
}

// ValidatePathSegments checks a path that a service puts into a request path
// as several segments, such as a server's base path. Each "." or ".." segment
// would walk the request path, so the path may hold neither. Empty segments,
// such as those a leading or trailing slash gives, are accepted.
//
// Parameters:
//   - path: the path, with its segments separated by slashes.
//
// Returns:
//   - error: [ErrInvalidPathSegment] for a path with a "." or ".." segment, or
//     nil.
func ValidatePathSegments(path string) error {
	// A path without a dot has no "." or ".." segment.
	if strings.IndexByte(path, '.') < 0 {
		return nil
	}

	for path != "" {
		segment, rest, _ := strings.Cut(path, "/")
		if segment == "." || segment == ".." {
			return ErrInvalidPathSegment
		}

		path = rest
	}

	return nil
}

// JoinHost writes host and port as the Host of a URL.
//
// An IPv6 host is enclosed in brackets whether or not a port follows it, so
// [SplitHost] reads the same host and port back.
//
// Parameters:
//   - host: the hostname or IP address, without brackets.
//   - port: the decimal port, or "" for none.
//
// Returns:
//   - string: the URL host, such as example.com:8080 or [::1].
func JoinHost(host, port string) string {
	if port == "" && !strings.Contains(host, ":") {
		return host
	}

	var buffer [hostBufferSize]byte

	urlHost := appendHost(buffer[:0], host)
	if port != "" {
		urlHost = append(urlHost, ':')
		urlHost = append(urlHost, port...)
	}

	return string(urlHost)
}

// ValidateHostName checks a hostname that a config keeps apart from its port.
//
// Such a hostname is written into a URL with its port by [JoinHost], which
// brackets any host holding a colon. So the hostname is an IPv6 address, or a
// name that reads back unchanged as a URL host, as [ValidateHostToken]
// describes. Any other hostname would name another host and port, or fail to
// parse. An empty hostname passes, for the config's own check of a missing
// host.
//
// Parameters:
//   - host: the hostname, without brackets.
//
// Returns:
//   - error: [ErrInvalidHost] for a hostname with a bracket, a colon outside
//     an IPv6 address, or another character a URL host cannot hold.
//     Otherwise nil.
func ValidateHostName(host string) error {
	// A host that passes as a token holds no colon, so only a host that fails
	// can be an IPv6 address.
	err := ValidateHostToken(host)
	if err == nil || isIPv6(host) {
		return nil
	}

	return err
}

// JoinHostPortNumber writes host and a port number as the Host of a URL, as
// [JoinHost] does.
//
// Port 0 stands for no port, so a config without one writes a URL that reads
// back with its default port.
//
// Parameters:
//   - host: the hostname or IP address, without brackets.
//   - port: the port, or 0 for none.
//
// Returns:
//   - string: the URL host, such as example.com:8080 or [::1].
func JoinHostPortNumber(host string, port int) string {
	if port == 0 {
		return JoinHost(host, "")
	}

	var buffer [hostBufferSize]byte

	urlHost := append(appendHost(buffer[:0], host), ':')
	urlHost = strconv.AppendInt(urlHost, int64(port), decimalBase)

	return string(urlHost)
}

// ParseQuery parses the query of serviceURL.
//
// [url.URL.Query] silently drops each pair it cannot parse, so a setting with a
// malformed escape would be ignored. ParseQuery reports it instead.
//
// Parameters:
//   - serviceURL: the URL whose query to parse.
//
// Returns:
//   - url.Values: the query values.
//   - error: an error wrapping [ErrInvalidQuery] when a pair has a malformed
//     escape or the query uses a semicolon separator.
func ParseQuery(serviceURL *url.URL) (url.Values, error) {
	query, err := url.ParseQuery(serviceURL.RawQuery)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidQuery, err)
	}

	return query, nil
}

// splitURLHost splits the Host of a URL into its hostname and port text, as
// [SplitHost] describes, without reading the port as a number.
//
// Parameters:
//   - urlHost: the URL's Host.
//
// Returns:
//   - host: the hostname, without brackets.
//   - port: the text after the port colon, or "".
//   - err: [ErrInvalidHost] for a host that [SplitHost] rejects.
func splitURLHost(urlHost string) (host, port string, err error) { //nolint:nonamedreturns // Same-type returns need names.
	if rest, bracketed := strings.CutPrefix(urlHost, "["); bracketed {
		var found bool
		if host, rest, found = strings.Cut(rest, "]"); !found {
			return "", "", ErrInvalidHost
		}

		// RFC 3986 brackets only an IP literal, and url.Parse accepts only an
		// IPv6 address there, so a host built in code is held to the same rule.
		if !isIPv6(host) {
			return "", "", ErrInvalidHost
		}

		if rest != "" {
			if port, found = strings.CutPrefix(rest, ":"); !found {
				return "", "", ErrInvalidHost
			}
		}

		return host, port, nil
	}

	// An unbracketed host holds no colon, so a colon in the port means the
	// URL host has more than one.
	host, port, _ = strings.Cut(urlHost, ":")
	if strings.Contains(port, ":") {
		return "", "", ErrInvalidHost
	}

	// url.Parse never puts a slash, an at sign, or a space in a host, so a host
	// built in code is held to the same rule.
	if err := ValidateHostToken(host); err != nil {
		return "", "", err
	}

	return host, port, nil
}

// appendHost appends host to a URL host being written, in brackets when it
// holds a colon. Only an IPv6 address holds one, and the brackets keep its
// colons apart from the port's.
//
// Parameters:
//   - urlHost: the URL host written so far.
//   - host: the hostname or IP address, without brackets.
//
// Returns:
//   - []byte: the URL host with host appended.
func appendHost(urlHost []byte, host string) []byte {
	if !strings.Contains(host, ":") {
		return append(urlHost, host...)
	}

	urlHost = append(urlHost, '[')
	urlHost = append(urlHost, host...)

	return append(urlHost, ']')
}

// isIPv6 reports whether host is an IPv6 address, with an optional zone, that
// a URL host can hold between brackets.
//
// Parameters:
//   - host: the host, without brackets.
//
// Returns:
//   - bool: whether host is such an IPv6 address.
func isIPv6(host string) bool {
	// Every IPv6 address holds a colon. Skipping the parse for a host without
	// one avoids the error that a failed parse allocates.
	if !strings.Contains(host, ":") {
		return false
	}

	addr, err := netip.ParseAddr(host)
	if err != nil || !addr.Is6() {
		return false
	}

	// netip accepts any text as a zone, but url.Parse reads back only a zone of
	// ASCII characters that a host holds unescaped. Those include colons, as in
	// an interface alias such as eth0:1. Spaces read back too, since Windows
	// interface names hold them. A zone with a slash, a bracket, or a character
	// outside ASCII makes the URL fail to parse, or ends the brackets early.
	zone := addr.Zone()
	for i := range len(zone) {
		if c := zone[i]; c != ' ' && c != ':' && !hostTokenBytes[c] {
			return false
		}
	}

	return true
}

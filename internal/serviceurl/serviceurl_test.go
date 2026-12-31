package serviceurl

import (
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Sinks keep the results of measured calls, so the compiler cannot drop the
// calls.
var (
	// hostSink keeps a URL host.
	hostSink string
	// pathSink keeps the decoded path of a joined path.
	pathSink string
	// rawPathSink keeps the escaped path of a joined path.
	rawPathSink string
)

// TestUserinfo verifies that Userinfo keeps a user and a password, writes no
// password when it is empty, and gives no user info for an empty user and
// password.
func TestUserinfo(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		user         string
		password     string
		wantUsername string
		wantPassword string
		wantNil      bool
	}{
		{
			name:         "returns user with password when both provided",
			user:         "admin",
			password:     "secret",
			wantUsername: "admin",
			wantPassword: "secret",
			wantNil:      false,
		},
		{
			name:         "returns user without password when only user provided",
			user:         "admin",
			password:     "",
			wantUsername: "admin",
			wantPassword: "",
			wantNil:      false,
		},
		{
			name:         "returns nil when neither user nor password provided",
			user:         "",
			password:     "",
			wantUsername: "",
			wantPassword: "",
			wantNil:      true,
		},
		{
			name:         "returns user with password when user is empty but password is provided",
			user:         "",
			password:     "secret",
			wantUsername: "",
			wantPassword: "secret",
			wantNil:      false,
		},
		{
			name:         "handles special characters in credentials",
			user:         "user@domain.com",
			password:     "p@ssw0rd!#$%",
			wantUsername: "user@domain.com",
			wantPassword: "p@ssw0rd!#$%",
			wantNil:      false,
		},
		{
			name:         "handles unicode characters",
			user:         "用户",
			password:     "密码",
			wantUsername: "用户",
			wantPassword: "密码",
			wantNil:      false,
		},
		{
			name:         "handles very long credentials",
			user:         "averylongusernamethatcouldbeused",
			password:     "anextremelylongpasswordthatnobodyshouldusebutwestilltest",
			wantUsername: "averylongusernamethatcouldbeused",
			wantPassword: "anextremelylongpasswordthatnobodyshouldusebutwestilltest",
			wantNil:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := Userinfo(tt.user, tt.password)

			if tt.wantNil {
				assert.Nil(t, got, "Userinfo(%q, %q) should return nil", tt.user, tt.password)
			} else {
				assert.NotNil(t, got, "Userinfo(%q, %q) should not return nil", tt.user, tt.password)
				assert.Equal(t, tt.wantUsername, got.Username(), "Username mismatch")
				gotPassword, hasPassword := got.Password()
				assert.Equal(t, tt.wantPassword, gotPassword, "Password mismatch")
				assert.Equal(t, tt.wantPassword != "", hasPassword, "Password presence mismatch")
			}
		})
	}
}

// TestSplitHost verifies that SplitHost returns the hostname without
// brackets and the port of a URL's Host.
//
// It rejects an unbracketed host with several colons and a port that is not a
// number, which url.Parse either splits at the wrong colon or only lets through
// in a hand-built URL. It also rejects a port outside 1 to 65535, and brackets
// around anything but an IPv6 address, as url.Parse does.
func TestSplitHost(t *testing.T) {
	t.Parallel()

	// tests lists URL hosts with the hostname and port, or error,
	// SplitHost should return.
	tests := []struct {
		wantErr  error
		name     string
		host     string
		wantHost string
		wantPort string
	}{
		{name: "empty", host: ""},
		{name: "hostname", host: "example.com", wantHost: "example.com"},
		{name: "hostname and port", host: "example.com:8080", wantHost: "example.com", wantPort: "8080"},
		{name: "hostname and empty port", host: "example.com:", wantHost: "example.com"},
		{name: "port only", host: ":8080", wantPort: "8080"},
		{name: "IPv4 and port", host: "192.0.2.1:25", wantHost: "192.0.2.1", wantPort: "25"},
		{name: "bracketed IPv6", host: "[::1]", wantHost: "::1"},
		{name: "bracketed IPv6 and port", host: "[2001:db8::1]:8443", wantHost: "2001:db8::1", wantPort: "8443"},
		{name: "bracketed IPv6 and empty port", host: "[::1]:", wantHost: "::1"},
		{name: "bracketed IPv6 with a zone", host: "[fe80::1%en0]:80", wantHost: "fe80::1%en0", wantPort: "80"},
		{name: "bracketed IPv6 with a VLAN zone", host: "[fe80::1%eth0.10]", wantHost: "fe80::1%eth0.10"},
		{name: "bracketed IPv6 with a space in its zone", host: "[fe80::1%Ethernet 2]:80", wantHost: "fe80::1%Ethernet 2", wantPort: "80"},
		{name: "bracketed IPv6 with a slash in its zone", host: "[fe80::1%a/b]:80", wantErr: ErrInvalidHost},
		{name: "bracketed IPv6 with a bracket in its zone", host: "[fe80::1%a]b]:80", wantErr: ErrInvalidHost},
		{name: "bracketed IPv6 with a non-ASCII zone", host: "[fe80::1%\u00fc]", wantErr: ErrInvalidHost},
		{name: "unbracketed IPv6", host: "::1", wantErr: ErrInvalidHost},
		{name: "unbracketed IPv6 and port", host: "2001:db8::1:8443", wantErr: ErrInvalidHost},
		{name: "unclosed bracket", host: "[::1", wantErr: ErrInvalidHost},
		{name: "text after the bracket", host: "[::1]x", wantErr: ErrInvalidHost},
		{name: "bracketed hostname", host: "[srv.example]", wantErr: ErrInvalidHost},
		{name: "bracketed hostname and port", host: "[ha.local:8123]", wantErr: ErrInvalidHost},
		{name: "bracketed IPv4", host: "[192.0.2.1]:80", wantErr: ErrInvalidHost},
		{name: "bracketed IPv4-mapped IPv6", host: "[::ffff:192.0.2.1]", wantHost: "::ffff:192.0.2.1"},
		{name: "host with a slash", host: "srv/evil:80", wantErr: ErrInvalidHost},
		{name: "host with an at sign", host: "user@srv", wantErr: ErrInvalidHost},
		{name: "non-numeric port", host: "example.com:abc", wantErr: ErrInvalidPort},
		{name: "non-numeric port after IPv6", host: "[::1]:abc", wantErr: ErrInvalidPort},
		{name: "highest port", host: "example.com:65535", wantHost: "example.com", wantPort: "65535"},
		{name: "port 0", host: "example.com:0", wantErr: ErrInvalidPort},
		{name: "port past 65535", host: "example.com:65536", wantErr: ErrInvalidPort},
		{name: "port past 65535 after IPv6", host: "[::1]:99999", wantErr: ErrInvalidPort},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			host, port, err := SplitHost(&url.URL{Host: tt.host})

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantHost, host)
			assert.Equal(t, tt.wantPort, port)
		})
	}
}

// TestSplitHostEscapedZone verifies that SplitHost accepts an IPv6 zone
// read from a URL that wrote one of its characters escaped.
//
// Windows interface names hold spaces, written as %20, and an interface alias
// holds a colon, which may be written as %3A. url.Parse decodes both.
func TestSplitHostEscapedZone(t *testing.T) {
	t.Parallel()

	// tests lists service URLs with the hostname SplitHost should return.
	tests := []struct {
		name     string
		rawURL   string
		wantHost string
	}{
		{name: "space", rawURL: "svc://[fe80::1%25Ethernet%202]:80/", wantHost: "fe80::1%Ethernet 2"},
		{name: "colon", rawURL: "svc://[fe80::1%25eth%3A0]:80/", wantHost: "fe80::1%eth:0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			serviceURL, err := url.Parse(tt.rawURL)
			require.NoError(t, err)

			host, port, err := SplitHost(serviceURL)
			require.NoError(t, err)
			assert.Equal(t, tt.wantHost, host)
			assert.Equal(t, "80", port)
		})
	}
}

// TestSplitHostPortNumber verifies that SplitHostPortNumber reads a URL's Host
// as SplitHost does, with the port as a number.
//
// A URL without a port gives port 0, and a host or port that SplitHost
// rejects fails the same way.
func TestSplitHostPortNumber(t *testing.T) {
	t.Parallel()

	// tests lists URL hosts with the hostname and port, or error,
	// SplitHostPortNumber should return.
	tests := []struct {
		wantErr  error
		name     string
		host     string
		wantHost string
		wantPort uint16
	}{
		{name: "no port", host: "example.com", wantHost: "example.com"},
		{name: "port", host: "example.com:8080", wantHost: "example.com", wantPort: 8080},
		{name: "bracketed IPv6 and port", host: "[2001:db8::1]:8443", wantHost: "2001:db8::1", wantPort: 8443},
		{name: "unbracketed IPv6", host: "::1", wantErr: ErrInvalidHost},
		{name: "port 0", host: "example.com:0", wantErr: ErrInvalidPort},
		{name: "port past 65535", host: "example.com:65536", wantErr: ErrInvalidPort},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			host, port, err := SplitHostPortNumber(&url.URL{Host: tt.host})

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantHost, host)
			assert.Equal(t, tt.wantPort, port)
		})
	}
}

// TestValidateHostName verifies that a hostname kept apart from its port may
// hold a colon only as an IPv6 address.
//
// A bracket, a slash, or an at sign fails too, since a URL host cannot hold
// one. The same holds for such a character in an IPv6 zone.
func TestValidateHostName(t *testing.T) {
	t.Parallel()

	for _, host := range []string{"", "srv.example", "192.0.2.1", "2001:db8::1", "fe80::1%en0", "fe80::1%eth0.10", "fe80::1%Ethernet 2", "fe80::1%eth0:1"} {
		require.NoError(t, ValidateHostName(host), host)
	}

	for _, host := range []string{"srv.example:443", "[2001:db8::1]", "192.0.2.1:80", "srv[1]", "srv/evil", "user@srv", "fe80::1%a/b", "fe80::1%a@b"} {
		require.ErrorIs(t, ValidateHostName(host), ErrInvalidHost, host)
	}
}

// TestValidatePort verifies that a port from 1 to 65535 passes and that 0, a
// negative port, and one past 65535 fail with ErrInvalidPort.
func TestValidatePort(t *testing.T) {
	t.Parallel()

	for _, port := range []int{1, 8080, 65535} {
		require.NoError(t, ValidatePort(port), port)
	}

	for _, port := range []int{0, -1, 65536} {
		require.ErrorIs(t, ValidatePort(port), ErrInvalidPort, port)
	}
}

// TestJoinHostPortNumber verifies that a port number follows the host and that
// port 0 writes the host alone. An IPv6 host keeps its brackets with or
// without a port.
//
// Each URL host must allocate only the string it returns, and a host that
// needs nothing added must not allocate at all. A host longer than the stack
// buffer also allocates the buffer it is written in.
func TestJoinHostPortNumber(t *testing.T) { //nolint:paralleltest // AllocsPerRun cannot run in a parallel test.
	longHost := strings.Repeat("a", hostBufferSize)

	// tests lists hosts and ports with the URL host each writes and the
	// allocations it may make.
	tests := []struct {
		name   string
		host   string
		want   string
		port   int
		allocs float64
	}{
		{name: "hostname and port", host: "example.com", port: 8080, want: "example.com:8080", allocs: 1},
		{name: "one-digit port", host: "example.com", port: 1, want: "example.com:1", allocs: 1},
		{name: "highest port", host: "example.com", port: 65535, want: "example.com:65535", allocs: 1},
		{name: "hostname alone", host: "example.com", port: 0, want: "example.com", allocs: 0},
		{name: "IPv6 and port", host: "::1", port: 443, want: "[::1]:443", allocs: 1},
		{name: "IPv6 alone", host: "::1", port: 0, want: "[::1]", allocs: 1},
		{name: "host longer than the buffer", host: longHost, port: 443, want: longHost + ":443", allocs: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, JoinHostPortNumber(tt.host, tt.port))

			allocs := testing.AllocsPerRun(100, func() { hostSink = JoinHostPortNumber(tt.host, tt.port) })
			assert.InDelta(t, tt.allocs, allocs, 0)
		})
	}
}

// TestParsePort verifies that a URL port reads as its number and an empty
// port as 0. A port outside 1 to 65535 or not a number is rejected.
func TestParsePort(t *testing.T) {
	t.Parallel()

	// tests lists ports with the number each reads as.
	tests := []struct {
		port string
		want uint16
	}{
		{port: "", want: 0},
		{port: "1", want: 1},
		{port: "8080", want: 8080},
		{port: "65535", want: 65535},
	}

	for _, tt := range tests {
		t.Run(tt.port, func(t *testing.T) {
			t.Parallel()

			got, err := ParsePort(tt.port)

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}

	for _, port := range []string{"0", "65536", "99999", "-1", "port"} {
		t.Run("invalid "+port, func(t *testing.T) {
			t.Parallel()

			_, err := ParsePort(port)

			require.ErrorIs(t, err, ErrInvalidPort)
		})
	}
}

// TestValidatePathSegment verifies that a value is accepted as one path
// segment unless it is empty, holds a slash, or is "." or "..". Characters that
// escaping keeps in the segment, such as a question mark, are accepted.
func TestValidatePathSegment(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"token", "a?b", "a#b", "a%zz", "...", ".a"} {
		require.NoError(t, ValidatePathSegment(value), value)
	}

	for _, value := range []string{"", ".", "..", "a/b", "/", "../x"} {
		require.ErrorIs(t, ValidatePathSegment(value), ErrInvalidPathSegment, value)
	}
}

// TestSplitEscapedPath verifies that an escaped path is split at its slashes
// before each segment is decoded, so an escaped slash stays in its segment. A
// segment with a malformed escape is kept as written.
func TestSplitEscapedPath(t *testing.T) {
	t.Parallel()

	// tests lists escaped paths with the segments each should give.
	tests := []struct {
		path string
		want []string
	}{
		{path: "", want: []string{""}},
		{path: "/a/b", want: []string{"", "a", "b"}},
		{path: "/a%2Fb/c", want: []string{"", "a/b", "c"}},
		{path: "/%23room/caf%C3%A9", want: []string{"", "#room", "caf\u00e9"}},
		{path: "/a%zz/b", want: []string{"", "a%zz", "b"}},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, SplitEscapedPath(tt.path), tt.path)
	}
}

// TestJoinEscapedPath verifies that values are written as path segments, with
// a slash and other reserved characters escaped only in the raw path, and that
// a URL with both reads each value back whole.
//
// A path that needs no escape must allocate only its one string and leaves the
// raw path empty. A path that does also allocates the escaped path and each
// escaped value.
func TestJoinEscapedPath(t *testing.T) { //nolint:paralleltest // AllocsPerRun cannot run in a parallel test.
	// tests lists values with the decoded and escaped paths each writes and
	// the allocations it may make.
	tests := []struct {
		name    string
		values  []string
		path    string
		rawPath string
		allocs  float64
	}{
		{
			name:    "values that need no escape",
			values:  []string{"api", "webhooks", "123", "token"},
			path:    "/api/webhooks/123/token",
			rawPath: "",
			allocs:  1,
		},
		{
			name:    "escapes after values that need none",
			values:  []string{"+15551234567", "group.ab/+cd==", "#tag", "a b?c"},
			path:    "/+15551234567/group.ab/+cd==/#tag/a b?c",
			rawPath: "/+15551234567/group.ab%2F+cd==/%23tag/a%20b%3Fc",
			allocs:  5,
		},
		{
			name:    "escape in the first value",
			values:  []string{"a/b", "c"},
			path:    "/a/b/c",
			rawPath: "/a%2Fb/c",
			allocs:  3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, rawPath := JoinEscapedPath(tt.values)

			assert.Equal(t, tt.path, path)
			assert.Equal(t, tt.rawPath, rawPath)

			parsed, err := url.Parse((&url.URL{Scheme: "x", Host: "h", Path: path, RawPath: rawPath}).String())
			require.NoError(t, err)
			assert.Equal(t, append([]string{""}, tt.values...), SplitEscapedPath(parsed.EscapedPath()))

			allocs := testing.AllocsPerRun(100, func() { pathSink, rawPathSink = JoinEscapedPath(tt.values) })
			assert.InDelta(t, tt.allocs, allocs, 0)
		})
	}

	path, rawPath := JoinEscapedPath(nil)
	assert.Equal(t, "/", path)
	assert.Empty(t, rawPath)
}

// TestValidatePathSegments verifies that a path is accepted unless one of its
// segments is "." or "..". Empty segments and names that only start or end
// with a dot are accepted.
func TestValidatePathSegments(t *testing.T) {
	t.Parallel()

	for _, path := range []string{"", "/", "base", "/base/path/", "a//b", ".a/b.", "...", "a?b#c"} {
		require.NoError(t, ValidatePathSegments(path), path)
	}

	for _, path := range []string{".", "..", "/..", "../x", "a/./b", "a/../b", "a/..", "/./"} {
		require.ErrorIs(t, ValidatePathSegments(path), ErrInvalidPathSegment, path)
	}
}

// TestValidateHostToken verifies that a token is accepted unless it would not
// read back unchanged from a URL host. A colon or a bracket reads back as a
// port or an IPv6 address. A slash, a space, or @ makes the URL fail to parse.
func TestValidateHostToken(t *testing.T) {
	t.Parallel()

	for _, token := range []string{"token", "abc-123_XYZ", "", "+15551234567", "o.a~b%c", "\u00e9t\u00e9"} {
		require.NoError(t, ValidateHostToken(token), token)
	}

	for _, token := range []string{"token:443", "[token]", "a[b", "a]b", ":", "a/b", "a b", "a@b", "a?b", "a#b", "a\x00b"} {
		require.ErrorIs(t, ValidateHostToken(token), ErrInvalidHost, token)
	}
}

// TestJoinHost verifies that JoinHost writes a hostname and optional
// port as the Host of a URL, with an IPv6 hostname in brackets whether or not a
// port follows it, and that SplitHost reads it back.
//
// Each URL host must allocate only the string it returns, and a host that
// needs nothing added must not allocate at all.
func TestJoinHost(t *testing.T) { //nolint:paralleltest // AllocsPerRun cannot run in a parallel test.
	// tests lists hostnames and ports with the URL host JoinHost should
	// write and the allocations it may make.
	tests := []struct {
		name   string
		host   string
		port   string
		want   string
		allocs float64
	}{
		{name: "hostname", host: "example.com", want: "example.com", allocs: 0},
		{name: "hostname and port", host: "example.com", port: "8080", want: "example.com:8080", allocs: 1},
		{name: "port only", port: "8080", want: ":8080", allocs: 1},
		{name: "empty", want: "", allocs: 0},
		{name: "IPv6", host: "::1", want: "[::1]", allocs: 1},
		{name: "IPv6 and port", host: "2001:db8::1", port: "8443", want: "[2001:db8::1]:8443", allocs: 1},
		{name: "IPv6 with a zone", host: "fe80::1%en0", port: "80", want: "[fe80::1%en0]:80", allocs: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := JoinHost(tt.host, tt.port)
			assert.Equal(t, tt.want, got)

			host, port, err := SplitHost(&url.URL{Host: got})
			require.NoError(t, err)
			assert.Equal(t, tt.host, host)
			assert.Equal(t, tt.port, port)

			allocs := testing.AllocsPerRun(100, func() { hostSink = JoinHost(tt.host, tt.port) })
			assert.InDelta(t, tt.allocs, allocs, 0)
		})
	}
}

// TestParseQuery verifies that ParseQuery returns the query values of a
// URL and rejects a malformed escape or a semicolon separator, which
// url.URL.Query drops without an error.
func TestParseQuery(t *testing.T) {
	t.Parallel()

	// tests lists raw queries with the values, or error, ParseQuery should
	// return.
	tests := []struct {
		want     url.Values
		wantErr  error
		name     string
		rawQuery string
	}{
		{name: "empty", rawQuery: "", want: url.Values{}},
		{name: "values", rawQuery: "a=1&b=x%20y&a=2", want: url.Values{"a": {"1", "2"}, "b": {"x y"}}},
		{name: "key without a value", rawQuery: "a", want: url.Values{"a": {""}}},
		{name: "malformed escape in a value", rawQuery: "a=1&b=%zz", wantErr: ErrInvalidQuery},
		{name: "malformed escape in a key", rawQuery: "%zz=1", wantErr: ErrInvalidQuery},
		{name: "semicolon separator", rawQuery: "a=1;b=2", wantErr: ErrInvalidQuery},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			query, err := ParseQuery(&url.URL{RawQuery: tt.rawQuery})

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, query)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, query)
		})
	}
}

// TestFixedHost verifies that a provider's host is returned as the provider
// writes it, an empty host gives the default, and any other host is unchanged.
func TestFixedHost(t *testing.T) {
	t.Parallel()

	// tests lists hosts with the host to use for a provider with two hosts.
	tests := []struct {
		name string
		host string
		want string
	}{
		{name: "empty", host: "", want: "a.example"},
		{name: "default", host: "a.example", want: "a.example"},
		{name: "default in another letter case", host: "A.Example", want: "a.example"},
		{name: "other host in another letter case", host: "B.EXAMPLE", want: "b.example"},
		{name: "unknown host", host: "Evil.example", want: "Evil.example"},
		{name: "default with a port", host: "a.example:443", want: "a.example:443"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, FixedHost(tt.host, "a.example", "b.example"))
		})
	}
}

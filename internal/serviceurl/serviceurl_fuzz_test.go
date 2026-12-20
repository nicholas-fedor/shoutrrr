package serviceurl

import (
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// FuzzValidateHostToken checks that ValidateHostToken accepts a token exactly
// when it reads back unchanged, as both the host and the host name, from the
// URL that url.URL.String writes for it, and holds no colon or bracket. A lone
// bracket can read back unchanged, but brackets and colons are rejected
// everywhere, since they read back as a port or an IPv6 address in other
// tokens. Seeds hold accepted tokens and tokens with a port or brackets. Others
// hold characters a host cannot hold.
func FuzzValidateHostToken(f *testing.F) {
	for _, seed := range []string{"token", "o.abc-123_X~", "a%41", "+15551234567", "key:443", "[::1]", "a/b", "a b", "a@b", "a?b#c", "\u00e9t\xff"} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, token string) {
		if token == "" {
			t.Skip()
		}

		parsed, err := url.Parse((&url.URL{Scheme: "x", Host: token}).String())
		readsBack := err == nil && parsed.Host == token && parsed.Hostname() == token
		want := readsBack && !strings.ContainsAny(token, ":[]")

		assert.Equal(t, want, ValidateHostToken(token) == nil, "%q", token)
	})
}

// FuzzIsIPv6 checks that isIPv6 accepts a host exactly when it reads back
// unchanged as the host name from the bracketed URL host that url.URL.String
// writes for it. url.Parse accepts only an IPv6 address between brackets, so
// such a host holds a colon. A bracket in the host is rejected, since it ends
// the brackets early in a raw URL host. Seeds hold hostnames, IPv4 and
// IPv6 addresses, zones with spaces and colons, and text a zone cannot hold.
func FuzzIsIPv6(f *testing.F) {
	for _, seed := range []string{"", "srv.example", "192.0.2.1", "2001:db8::1", "::ffff:192.0.2.1", "fe80::1%eth0:1", "fe80::1%Ethernet 2", "fe80::1%a/b", "fe80::1%a]b", "fe80%eth0", "x%y:z", "::", ":"} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, host string) {
		parsed, err := url.Parse((&url.URL{Scheme: "x", Host: "[" + host + "]"}).String())
		want := err == nil && parsed.Hostname() == host && !strings.ContainsAny(host, "[]")

		assert.Equal(t, want, isIPv6(host), "%q", host)
	})
}

// FuzzValidatePathSegments checks that ValidatePathSegments rejects a path
// exactly when splitting it at every slash gives a "." or ".." segment. Seeds
// hold paths with and without dots, empty segments, and dot segments at the
// start, middle, and end.
func FuzzValidatePathSegments(f *testing.F) {
	for _, seed := range []string{"", "/", "base/path", "a//b", ".a/b.", "...", ".", "..", "/..", "a/./b", "a/..", "../x"} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, path string) {
		want := !slices.ContainsFunc(strings.Split(path, "/"), func(segment string) bool {
			return segment == "." || segment == ".."
		})

		assert.Equal(t, want, ValidatePathSegments(path) == nil, "%q", path)
	})
}

// FuzzJoinEscapedPath checks that values written by JoinEscapedPath into a
// URL's path come back whole from SplitEscapedPath after the URL is written
// and parsed again. Both paths must equal each value after a slash, as written
// and escaped by [url.PathEscape], with the escaped path left empty when it
// would equal the decoded one. Seeds hold values with slashes, signs, escapes,
// and invalid UTF-8.
func FuzzJoinEscapedPath(f *testing.F) {
	for _, seed := range [][2]string{{"a", "b"}, {"group.ab/+cd==", "+15551234567"}, {"%2F", "#tag"}, {"a b?c", "../x"}, {"\xff", ""}} {
		f.Add(seed[0], seed[1])
	}

	f.Fuzz(func(t *testing.T, first, second string) {
		values := []string{first, second}
		path, rawPath := JoinEscapedPath(values)

		assert.Equal(t, "/"+first+"/"+second, path)

		wantRaw := "/" + url.PathEscape(first) + "/" + url.PathEscape(second)
		if wantRaw == path {
			wantRaw = ""
		}

		assert.Equal(t, wantRaw, rawPath)

		parsed, err := url.Parse((&url.URL{Scheme: "x", Host: "h", Path: path, RawPath: rawPath}).String())
		require.NoError(t, err)
		assert.Equal(t, append([]string{""}, values...), SplitEscapedPath(parsed.EscapedPath()))
	})
}

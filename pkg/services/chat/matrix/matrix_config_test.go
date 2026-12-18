package matrix

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/format"
)

// parseTestURL parses rawURL and fails the test if it is invalid.
//
// Parameters:
//   - t: the test.
//   - rawURL: the URL to parse.
//
// Returns:
//   - *url.URL: the parsed URL.
func parseTestURL(t *testing.T, rawURL string) *url.URL {
	t.Helper()

	parsed, err := url.Parse(rawURL)
	require.NoError(t, err)

	return parsed
}

// TestConfigGetURL verifies that GetURL encodes the scheme, host, and
// credentials and forces a query separator. Its subtest checks that a
// skiptlsverify from the URL is written back.
func TestConfigGetURL(t *testing.T) {
	t.Parallel()

	result := (&Config{Host: "matrix.example.com", User: "testuser", Password: "testpass"}).GetURL()

	assert.Equal(t, Scheme, result.Scheme)
	assert.Equal(t, "matrix.example.com", result.Host)
	assert.Equal(t, "testuser", result.User.Username())

	password, hasPassword := result.User.Password()
	assert.True(t, hasPassword)
	assert.Equal(t, "testpass", password)
	assert.True(t, result.ForceQuery)

	t.Run("skiptlsverify round trip", func(t *testing.T) {
		t.Parallel()

		config := &Config{}
		require.NoError(t, config.SetURL(parseTestURL(t, "matrix://testuser:testpass@matrix.example.com?skiptlsverify=yes")))

		assert.True(t, config.SkipTLSVerify)
		assert.Equal(t, "skiptlsverify=Yes", config.GetURL().RawQuery)
	})
}

// TestConfigPrepare verifies that prepare drops the empty rooms and trims each
// other room.
//
// A room without a sigil starts with #. A blank room stays empty after
// trimming, for the send to reject. Sends run prepare on a copy of the stored
// config, so its subtest checks that the copy's changed rooms leave the stored
// rooms as they were.
func TestConfigPrepare(t *testing.T) {
	t.Parallel()

	// tests lists rooms with the rooms each should become.
	tests := []struct {
		name  string
		rooms []string
		want  []string
	}{
		{name: "no rooms", rooms: nil, want: nil},
		{name: "alias without sigil", rooms: []string{"general:example.com"}, want: []string{"#general:example.com"}},
		{name: "alias", rooms: []string{"#general:example.com"}, want: []string{"#general:example.com"}},
		{name: "room ID", rooms: []string{"!ops:example.com"}, want: []string{"!ops:example.com"}},
		{name: "surrounding spaces", rooms: []string{"  !ops:example.com  ", " general "}, want: []string{"!ops:example.com", "#general"}},
		{name: "dot segments", rooms: []string{".", ".."}, want: []string{"#.", "#.."}},
		{name: "empty rooms", rooms: []string{"", "!ops:example.com", ""}, want: []string{"!ops:example.com"}},
		{name: "only empty rooms", rooms: []string{"", ""}, want: nil},
		{name: "blank room", rooms: []string{"   "}, want: []string{""}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			config := &Config{Host: "matrix.example.com", Password: "token", Rooms: tt.rooms}

			require.NoError(t, config.prepare())
			assert.Equal(t, tt.want, config.Rooms)
		})
	}

	t.Run("stored rooms unchanged", func(t *testing.T) {
		t.Parallel()

		stored := &Config{Host: "matrix.example.com", Password: "token", Rooms: []string{"!ops:example.com", "general"}}
		send := *stored

		require.NoError(t, send.prepare())
		assert.Equal(t, []string{"!ops:example.com", "#general"}, send.Rooms)
		assert.Equal(t, []string{"!ops:example.com", "general"}, stored.Rooms)
	})

	t.Run("missing credentials", func(t *testing.T) {
		t.Parallel()

		require.ErrorIs(t, (&Config{Host: "matrix.example.com"}).prepare(), ErrMissingCredentials)
	})
}

// TestConfigSetURL verifies that SetURL reads the host and credentials and
// prefixes room aliases with # unless they already start with # or !. A second
// URL leaves none of the options that the first one set.
func TestConfigSetURL(t *testing.T) {
	t.Parallel()

	t.Run("host and credentials", func(t *testing.T) {
		t.Parallel()

		config := &Config{}
		require.NoError(t, config.SetURL(parseTestURL(t, "matrix://testuser:testpass@matrix.example.com?disableTLS=true")))

		assert.Equal(t, "matrix.example.com", config.Host)
		assert.Equal(t, "testuser", config.User)
		assert.Equal(t, "testpass", config.Password)
	})

	t.Run("options an earlier URL set", func(t *testing.T) {
		t.Parallel()

		config := &Config{}
		require.NoError(t, config.SetURL(parseTestURL(t,
			"matrix://:first@one.example.com?format=html&title=Alert&rooms=ops&disabletls=yes&skiptlsverify=yes")))
		require.NoError(t, config.SetURL(parseTestURL(t, "matrix://:second@two.example.com")))

		assert.Equal(t, &Config{Host: "two.example.com", Password: "second"}, config)
	})

	// rooms lists room query values with the room each should become.
	rooms := []struct {
		name  string
		query string
		want  string
	}{
		{name: "alias without prefix", query: "testroom", want: "#testroom"},
		{name: "room ID", query: "!testroom:matrix.example.com", want: "!testroom:matrix.example.com"},
		{name: "alias with prefix", query: "%23myroom:matrix.example.com", want: "#myroom:matrix.example.com"},
	}

	for _, tt := range rooms {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			config := &Config{}
			require.NoError(t, config.SetURL(parseTestURL(t, "matrix://testuser:testpass@matrix.example.com?room="+tt.query)))

			require.NotEmpty(t, config.Rooms)
			assert.Equal(t, tt.want, config.Rooms[0])
		})
	}
}

// TestConfigSetURLRejectsIncompleteURLs verifies that SetURL requires a host
// and a password or access token.
func TestConfigSetURLRejectsIncompleteURLs(t *testing.T) {
	t.Parallel()

	// tests lists incomplete URLs with the error each should produce.
	tests := []struct {
		name    string
		rawURL  string
		wantErr error
	}{
		{name: "no host", rawURL: "matrix://testuser:testpass@", wantErr: ErrMissingHost},
		{name: "no password", rawURL: "matrix://testuser@matrix.example.com", wantErr: ErrMissingCredentials},
		{name: "no user info", rawURL: "matrix://matrix.example.com", wantErr: ErrMissingCredentials},
		{name: "empty password", rawURL: "matrix://testuser:@matrix.example.com", wantErr: ErrMissingCredentials},
		{name: "empty access token", rawURL: "matrix://:@matrix.example.com", wantErr: ErrMissingCredentials},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			require.ErrorIs(t, (&Config{}).SetURL(parseTestURL(t, tt.rawURL)), tt.wantErr)
		})
	}
}

// TestConfigFormat verifies that the format key reads in any case and defaults
// to text. The URL the config writes holds the key only when it is not the
// default.
func TestConfigFormat(t *testing.T) {
	t.Parallel()

	// tests lists URL queries with the format and the query to expect.
	tests := []struct {
		name      string
		query     string
		want      messageFormat
		wantQuery string
	}{
		{name: "no format", query: "", want: FormatText, wantQuery: ""},
		{name: "text", query: "?format=text", want: FormatText, wantQuery: ""},
		{name: "html", query: "?format=html", want: FormatHTML, wantQuery: "format=HTML"},
		{name: "upper case", query: "?format=HTML", want: FormatHTML, wantQuery: "format=HTML"},
		{name: "markdown", query: "?format=markdown", want: FormatMarkdown, wantQuery: "format=Markdown"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			service := &Service{}
			require.NoError(t, service.Initialize(parseTestURL(t, "matrix://:token@matrix.example.com"+tt.query), nil))

			assert.Equal(t, tt.want, service.Config.Format)
			assert.Equal(t, tt.wantQuery, service.Config.GetURL().RawQuery)
		})
	}
}

// TestConfigFormatInvalid verifies that a format outside the enum is rejected
// when a URL is read and when a config built in code is checked.
func TestConfigFormatInvalid(t *testing.T) {
	t.Parallel()

	err := (&Config{}).SetURL(parseTestURL(t, "matrix://:token@matrix.example.com?format=rtf"))
	require.ErrorIs(t, err, format.ErrInvalidEnumValue)

	for _, value := range []messageFormat{-1, FormatMarkdown + 1} {
		config := &Config{Host: "matrix.example.com", Password: "token", Format: value}

		require.ErrorIs(t, config.prepare(), format.ErrInvalidEnumValue, "format %d", int(value))
	}
}

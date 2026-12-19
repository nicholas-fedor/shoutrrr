package fluxer

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
)

// Values shared by the tests.
const (
	// testWebhookID is a webhook ID.
	testWebhookID = "1447000000000000001"
	// testToken is a webhook token.
	testToken = "gbvR4Wq7mXt0aZk2"
	// testThreadID is a thread ID.
	testThreadID = "1447000000000000002"
	// testWebhookPath ends a webhook URL after the base path.
	testWebhookPath = "/webhooks/" + testWebhookID + "/" + testToken
)

// parseTestURL parses rawURL and fails the test when it is not a URL.
//
// Parameters:
//   - tb: the test or benchmark.
//   - rawURL: the URL text.
//
// Returns:
//   - *url.URL: the parsed URL.
func parseTestURL(tb testing.TB, rawURL string) *url.URL {
	tb.Helper()

	parsed, err := url.Parse(rawURL)
	require.NoError(tb, err)

	return parsed
}

// TestConfigSetURL verifies the config a service URL gives. The path ends with
// /webhooks, the webhook ID, and the token. Everything before them is the
// base path.
func TestConfigSetURL(t *testing.T) {
	t.Parallel()

	// tests lists service URLs with the config each one gives.
	tests := []struct {
		name   string
		rawURL string
		want   Config
	}{
		{
			name:   "webhook of the instance Fluxer runs",
			rawURL: "fluxer://fluxer.com/api" + testWebhookPath,
			want:   Config{Host: "fluxer.com", BasePath: "api", WebhookID: testWebhookID, Token: testToken},
		},
		{
			name:   "API version in the URL",
			rawURL: "fluxer://fluxer.com/api/v1" + testWebhookPath,
			want:   Config{Host: "fluxer.com", BasePath: "api/v1", WebhookID: testWebhookID, Token: testToken},
		},
		{
			name:   "API at the root of its host",
			rawURL: "fluxer://api.example.com" + testWebhookPath,
			want:   Config{Host: "api.example.com", WebhookID: testWebhookID, Token: testToken},
		},
		{
			name:   "port and a longer base path",
			rawURL: "fluxer://chat.example.com:8443/apps/fluxer/api" + testWebhookPath,
			want: Config{
				Host: "chat.example.com:8443", BasePath: "apps/fluxer/api", WebhookID: testWebhookID, Token: testToken,
			},
		},
		{
			name:   "base path that holds a segment named webhooks",
			rawURL: "fluxer://chat.example.com/webhooks/api" + testWebhookPath,
			want:   Config{Host: "chat.example.com", BasePath: "webhooks/api", WebhookID: testWebhookID, Token: testToken},
		},
		{
			name:   "IPv6 host",
			rawURL: "fluxer://[2001:db8::1]:8080/api" + testWebhookPath,
			want:   Config{Host: "[2001:db8::1]:8080", BasePath: "api", WebhookID: testWebhookID, Token: testToken},
		},
		{
			name:   "token with an escaped character",
			rawURL: "fluxer://fluxer.com/api/webhooks/" + testWebhookID + "/a%3Fb%20c",
			want:   Config{Host: "fluxer.com", BasePath: "api", WebhookID: testWebhookID, Token: "a?b c"},
		},
		{
			name: "every option",
			rawURL: "fluxer://chat.example.com/api" + testWebhookPath +
				"?avatar=https%3A%2F%2Fimg.example.com%2Fa.png&disabletls=yes&skiptlsverify=yes" +
				"&thread_id=" + testThreadID + "&title=Nightly+backup&username=Backup+Bot",
			want: Config{
				Host: "chat.example.com", BasePath: "api", WebhookID: testWebhookID, Token: testToken,
				Title: "Nightly backup", Username: "Backup Bot", Avatar: "https://img.example.com/a.png",
				ThreadID: testThreadID, DisableTLS: true, SkipTLSVerify: true,
			},
		},
		{
			name:   "keys in another case",
			rawURL: "fluxer://fluxer.com/api" + testWebhookPath + "?Title=Backup&THREAD_ID=" + testThreadID,
			want: Config{
				Host: "fluxer.com", BasePath: "api", WebhookID: testWebhookID, Token: testToken,
				Title: "Backup", ThreadID: testThreadID,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			config := &Config{}
			require.NoError(t, config.SetURL(parseTestURL(t, tt.rawURL)))

			assert.Equal(t, tt.want, *config)
		})
	}
}

// TestConfigSetURLErrors verifies the service URLs that are rejected, with
// the error each one gives.
func TestConfigSetURLErrors(t *testing.T) {
	t.Parallel()

	// tests lists rejected service URLs.
	tests := []struct {
		wantErr error
		name    string
		rawURL  string
	}{
		{name: "no path", rawURL: "fluxer://fluxer.com", wantErr: ErrInvalidWebhookPath},
		{name: "no token", rawURL: "fluxer://fluxer.com/api/webhooks/" + testWebhookID, wantErr: ErrInvalidWebhookPath},
		{
			name:    "no webhooks segment",
			rawURL:  "fluxer://fluxer.com/api/" + testWebhookID + "/" + testToken,
			wantErr: ErrInvalidWebhookPath,
		},
		{
			name:    "webhooks segment in another case",
			rawURL:  "fluxer://fluxer.com/api/Webhooks/" + testWebhookID + "/" + testToken,
			wantErr: ErrInvalidWebhookPath,
		},
		{
			name:    "segment after the token",
			rawURL:  "fluxer://fluxer.com/api" + testWebhookPath + "/slack",
			wantErr: ErrInvalidWebhookPath,
		},
		{
			name:    "slash after the token",
			rawURL:  "fluxer://fluxer.com/api" + testWebhookPath + "/",
			wantErr: ErrInvalidWebhookPath,
		},
		{
			name:    "webhook ID that is not a number",
			rawURL:  "fluxer://fluxer.com/api/webhooks/backups/" + testToken,
			wantErr: ErrInvalidWebhookID,
		},
		{
			name:    "token with an escaped slash",
			rawURL:  "fluxer://fluxer.com/api/webhooks/" + testWebhookID + "/a%2Fb",
			wantErr: serviceurl.ErrInvalidPathSegment,
		},
		{
			name:    "token of two dots",
			rawURL:  "fluxer://fluxer.com/api/webhooks/" + testWebhookID + "/%2E%2E",
			wantErr: serviceurl.ErrInvalidPathSegment,
		},
		{
			name:    "base path with an escaped slash",
			rawURL:  "fluxer://fluxer.com/a%2Fb" + testWebhookPath,
			wantErr: serviceurl.ErrInvalidPathSegment,
		},
		{
			name:    "base path with a dot segment",
			rawURL:  "fluxer://fluxer.com/api/%2E%2E" + testWebhookPath,
			wantErr: serviceurl.ErrInvalidPathSegment,
		},
		{name: "no host", rawURL: "fluxer:///api" + testWebhookPath, wantErr: ErrHostMissing},
		{name: "port alone", rawURL: "fluxer://:8080/api" + testWebhookPath, wantErr: ErrHostMissing},
		{
			name:    "port out of range",
			rawURL:  "fluxer://fluxer.com:0/api" + testWebhookPath,
			wantErr: serviceurl.ErrInvalidPort,
		},
		{
			name:    "thread ID that is not a number",
			rawURL:  "fluxer://fluxer.com/api" + testWebhookPath + "?thread_id=general",
			wantErr: ErrInvalidThreadID,
		},
		{
			name:    "unknown key",
			rawURL:  "fluxer://fluxer.com/api" + testWebhookPath + "?color=red",
			wantErr: format.ErrInvalidConfigKey,
		},
		{
			name:    "one key in two spellings",
			rawURL:  "fluxer://fluxer.com/api" + testWebhookPath + "?title=a&Title=b",
			wantErr: format.ErrConflictingKeys,
		},
		{
			name:    "malformed query",
			rawURL:  "fluxer://fluxer.com/api" + testWebhookPath + "?title=%zz",
			wantErr: serviceurl.ErrInvalidQuery,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			config := &Config{}
			err := config.SetURL(parseTestURL(t, tt.rawURL))

			require.ErrorIs(t, err, tt.wantErr)
			assert.NotContains(t, err.Error(), testToken)
		})
	}
}

// TestConfigSetURLReplacesConfig verifies that reading a URL leaves no option
// that an earlier URL set.
func TestConfigSetURLReplacesConfig(t *testing.T) {
	t.Parallel()

	config := &Config{}
	require.NoError(t, config.SetURL(parseTestURL(t,
		"fluxer://chat.example.com:8080/api/v1"+testWebhookPath+
			"?title=Backup&username=Bot&avatar=https%3A%2F%2Fimg.example.com%2Fa.png&thread_id="+testThreadID+
			"&disabletls=yes&skiptlsverify=yes")))

	require.NoError(t, config.SetURL(parseTestURL(t, "fluxer://fluxer.com/webhooks/1447000000000000009/other")))

	assert.Equal(t, Config{Host: "fluxer.com", WebhookID: "1447000000000000009", Token: "other"}, *config)
}

// TestConfigGetURL verifies the service URL a config writes. It is the
// webhook URL with the service's scheme. It reads back as the same config.
func TestConfigGetURL(t *testing.T) {
	t.Parallel()

	// tests lists configs with the URL each one writes.
	tests := []struct {
		name   string
		want   string
		config Config
	}{
		{
			name:   "webhook alone",
			config: Config{Host: "fluxer.com", BasePath: "api", WebhookID: testWebhookID, Token: testToken},
			want:   "fluxer://fluxer.com/api" + testWebhookPath,
		},
		{
			name:   "base path written with slashes around it",
			config: Config{Host: "fluxer.com", BasePath: "/api/v1/", WebhookID: testWebhookID, Token: testToken},
			want:   "fluxer://fluxer.com/api/v1" + testWebhookPath,
		},
		{
			name:   "no base path",
			config: Config{Host: "api.example.com:8443", WebhookID: testWebhookID, Token: testToken},
			want:   "fluxer://api.example.com:8443" + testWebhookPath,
		},
		{
			name:   "token that needs an escape",
			config: Config{Host: "fluxer.com", BasePath: "api", WebhookID: testWebhookID, Token: "a?b c#d"},
			want:   "fluxer://fluxer.com/api/webhooks/" + testWebhookID + "/a%3Fb%20c%23d",
		},
		{
			// Each value is escaped as one path segment, which escapes more
			// than a URL does for a whole path.
			name:   "token with a semicolon and a comma",
			config: Config{Host: "fluxer.com", BasePath: "api", WebhookID: testWebhookID, Token: "a;b,c"},
			want:   "fluxer://fluxer.com/api/webhooks/" + testWebhookID + "/a%3Bb%2Cc",
		},
		{
			name: "every option",
			config: Config{
				Host: "chat.example.com", BasePath: "api", WebhookID: testWebhookID, Token: testToken,
				Title: "Nightly backup", Username: "Backup Bot", Avatar: "https://img.example.com/a.png",
				ThreadID: testThreadID, DisableTLS: true, SkipTLSVerify: true,
			},
			want: "fluxer://chat.example.com/api" + testWebhookPath +
				"?avatar=https%3A%2F%2Fimg.example.com%2Fa.png&disabletls=Yes&skiptlsverify=Yes" +
				"&thread_id=" + testThreadID + "&title=Nightly+backup&username=Backup+Bot",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			written := tt.config.GetURL().String()
			assert.Equal(t, tt.want, written)

			readBack := &Config{}
			require.NoError(t, readBack.SetURL(parseTestURL(t, written)))

			wantPost, err := tt.config.postURL()
			require.NoError(t, err)

			gotPost, err := readBack.postURL()
			require.NoError(t, err)
			assert.Equal(t, wantPost, gotPost)
		})
	}
}

// TestConfigPostURL verifies the URL that messages are posted to. It names
// the API version v1 unless the base path ends with a version.
func TestConfigPostURL(t *testing.T) {
	t.Parallel()

	// tests lists configs with the URL each one posts to.
	tests := []struct {
		name   string
		want   string
		config Config
	}{
		{
			name:   "base path without a version",
			config: Config{Host: "fluxer.com", BasePath: "api", WebhookID: testWebhookID, Token: testToken},
			want:   "https://fluxer.com/api/v1" + testWebhookPath,
		},
		{
			name:   "base path that ends with v1",
			config: Config{Host: "fluxer.com", BasePath: "api/v1", WebhookID: testWebhookID, Token: testToken},
			want:   "https://fluxer.com/api/v1" + testWebhookPath,
		},
		{
			name:   "base path that ends with another version",
			config: Config{Host: "fluxer.com", BasePath: "/api/v12/", WebhookID: testWebhookID, Token: testToken},
			want:   "https://fluxer.com/api/v12" + testWebhookPath,
		},
		{
			name:   "version in the middle of the base path",
			config: Config{Host: "fluxer.com", BasePath: "v1/api", WebhookID: testWebhookID, Token: testToken},
			want:   "https://fluxer.com/v1/api/v1" + testWebhookPath,
		},
		{
			name:   "no base path",
			config: Config{Host: "api.example.com", WebhookID: testWebhookID, Token: testToken},
			want:   "https://api.example.com/v1" + testWebhookPath,
		},
		{
			name:   "without TLS on a port",
			config: Config{Host: "chat.example.com:8080", BasePath: "api", WebhookID: testWebhookID, Token: testToken, DisableTLS: true},
			want:   "http://chat.example.com:8080/api/v1" + testWebhookPath,
		},
		{
			name:   "thread",
			config: Config{Host: "fluxer.com", BasePath: "api", WebhookID: testWebhookID, Token: testToken, ThreadID: testThreadID},
			want:   "https://fluxer.com/api/v1" + testWebhookPath + "?thread_id=" + testThreadID,
		},
		{
			name:   "token and base path that need an escape",
			config: Config{Host: "fluxer.com", BasePath: "my api", WebhookID: testWebhookID, Token: "a?b#c%d"},
			want:   "https://fluxer.com/my%20api/v1/webhooks/" + testWebhookID + "/a%3Fb%23c%25d",
		},
		{
			// Each value is escaped as one path segment, which escapes more
			// than a URL does for a whole path.
			name:   "token with a semicolon and a comma",
			config: Config{Host: "fluxer.com", BasePath: "api", WebhookID: testWebhookID, Token: "a;b,c"},
			want:   "https://fluxer.com/api/v1/webhooks/" + testWebhookID + "/a%3Bb%2Cc",
		},
		{
			name:   "IPv6 host with a zone",
			config: Config{Host: "[fe80::1%eth0]:8080", BasePath: "api", WebhookID: testWebhookID, Token: testToken},
			want:   "https://[fe80::1%25eth0]:8080/api/v1" + testWebhookPath,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := tt.config.postURL()
			require.NoError(t, err)

			assert.Equal(t, tt.want, got)
		})
	}
}

// TestConfigPostURLErrors verifies that a config built in code fails the
// checks that reading its URL would fail.
func TestConfigPostURLErrors(t *testing.T) {
	t.Parallel()

	// tests lists changes to a valid config with the error each one gives.
	tests := []struct {
		wantErr error
		change  func(*Config)
		name    string
	}{
		{name: "no host", change: func(c *Config) { c.Host = "" }, wantErr: ErrHostMissing},
		{name: "host with a space", change: func(c *Config) { c.Host = "chat example" }, wantErr: serviceurl.ErrInvalidHost},
		{name: "no webhook ID", change: func(c *Config) { c.WebhookID = "" }, wantErr: ErrInvalidWebhookID},
		{name: "webhook ID with a path", change: func(c *Config) { c.WebhookID = "1/../2" }, wantErr: ErrInvalidWebhookID},
		{name: "no token", change: func(c *Config) { c.Token = "" }, wantErr: serviceurl.ErrInvalidPathSegment},
		{name: "token with a slash", change: func(c *Config) { c.Token = "a/b" }, wantErr: serviceurl.ErrInvalidPathSegment},
		{name: "token of one dot", change: func(c *Config) { c.Token = "." }, wantErr: serviceurl.ErrInvalidPathSegment},
		{name: "thread ID with a query", change: func(c *Config) { c.ThreadID = "1&wait=true" }, wantErr: ErrInvalidThreadID},
		{
			name:    "base path that walks up",
			change:  func(c *Config) { c.BasePath = "api/../admin" },
			wantErr: serviceurl.ErrInvalidPathSegment,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			config := Config{Host: "fluxer.com", BasePath: "api", WebhookID: testWebhookID, Token: testToken}
			tt.change(&config)

			target, err := config.postURL()

			require.ErrorIs(t, err, tt.wantErr)
			assert.Empty(t, target)
		})
	}
}

// TestIsVersion verifies which path segments name an API version.
func TestIsVersion(t *testing.T) {
	t.Parallel()

	// tests lists path segments with whether each names a version.
	tests := map[string]bool{
		"v1": true, "v2": true, "v10": true, "v": false, "": false, "1": false, "V1": false,
		"v1beta": false, "vv1": false, "v-1": false, "api": false, "v1.0": false,
	}

	for segment, want := range tests {
		assert.Equal(t, want, isVersion(segment), segment)
	}
}

// TestIsSnowflake verifies which texts are snowflakes.
func TestIsSnowflake(t *testing.T) {
	t.Parallel()

	// tests lists texts with whether each is a snowflake.
	tests := map[string]bool{
		"0": true, "1447000000000000001": true, "18446744073709551615": true,
		"18446744073709551616": false, "": false, "-1": false, "+1": false, "1_000": false,
		"0x10": false, "12a": false, "1 2": false, "１２": false,
	}

	for id, want := range tests {
		assert.Equal(t, want, isSnowflake(id), id)
	}
}

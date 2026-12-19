package healthchecks

import (
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/internal/serviceurl"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
)

// Values shared by the tests.
const (
	// testUUID is a check UUID.
	testUUID = "5bf66975-d4c7-4bf5-bcc8-b8d8a82ea278"
	// testRunID is a run ID.
	testRunID = "123e4567-e89b-12d3-a456-426614174000"
	// testPingKey is a ping key in the form the Healthchecks docs show.
	testPingKey = "fqOOd6-F4MMNuCEnzTU01w"
	// hostedHost is the host of Healthchecks.io's ping endpoint.
	hostedHost = "hc-ping.com"
	// selfHostedHost is the host of a self-hosted server.
	selfHostedHost = "hc.example.com"
)

// parseTestURL parses a URL that a test relies on.
//
// Parameters:
//   - tb: the test or benchmark.
//   - rawURL: the URL.
//
// Returns:
//   - *url.URL: the parsed URL.
func parseTestURL(tb testing.TB, rawURL string) *url.URL {
	tb.Helper()

	parsed, err := url.Parse(rawURL)
	require.NoError(tb, err)

	return parsed
}

// withoutURLKeys returns a copy of a config without its record of the keys
// its URL set. The copy compares equal to a config built in code.
//
// Parameters:
//   - config: the config.
//
// Returns:
//   - Config: the copy.
func withoutURLKeys(config *Config) Config {
	plain := *config
	plain.urlKeys = urlKeys{}

	return plain
}

// TestConfigSetURL verifies the config that each form of service URL gives.
func TestConfigSetURL(t *testing.T) {
	t.Parallel()

	// tests lists service URLs with the config each one reads as.
	tests := []struct {
		name string
		url  string
		want Config
	}{
		{
			name: "check UUID on Healthchecks.io",
			url:  "healthchecks://hc-ping.com/" + testUUID,
			want: Config{Host: hostedHost, Path: "/" + testUUID},
		},
		{
			name: "ping key and slug",
			url:  "healthchecks://hc-ping.com/" + testPingKey + "/database-backup?create=yes",
			want: Config{Host: hostedHost, Path: "/" + testPingKey + "/database-backup", Create: true},
		},
		{
			name: "self-hosted server with a port and a base path",
			url:  "healthchecks://hc.example.com:8000/ping/" + testUUID + "?disabletls=yes",
			want: Config{Host: "hc.example.com:8000", Path: "/ping/" + testUUID, DisableTLS: true},
		},
		{
			name: "every option",
			url: "healthchecks://hc.example.com/ping/" + testPingKey + "/db" +
				"?create=yes&rid=" + testRunID + "&skiptlsverify=yes&state=start&title=Nightly+backup",
			want: Config{
				Host:          selfHostedHost,
				Path:          "/ping/" + testPingKey + "/db",
				State:         "start",
				RunID:         testRunID,
				Title:         "Nightly backup",
				Create:        true,
				SkipTLSVerify: true,
			},
		},
		{
			name: "keys in any case",
			url:  "healthchecks://hc-ping.com/" + testUUID + "?STATE=Fail&Rid=" + testRunID,
			want: Config{Host: hostedHost, Path: "/" + testUUID, State: "Fail", RunID: testRunID},
		},
		{
			name: "slash after the check",
			url:  "healthchecks://hc-ping.com/" + testUUID + "/",
			want: Config{Host: hostedHost, Path: "/" + testUUID + "/"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			config := &Config{}

			require.NoError(t, config.SetURL(parseTestURL(t, tt.url)))
			assert.Equal(t, tt.want, withoutURLKeys(config))
		})
	}
}

// TestConfigSetURLErrors verifies the URLs that reading rejects, each with the
// error that names what is wrong.
func TestConfigSetURLErrors(t *testing.T) {
	t.Parallel()

	// tests lists service URLs with the error reading each one returns.
	tests := []struct {
		wantErr error
		name    string
		url     string
	}{
		{name: "no host", url: "healthchecks:///" + testUUID, wantErr: ErrHostMissing},
		{name: "port without a host", url: "healthchecks://:8000/" + testUUID, wantErr: ErrHostMissing},
		{name: "port out of range", url: "healthchecks://hc-ping.com:70000/" + testUUID, wantErr: serviceurl.ErrInvalidPort},
		{name: "no check", url: "healthchecks://hc-ping.com", wantErr: ErrKeyMissing},
		{name: "slash alone", url: "healthchecks://hc-ping.com/", wantErr: ErrKeyMissing},
		{name: "ping key without a slug", url: "healthchecks://hc-ping.com/" + testPingKey, wantErr: ErrInvalidUUID},
		{name: "state after a check UUID", url: "healthchecks://hc-ping.com/" + testUUID + "/fail", wantErr: ErrUnexpectedSlug},
		{name: "state after a base path and a check UUID", url: "healthchecks://hc.example.com/ping/" + testUUID + "/start", wantErr: ErrUnexpectedSlug},
		{name: "empty segment before the slug", url: "healthchecks://hc-ping.com/ping//db", wantErr: ErrKeyMissing},
		{name: "ping key with a dot", url: "healthchecks://hc-ping.com/a.b/db", wantErr: ErrInvalidPingKey},
		{name: "slug in upper case", url: "healthchecks://hc-ping.com/" + testPingKey + "/Database", wantErr: ErrInvalidSlug},
		{name: "escaped question mark in the slug", url: "healthchecks://hc-ping.com/" + testPingKey + "/db%3Fcreate=1", wantErr: ErrInvalidSlug},
		{name: "base path that walks up", url: "healthchecks://hc.example.com/../ping/" + testUUID, wantErr: serviceurl.ErrInvalidPathSegment},
		{name: "unknown state", url: "healthchecks://hc-ping.com/" + testUUID + "?state=done", wantErr: ErrInvalidState},
		{name: "run ID that is no UUID", url: "healthchecks://hc-ping.com/" + testUUID + "?rid=run-7", wantErr: ErrInvalidRunID},
		{name: "create with a check UUID", url: "healthchecks://hc-ping.com/" + testUUID + "?create=yes", wantErr: ErrCreateWithoutSlug},
		{name: "unknown key", url: "healthchecks://hc-ping.com/" + testUUID + "?status=fail", wantErr: format.ErrInvalidConfigKey},
		{name: "malformed query", url: "healthchecks://hc-ping.com/" + testUUID + "?state=%zz", wantErr: serviceurl.ErrInvalidQuery},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			require.ErrorIs(t, (&Config{}).SetURL(parseTestURL(t, tt.url)), tt.wantErr)
		})
	}
}

// TestConfigSetURLReplacesConfig verifies that reading a URL leaves nothing of
// the URL the config read before it.
func TestConfigSetURLReplacesConfig(t *testing.T) {
	t.Parallel()

	config := &Config{}

	require.NoError(t, config.SetURL(parseTestURL(t,
		"healthchecks://hc.example.com/ping/"+testPingKey+"/db?create=yes&disabletls=yes&rid="+testRunID+"&skiptlsverify=yes&state=fail&title=T")))
	require.NoError(t, config.SetURL(parseTestURL(t, "healthchecks://hc-ping.com/"+testUUID)))

	assert.Equal(t, Config{Host: hostedHost, Path: "/" + testUUID}, withoutURLKeys(config))
}

// TestConfigGetURL verifies the service URL a config writes. Reading it back
// gives a config with the same ping URL.
func TestConfigGetURL(t *testing.T) {
	t.Parallel()

	// tests lists configs with the service URL each one writes.
	tests := []struct {
		name   string
		want   string
		config Config
	}{
		{
			name:   "check UUID",
			config: Config{Host: hostedHost, Path: "/" + testUUID},
			want:   "healthchecks://hc-ping.com/" + testUUID,
		},
		{
			name:   "path without a leading slash",
			config: Config{Host: hostedHost, Path: testPingKey + "/db"},
			want:   "healthchecks://hc-ping.com/" + testPingKey + "/db",
		},
		{
			name: "every option",
			config: Config{
				Host:          "hc.example.com:8000",
				Path:          "/ping/" + testPingKey + "/db",
				State:         "start",
				RunID:         testRunID,
				Title:         "Nightly backup",
				Create:        true,
				DisableTLS:    true,
				SkipTLSVerify: true,
			},
			want: "healthchecks://hc.example.com:8000/ping/" + testPingKey + "/db" +
				"?create=Yes&disabletls=Yes&rid=" + testRunID + "&skiptlsverify=Yes&state=start&title=Nightly+backup",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := tt.config.GetURL().String()

			assert.Equal(t, tt.want, got)

			readBack := &Config{}
			require.NoError(t, readBack.SetURL(parseTestURL(t, got)))

			wantTarget, err := tt.config.pingURL()
			require.NoError(t, err)

			gotTarget, err := readBack.pingURL()
			require.NoError(t, err)
			assert.Equal(t, wantTarget, gotTarget)
		})
	}
}

// TestConfigGetURLWithoutHost verifies that a config without a host writes a
// URL that fails to read as the config fails to send. A path without a leading
// slash must not read back as the host.
func TestConfigGetURLWithoutHost(t *testing.T) {
	t.Parallel()

	config := Config{Path: testPingKey + "/db"}

	_, err := config.pingURL()
	require.ErrorIs(t, err, ErrHostMissing)

	got := config.GetURL().String()

	assert.Equal(t, "healthchecks:///"+testPingKey+"/db", got)
	require.ErrorIs(t, (&Config{}).SetURL(parseTestURL(t, got)), ErrHostMissing)
}

// TestConfigGetURLKeepsExplicitState verifies that a state the URL names stays
// in the URL the config writes, even the default one. The level then cannot
// change the state after a round trip.
func TestConfigGetURLKeepsExplicitState(t *testing.T) {
	t.Parallel()

	config := &Config{}

	require.NoError(t, config.SetURL(parseTestURL(t, "healthchecks://hc-ping.com/"+testUUID+"?state=")))
	assert.Equal(t, "healthchecks://hc-ping.com/"+testUUID+"?state=", config.GetURL().String())
}

// TestConfigPingURL verifies the ping URL of each kind of config. The host, the
// base path, and the TLS setting give the address of the ping endpoint.
func TestConfigPingURL(t *testing.T) {
	t.Parallel()

	// tests lists configs with the URL each one's ping goes to.
	tests := []struct {
		name   string
		want   string
		config Config
	}{
		{
			name:   "check UUID on Healthchecks.io",
			config: Config{Host: hostedHost, Path: "/" + testUUID},
			want:   "https://hc-ping.com/" + testUUID,
		},
		{
			name:   "path without slashes around it",
			config: Config{Host: hostedHost, Path: testUUID},
			want:   "https://hc-ping.com/" + testUUID,
		},
		{
			name:   "slash after the check",
			config: Config{Host: hostedHost, Path: "/" + testUUID + "/"},
			want:   "https://hc-ping.com/" + testUUID,
		},
		{
			name:   "self-hosted server",
			config: Config{Host: selfHostedHost, Path: "/ping/" + testUUID},
			want:   "https://hc.example.com/ping/" + testUUID,
		},
		{
			name:   "self-hosted server without TLS on a port",
			config: Config{Host: "hc.example.com:8000", Path: "/ping/" + testUUID, DisableTLS: true},
			want:   "http://hc.example.com:8000/ping/" + testUUID,
		},
		{
			name:   "base path of several segments",
			config: Config{Host: selfHostedHost, Path: "/tools/hc/ping/" + testPingKey + "/db", State: "fail"},
			want:   "https://hc.example.com/tools/hc/ping/" + testPingKey + "/db/fail",
		},
		{
			name:   "base path that needs an escape",
			config: Config{Host: selfHostedHost, Path: "/health checks/" + testUUID},
			want:   "https://hc.example.com/health%20checks/" + testUUID,
		},
		{
			name:   "base path with an asterisk",
			config: Config{Host: selfHostedHost, Path: "/a*/" + testUUID},
			want:   "https://hc.example.com/a%2A/" + testUUID,
		},
		{
			name:   "base path of one asterisk",
			config: Config{Host: selfHostedHost, Path: "/*/" + testUUID},
			want:   "https://hc.example.com/%2A/" + testUUID,
		},
		{
			name:   "IPv6 host with a zone",
			config: Config{Host: "[fe80::1%eth0]:8000", Path: "/ping/" + testUUID},
			want:   "https://[fe80::1%25eth0]:8000/ping/" + testUUID,
		},
		{
			name:   "IPv6 host with a zone without TLS or a base path",
			config: Config{Host: "[fe80::1%eth0]", Path: testUUID, DisableTLS: true},
			want:   "http://[fe80::1%25eth0]/" + testUUID,
		},
		{
			name:   "host with a letter outside ASCII",
			config: Config{Host: "hç.example.com", Path: "/ping/" + testUUID},
			want:   "https://h%C3%A7.example.com/ping/" + testUUID,
		},
		{
			name:   "every ping option",
			config: Config{Host: hostedHost, Path: "/" + testPingKey + "/db", State: "3", Create: true, RunID: testRunID},
			want:   "https://hc-ping.com/" + testPingKey + "/db/3?create=1&rid=" + testRunID,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := tt.config.pingURL()

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestConfigPingURLAllocations verifies that a ping URL is built in one
// buffer, with a base path and without one.
func TestConfigPingURLAllocations(t *testing.T) { //nolint:paralleltest // AllocsPerRun cannot run in a parallel test.
	// tests lists the configs to build a ping URL for.
	tests := []struct {
		name   string
		config Config
	}{
		{name: "check UUID", config: Config{Host: hostedHost, Path: "/" + testUUID}},
		{name: "check UUID in upper case", config: Config{Host: hostedHost, Path: "/" + strings.ToUpper(testUUID), State: "255", RunID: testRunID}},
		{name: "self-hosted server", config: Config{Host: "hc.example.com:8000", Path: "/tools/hc/ping/" + testUUID, DisableTLS: true}},
		{
			name:   "ping key and slug",
			config: Config{Host: selfHostedHost, Path: "/ping/" + testPingKey + "/database-backup", State: "start", Create: true, RunID: testRunID},
		},
	}

	for _, tt := range tests {
		allocs := testing.AllocsPerRun(100, func() { _, _ = tt.config.pingURL() })

		assert.InDelta(t, 1, allocs, 0, tt.name)
	}
}

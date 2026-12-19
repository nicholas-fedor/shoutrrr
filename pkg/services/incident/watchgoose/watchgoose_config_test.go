package watchgoose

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
	// testPingKey is a ping key in the form Watchgoose's docs show.
	testPingKey = "fqOOd6-F4MMNuCEnzTU01w"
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

	// tests lists service URLs with the config each one gives.
	tests := []struct {
		name string
		url  string
		want Config
	}{
		{name: "check UUID", url: "watchgoose://" + testUUID, want: Config{Key: testUUID}},
		{
			name: "check UUID in upper case",
			url:  "watchgoose://" + strings.ToUpper(testUUID),
			want: Config{Key: strings.ToUpper(testUUID)},
		},
		{
			name: "ping key and slug",
			url:  "watchgoose://" + testPingKey + "/database-backup",
			want: Config{Key: testPingKey, Slug: "database-backup"},
		},
		{
			name: "ping key and slug with a slash",
			url:  "watchgoose://" + testPingKey + "/db_1/",
			want: Config{Key: testPingKey, Slug: "db_1"},
		},
		{
			name: "every option",
			url:  "watchgoose://" + testPingKey + "/db?state=Start&create=yes&rid=" + testRunID + "&title=Nightly+backup",
			want: Config{Key: testPingKey, Slug: "db", State: "Start", Create: true, RunID: testRunID, Title: "Nightly backup"},
		},
		{name: "user info is not read", url: "watchgoose://user@" + testUUID, want: Config{Key: testUUID}},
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
		{name: "no key", url: "watchgoose://", wantErr: ErrKeyMissing},
		{name: "ping key without a slug", url: "watchgoose://" + testPingKey, wantErr: ErrInvalidUUID},
		{name: "UUID with a port", url: "watchgoose://" + testUUID + ":443", wantErr: ErrInvalidUUID},
		{name: "state in the path", url: "watchgoose://" + testUUID + "/fail", wantErr: ErrUnexpectedSlug},
		{name: "slug and state in the path", url: "watchgoose://" + testPingKey + "/db/fail", wantErr: ErrInvalidSlug},
		{name: "ping key with a port", url: "watchgoose://" + testPingKey + ":443/db", wantErr: ErrInvalidPingKey},
		{name: "ping key of one dot", url: "watchgoose://./db", wantErr: ErrInvalidPingKey},
		{name: "unknown state", url: "watchgoose://" + testUUID + "?state=done", wantErr: ErrInvalidState},
		{name: "run ID that is no UUID", url: "watchgoose://" + testUUID + "?rid=run-7", wantErr: ErrInvalidRunID},
		{name: "create with a check UUID", url: "watchgoose://" + testUUID + "?create=yes", wantErr: ErrCreateWithoutSlug},
		{name: "unknown key", url: "watchgoose://" + testUUID + "?status=fail", wantErr: format.ErrInvalidConfigKey},
		{name: "malformed query", url: "watchgoose://" + testUUID + "?state=%zz", wantErr: serviceurl.ErrInvalidQuery},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			require.ErrorIs(t, (&Config{}).SetURL(parseTestURL(t, tt.url)), tt.wantErr)
		})
	}
}

// TestConfigSetURLReplacesConfig verifies that reading a URL leaves nothing of
// the URL the config held before.
func TestConfigSetURLReplacesConfig(t *testing.T) {
	t.Parallel()

	config := &Config{}

	require.NoError(t, config.SetURL(parseTestURL(t, "watchgoose://"+testPingKey+"/db?state=start&create=yes&rid="+testRunID+"&title=T")))
	require.NoError(t, config.SetURL(parseTestURL(t, "watchgoose://"+testUUID)))

	assert.Equal(t, Config{Key: testUUID}, withoutURLKeys(config))
}

// TestConfigGetURL verifies the service URL a config writes. Reading it back
// must give the same config.
func TestConfigGetURL(t *testing.T) {
	t.Parallel()

	// tests lists configs with the service URL each one writes.
	tests := []struct {
		name   string
		want   string
		config Config
	}{
		{name: "check UUID", config: Config{Key: testUUID}, want: "watchgoose://" + testUUID},
		{name: "ping key and slug", config: Config{Key: testPingKey, Slug: "db"}, want: "watchgoose://" + testPingKey + "/db"},
		{
			name:   "every option",
			config: Config{Key: testPingKey, Slug: "db", State: "start", Create: true, RunID: testRunID, Title: "Nightly backup"},
			want:   "watchgoose://" + testPingKey + "/db?create=Yes&rid=" + testRunID + "&state=start&title=Nightly+backup",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := tt.config.GetURL().String()

			assert.Equal(t, tt.want, got)

			readBack := &Config{}

			require.NoError(t, readBack.SetURL(parseTestURL(t, got)))
			assert.Equal(t, tt.config, withoutURLKeys(readBack))
		})
	}
}

// TestConfigGetURLWithoutKey verifies that a config with a slug and no key
// writes a URL that reads back without a key. The slug must not read back as
// the key.
func TestConfigGetURLWithoutKey(t *testing.T) {
	t.Parallel()

	config := Config{Slug: "db"}
	got := config.GetURL().String()

	assert.Equal(t, "watchgoose:///db", got)
	require.ErrorIs(t, (&Config{}).SetURL(parseTestURL(t, got)), ErrKeyMissing)
}

// TestConfigGetURLKeepsExplicitState verifies that a state the URL names stays
// in the URL the config writes, even when it is the default. The level param
// then keeps leaving it alone after a round trip.
func TestConfigGetURLKeepsExplicitState(t *testing.T) {
	t.Parallel()

	for _, query := range []string{"state=", "state=success"} {
		t.Run(query, func(t *testing.T) {
			t.Parallel()

			config := &Config{}

			require.NoError(t, config.SetURL(parseTestURL(t, "watchgoose://"+testUUID+"?"+query)))
			assert.Equal(t, "watchgoose://"+testUUID+"?"+query, config.GetURL().String())
		})
	}
}

// TestConfigPingURL verifies that a config's ping URL starts at Watchgoose's
// ping endpoint and holds every field of the config.
func TestConfigPingURL(t *testing.T) {
	t.Parallel()

	// tests lists configs with the URL each one's ping goes to.
	tests := []struct {
		name   string
		want   string
		config Config
	}{
		{name: "check UUID", config: Config{Key: testUUID}, want: "https://watchgoose.com/ping/" + testUUID},
		{
			name:   "every field",
			config: Config{Key: testPingKey, Slug: "db", State: "fail", Create: true, RunID: testRunID, Title: "T"},
			want:   "https://watchgoose.com/ping/" + testPingKey + "/db/fail?create=1&rid=" + testRunID,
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

// TestConfigPingURLAllocations verifies that a ping URL is built with one
// allocation.
func TestConfigPingURLAllocations(t *testing.T) { //nolint:paralleltest // AllocsPerRun cannot run in a parallel test.
	config := Config{Key: testPingKey, Slug: "database-backup", State: "fail", Create: true, RunID: testRunID}

	allocs := testing.AllocsPerRun(100, func() { _, _ = config.pingURL() })

	assert.InDelta(t, 1, allocs, 0)
}

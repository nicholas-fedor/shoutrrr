package watchgoose

import (
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// FuzzConfigPingURL checks the ping URL of any config that passes its checks.
//
// The URL parses and stays on Watchgoose's ping path. The service URL the
// config writes reads back to a config with the same ping URL.
//
// The seed corpus holds:
//   - a check UUID alone, in upper case, and with a state
//   - a ping key and slug, with create and a run ID
//   - keys that a URL host would read as a port, an escape, or a path
func FuzzConfigPingURL(f *testing.F) {
	f.Add(testUUID, "", "", "", false)
	f.Add(strings.ToUpper(testUUID), "", "FAIL", testRunID, false)
	f.Add(testPingKey, "database-backup", "start", testRunID, true)
	f.Add("a_b-C0", "db_1", "255", "", true)
	f.Add("a;b%c", "db", "", "", false)
	f.Add("a:443", "db", "", "", false)
	f.Add("a/b", "db", "", "", false)

	f.Fuzz(func(t *testing.T, key, slug, state, runID string, create bool) {
		config := Config{Key: key, Slug: slug, State: state, RunID: runID, Create: create}

		target, err := config.pingURL()
		if err != nil {
			require.Empty(t, target)

			return
		}

		require.True(t, strings.HasPrefix(target, pingBase), "ping URL %q", target)

		parsed, err := url.Parse(target)
		require.NoError(t, err)
		require.Equal(t, "watchgoose.com", parsed.Host)

		serviceURL, err := url.Parse(config.GetURL().String())
		require.NoError(t, err, "service URL of %+v", config)

		readBack := &Config{}
		require.NoError(t, readBack.SetURL(serviceURL), "service URL %q", serviceURL)

		readBackTarget, err := readBack.pingURL()
		require.NoError(t, err)
		require.Equal(t, target, readBackTarget)
	})
}

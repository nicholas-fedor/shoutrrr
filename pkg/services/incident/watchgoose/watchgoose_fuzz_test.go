package watchgoose

import (
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// uuidPattern is the canonical text form of a UUID, which isUUID is checked
// against.
var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// FuzzIsUUID checks that isUUID accepts exactly the texts the UUID pattern
// matches.
//
// The seed corpus holds:
//   - a UUID in lower and in upper case
//   - a UUID that is too short, too long, or has no hyphens
//   - a UUID with a letter past f, a hyphen out of place, and a fifth hyphen
//   - a UUID in braces
//   - an empty text
func FuzzIsUUID(f *testing.F) {
	f.Add(testUUID)
	f.Add(strings.ToUpper(testUUID))
	f.Add(testUUID[:35])
	f.Add(testUUID + "0")
	f.Add(strings.ReplaceAll(testUUID, "-", ""))
	f.Add("5bf66975-d4c7-4bf5-bcc8-b8d8a82ea27g")
	f.Add("5bf66975ad4c7-4bf5-bcc8-b8d8a82ea278")
	f.Add("5bf66975-d4c7-4bf5-bcc8-b8d8-82ea278")
	f.Add("{bf66975-d4c7-4bf5-bcc8-b8d8a82ea27}")
	f.Add("")

	f.Fuzz(func(t *testing.T, text string) {
		require.Equal(t, uuidPattern.MatchString(text), isUUID(text))
	})
}

// FuzzConfigPingURL checks the ping URL of any config that passes its checks.
//
// The URL stays on Watchgoose's ping path. Its path holds the key and the
// optional slug and state as one segment each, with no dot segment. Its query
// holds only the create and run ID parameters. It has no fragment. The service
// URL the config writes reads back to a config with the same ping URL.
//
// The seed corpus holds:
//   - a check UUID alone, in upper case, and with each kind of state
//   - a ping key and slug, with create and a run ID
//   - keys, slugs, states, and run IDs that try to add a path segment, a query
//     parameter, or a fragment
func FuzzConfigPingURL(f *testing.F) {
	f.Add(testUUID, "", "", "", false)
	f.Add(strings.ToUpper(testUUID), "", "FAIL", testRunID, false)
	f.Add(testUUID, "", "255", "", false)
	f.Add(testPingKey, "database-backup", "start", testRunID, true)
	f.Add("a;b%c", "db_1", "log", "", true)
	f.Add("..", "db", "", "", false)
	f.Add("a/b", "db", "", "", false)
	f.Add(testPingKey, "../x", "", "", false)
	f.Add(testPingKey, "db?create=1", "", "", false)
	f.Add(testUUID, "", "fail/../x", "", false)
	f.Add(testUUID, "", "1#x", testRunID+"&create=1", false)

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
		require.Empty(t, parsed.Fragment)

		segments := strings.Split(strings.TrimPrefix(parsed.EscapedPath(), "/ping/"), "/")
		wantSegments := 1

		if slug != "" {
			wantSegments++
		}

		if lower := strings.ToLower(state); lower != "" && lower != stateSuccess {
			wantSegments++
		}

		require.Len(t, segments, wantSegments, "ping URL %q", target)

		for _, segment := range segments {
			decoded, err := url.PathUnescape(segment)
			require.NoError(t, err)
			require.NotContains(t, []string{"", ".", ".."}, decoded, "ping URL %q", target)
		}

		for name := range parsed.Query() {
			require.Contains(t, []string{"create", "rid"}, name, "ping URL %q", target)
		}

		require.Equal(t, create, parsed.Query().Has("create"))
		require.Equal(t, runID, parsed.Query().Get("rid"))

		serviceURL, err := url.Parse(config.GetURL().String())
		require.NoError(t, err, "service URL of %+v", config)

		readBack := &Config{}
		require.NoError(t, readBack.SetURL(serviceURL), "service URL %q", serviceURL)

		readBackTarget, err := readBack.pingURL()
		require.NoError(t, err)
		require.Equal(t, target, readBackTarget)
	})
}

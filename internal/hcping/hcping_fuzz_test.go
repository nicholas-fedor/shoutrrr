package hcping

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

// segmentPattern is the form of every path segment a ping writes. A segment in
// this form needs no escape and is no dot segment.
var segmentPattern = regexp.MustCompile(`^[-_0-9A-Za-z]+$`)

// FuzzIsUUID checks that isUUID accepts exactly the texts the UUID pattern
// matches.
//
// The seed corpus holds:
//   - a UUID in lower and in upper case
//   - a UUID that is too short, too long, or has no hyphens
//   - a UUID with a letter past f, a hyphen out of place, and a fifth hyphen
//   - a UUID in braces
//   - a UUID with a byte outside ASCII, and one with the bytes next to the
//     digits and letters in ASCII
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
	f.Add("5bf66975-d4c7-4bf5-bcc8-b8d8a82ea2\xc3\xa9")
	f.Add("/:@G`g75-d4c7-4bf5-bcc8-b8d8a82ea278")
	f.Add("5bf66975-d4c7-4bf5-bcc8-b8d8a82e/:@G")
	f.Add("")

	f.Fuzz(func(t *testing.T, text string) {
		require.Equal(t, uuidPattern.MatchString(text), isUUID(text))
	})
}

// FuzzPingURL checks the ping URL of any ping that passes its checks.
//
// The URL starts with the endpoint. Its path holds the key and the optional slug
// and state as one segment each, of letters, digits, hyphens, and underscores.
// Its query holds only the create and run ID parameters. It has no fragment.
//
// The seed corpus holds:
//   - a check UUID alone, in upper case, and with each kind of state
//   - a ping key and slug, with create and a run ID
//   - keys, slugs, states, and run IDs that try to add a path segment, a query
//     parameter, or a fragment
func FuzzPingURL(f *testing.F) {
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
		ping := Ping{Key: key, Slug: slug, State: state, RunID: runID, Create: create}

		target, err := ping.URL("https://ping.example/")
		if err != nil {
			require.Empty(t, target)

			return
		}

		require.True(t, strings.HasPrefix(target, "https://ping.example/"), "ping URL %q", target)

		parsed, err := url.Parse(target)
		require.NoError(t, err)
		require.Equal(t, "ping.example", parsed.Host)
		require.Empty(t, parsed.Fragment)

		segments := strings.Split(strings.TrimPrefix(parsed.EscapedPath(), "/"), "/")
		wantSegments := 1

		if slug != "" {
			wantSegments++
		}

		if lower := strings.ToLower(state); lower != "" && lower != stateSuccess {
			wantSegments++
		}

		require.Len(t, segments, wantSegments, "ping URL %q", target)

		for _, segment := range segments {
			require.Regexp(t, segmentPattern, segment, "ping URL %q", target)
		}

		for name := range parsed.Query() {
			require.Contains(t, []string{"create", "rid"}, name, "ping URL %q", target)
		}

		require.Equal(t, create, parsed.Query().Has("create"))
		require.Equal(t, runID, parsed.Query().Get("rid"))
	})
}

// FuzzSplitPath checks that the parts SplitPath reads out of a path make up
// the path. Joined by slashes, the base path, key, and slug give the path
// without the slashes around it. The key and the slug hold no slash. The slug
// is empty only for a key that is a UUID or the whole path.
//
// The seed corpus holds:
//   - a check UUID, alone and after a base path
//   - a ping key and slug, alone and after a base path
//   - a path of one segment, an empty path, and paths with empty segments
//   - a UUID after a UUID, and a segment that ends with a UUID
func FuzzSplitPath(f *testing.F) {
	f.Add("/" + testUUID)
	f.Add("/tools/hc/ping/" + testUUID + "/")
	f.Add("/" + testPingKey + "/db")
	f.Add("ping/" + testPingKey + "/db")
	f.Add("/" + testPingKey)
	f.Add("")
	f.Add("//")
	f.Add("/a//b/")
	f.Add("/" + testUUID + "/" + testUUID)
	f.Add("/a/x" + testUUID)

	f.Fuzz(func(t *testing.T, path string) {
		base, key, slug := SplitPath(path)

		parts := []string{key}
		if slug != "" {
			parts = append(parts, slug)
		}

		if base != "" {
			parts = append([]string{base}, parts...)
		}

		trimmed := strings.Trim(path, "/")

		require.NotContains(t, key, "/")
		require.NotContains(t, slug, "/")
		require.Equal(t, trimmed, strings.Join(parts, "/"), "path %q", path)

		if slug == "" {
			require.True(t, isUUID(key) || !strings.Contains(trimmed, "/"), "path %q reads without a slug", path)
		}
	})
}

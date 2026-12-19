package healthchecks

import (
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/internal/hcping"
)

// FuzzConfigPingURL checks the ping URL of any config that passes its checks.
//
// The URL starts with what [url.URL] writes for the config's scheme, host, and
// base path. It then reaches the config's host. Its path holds no dot segment.
// It has no user info and no fragment. The service URL the config writes reads
// back to a config with the same ping URL.
//
// The seed corpus holds:
//   - a check UUID on Healthchecks.io, in upper case, and with a state
//   - a ping key and slug after a base path, with create and a run ID
//   - hosts with a port, an IPv6 address with a zone, and a letter outside ASCII
//   - base paths with a space, a percent sign, and a question mark
//   - a base path of one asterisk, which a URL writes unescaped as a whole path
//   - hosts and paths that try to change the host or walk the path
func FuzzConfigPingURL(f *testing.F) {
	f.Add(hostedHost, "/"+testUUID, "", "", false, false)
	f.Add(hostedHost, strings.ToUpper(testUUID)+"/", "FAIL", testRunID, false, false)
	f.Add("hc.example.com:8000", "/ping/"+testPingKey+"/database-backup", "start", testRunID, true, true)
	f.Add("[fe80::1%eth0]:8000", "/ping/"+testUUID, "255", "", false, false)
	f.Add("hç.example.com", "/"+testUUID, "", "", false, true)
	f.Add(selfHostedHost, "/health checks/100%/a?b/"+testUUID, "log", "", false, false)
	f.Add(selfHostedHost, "/*/"+testPingKey+"/db", "", "", false, false)
	f.Add(selfHostedHost, "/../"+testUUID, "", "", false, false)
	f.Add(selfHostedHost, "/./"+testPingKey+"/db", "", "", false, false)
	f.Add("evil.example@"+hostedHost, "/"+testUUID, "", "", false, false)
	f.Add(hostedHost+"/x", "/"+testUUID, "", "", false, false)

	f.Fuzz(func(t *testing.T, host, path, state, runID string, create, disableTLS bool) {
		config := Config{Host: host, Path: path, State: state, RunID: runID, Create: create, DisableTLS: disableTLS}

		target, err := config.pingURL()
		if err != nil {
			require.Empty(t, target)

			return
		}

		base, _, _ := hcping.SplitPath(path)
		endpoint := url.URL{Scheme: schemeHTTPS, Host: host, Path: "/"}

		if disableTLS {
			endpoint.Scheme = schemeHTTP
		}

		if base != "" {
			endpoint.Path = "/" + base + "/"
		}

		require.True(t, strings.HasPrefix(target, endpoint.String()), "ping URL %q does not start with %q", target, endpoint.String())

		parsed, err := url.Parse(target)
		require.NoError(t, err, "ping URL %q", target)
		require.Equal(t, host, parsed.Host)
		require.Empty(t, parsed.Fragment)
		require.Empty(t, parsed.User)

		for segment := range strings.SplitSeq(parsed.Path, "/") {
			require.NotContains(t, []string{".", ".."}, segment, "ping URL %q", target)
		}

		serviceURL, err := url.Parse(config.GetURL().String())
		require.NoError(t, err, "service URL of %+v", config)

		readBack := &Config{}
		require.NoError(t, readBack.SetURL(serviceURL), "service URL %q", serviceURL)

		readBackTarget, err := readBack.pingURL()
		require.NoError(t, err)
		require.Equal(t, target, readBackTarget)
	})
}

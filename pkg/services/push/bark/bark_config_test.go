package bark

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

// TestConfigGetAPIURL verifies that GetAPIURL joins the configured path and the
// endpoint with exactly one slash between each part.
func TestConfigGetAPIURL(t *testing.T) {
	t.Parallel()

	// tests lists configured paths with the API URL each should produce.
	tests := []struct {
		name string
		path string
		want string
	}{
		{name: "bare path", path: "path", want: "https://host/path/endpoint"},
		{name: "leading slash", path: "/path", want: "https://host/path/endpoint"},
		{name: "leading and trailing slashes", path: "/path/", want: "https://host/path/endpoint"},
		{name: "trailing slash", path: "path/", want: "https://host/path/endpoint"},
		{name: "root path", path: "/", want: "https://host/endpoint"},
		{name: "empty path", path: "", want: "https://host/endpoint"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			config := &Config{Host: "host", Path: tt.path, Scheme: "https"}

			assert.Equal(t, tt.want, config.GetAPIURL("endpoint"))
		})
	}

	t.Run("TLS disabled", func(t *testing.T) {
		t.Parallel()

		config := &Config{Host: "host", Path: "/", Scheme: "https", DisableTLS: true}

		assert.Equal(t, "http://host/endpoint", config.GetAPIURL("endpoint"))
	})

	t.Run("deprecated http scheme", func(t *testing.T) {
		t.Parallel()

		config := &Config{Host: "host", Path: "/", Scheme: "HTTP"}

		assert.Equal(t, "http://host/endpoint", config.GetAPIURL("endpoint"))
	})
}

// TestConfigSetURLScheme verifies how the disabletls key and the deprecated
// scheme key choose the protocol.
//
// A scheme of http, in any case, turns TLS off. disabletls wins when the
// query sets both, whatever their order. A scheme other than http or https is
// rejected.
func TestConfigSetURLScheme(t *testing.T) {
	t.Parallel()

	// tests lists queries with the protocol the API URL should use.
	tests := []struct {
		name    string
		query   string
		wantAPI string
	}{
		{name: "default", query: "", wantAPI: "https://hostname/push"},
		{name: "disabletls", query: "?disabletls=yes", wantAPI: "http://hostname/push"},
		{name: "http scheme", query: "?scheme=http", wantAPI: "http://hostname/push"},
		{name: "uppercase http scheme", query: "?scheme=HTTP", wantAPI: "http://hostname/push"},
		{name: "https scheme", query: "?scheme=https", wantAPI: "https://hostname/push"},
		{name: "disabletls after scheme", query: "?scheme=http&disabletls=no", wantAPI: "https://hostname/push"},
		{name: "disabletls before scheme", query: "?disabletls=no&scheme=http", wantAPI: "https://hostname/push"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			config := &Config{}
			require.NoError(t, config.SetURL(parseTestURL(t, "bark://:devicekey@hostname"+tt.query)))

			assert.Equal(t, tt.wantAPI, config.GetAPIURL("push"))
		})
	}

	t.Run("invalid scheme", func(t *testing.T) {
		t.Parallel()

		err := (&Config{}).SetURL(parseTestURL(t, "bark://:devicekey@hostname?scheme=ftp"))

		require.ErrorIs(t, err, format.ErrInvalidValueForType)
	})

	t.Run("disabletls over a Scheme set in code", func(t *testing.T) {
		t.Parallel()

		config := &Config{Scheme: "http"}
		require.NoError(t, config.SetURL(parseTestURL(t, "bark://:devicekey@hostname?disabletls=no")))

		assert.Equal(t, "https://hostname/push", config.GetAPIURL("push"))
	})
}

// TestConfigSetURL verifies that SetURL reads the device key, host, path, and
// query props from a service URL.
func TestConfigSetURL(t *testing.T) {
	t.Parallel()

	// tests lists service URLs with the config each should produce.
	tests := []struct {
		name   string
		rawURL string
		want   Config
	}{
		{
			name:   "required fields only",
			rawURL: "bark://:devicekey@hostname",
			want:   Config{Host: "hostname", DeviceKey: "devicekey", Scheme: "https"},
		},
		{
			name:   "path and port",
			rawURL: "bark://:devicekey@hostname:8080/bark/",
			want:   Config{Host: "hostname:8080", Path: "/bark/", DeviceKey: "devicekey", Scheme: "https"},
		},
		{
			name: "all props",
			rawURL: "bark://:device-key@example.com:2225/?badge=5&category=CAT&copy=COPY&group=GROUP" +
				"&icon=https%3A%2F%2Fexample.com%2Ficon.png&scheme=http&sound=bell&title=TITLE&url=URL",
			want: Config{
				Title:      "TITLE",
				Host:       "example.com:2225",
				Path:       "/",
				DeviceKey:  "device-key",
				Scheme:     "https",
				DisableTLS: true,
				Sound:      "bell",
				Badge:      5,
				Icon:       "https://example.com/icon.png",
				Group:      "GROUP",
				URL:        "URL",
				Category:   "CAT",
				Copy:       "COPY",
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

// TestConfigSetURLErrors verifies that SetURL rejects a URL without a device
// key or host, and a URL with an unknown or invalid query prop.
func TestConfigSetURLErrors(t *testing.T) {
	t.Parallel()

	// tests lists invalid service URLs with the errors each should match.
	tests := []struct {
		wantErrs []error
		name     string
		rawURL   string
	}{
		{
			name:     "missing device key",
			rawURL:   "bark://hostname",
			wantErrs: []error{ErrMissingDeviceKey},
		},
		{
			name:     "missing host",
			rawURL:   "bark://:devicekey@",
			wantErrs: []error{ErrMissingHost},
		},
		{
			name:     "unknown prop",
			rawURL:   "bark://:mock-device@host/?foo=bar",
			wantErrs: []error{ErrSetQueryFailed, format.ErrInvalidConfigKey},
		},
		{
			name:     "invalid badge",
			rawURL:   "bark://:mock-device@host/?badge=many",
			wantErrs: []error{ErrSetQueryFailed},
		},
		{
			name:     "negative badge",
			rawURL:   "bark://:mock-device@host/?badge=-1",
			wantErrs: []error{ErrInvalidBadge},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := (&Config{}).SetURL(parseTestURL(t, tt.rawURL))

			for _, wantErr := range tt.wantErrs {
				require.ErrorIs(t, err, wantErr)
			}
		})
	}
}

// TestConfigGetURL verifies that GetURL serializes a config back to the
// service URL that SetURL read.
func TestConfigGetURL(t *testing.T) {
	t.Parallel()

	rawURL := "bark://:device-key@example.com:2225/?badge=5&disabletls=Yes&group=GROUP&skiptlsverify=Yes&title=TITLE&url=URL"
	config := &Config{}
	require.NoError(t, config.SetURL(parseTestURL(t, rawURL)))

	assert.Equal(t, rawURL, config.GetURL().String())
}

// TestConfigGetURLUnrootedPath verifies that GetURL writes a path without a
// leading slash, as a config built in code may hold, with one. The URL's text
// then reads back with the same host and path. An empty path stays empty.
//
// Without the slash, a URL without a host would read back with the path's
// first segment as its host instead of failing for the missing host.
func TestConfigGetURLUnrootedPath(t *testing.T) {
	t.Parallel()

	// tests lists hosts and paths with the path GetURL should write and the
	// error reading its text back should give.
	tests := []struct {
		wantErr  error
		name     string
		host     string
		path     string
		wantPath string
	}{
		{name: "with a host", host: "example.com", path: "sub", wantPath: "/sub"},
		{name: "without a host", path: "sub", wantPath: "/sub", wantErr: ErrMissingHost},
		{name: "without a path", host: "example.com"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			config := &Config{Host: tt.host, DeviceKey: "device-key", Path: tt.path}
			written := config.GetURL()
			assert.Equal(t, tt.wantPath, written.Path)

			restored := &Config{}
			err := restored.SetURL(parseTestURL(t, written.String()))

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.host, restored.Host)
			assert.Equal(t, tt.wantPath, restored.Path)
		})
	}
}

// TestConfigGetURLCategory verifies that GetURL leaves out the deprecated
// category without changing the config.
func TestConfigGetURLCategory(t *testing.T) {
	t.Parallel()

	config := &Config{}
	require.NoError(t, config.SetURL(parseTestURL(t, "bark://:device-key@example.com/?category=CAT")))

	original := *config

	assert.Equal(t, "bark://:device-key@example.com/?", config.GetURL().String())
	assert.Equal(t, original, *config)
}

// TestConfigGetURLScheme verifies that GetURL writes a Scheme of http set in
// code as disabletls without changing the config.
//
// A config URL never carries the deprecated scheme key, so an invalid scheme
// is left out. A send reports it.
func TestConfigGetURLScheme(t *testing.T) {
	t.Parallel()

	// tests lists schemes with the query GetURL should write for them.
	tests := []struct {
		name      string
		scheme    string
		wantQuery string
	}{
		{name: "http", scheme: "http", wantQuery: "disabletls=Yes"},
		{name: "uppercase https", scheme: "HTTPS", wantQuery: ""},
		{name: "invalid", scheme: "ftp", wantQuery: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			config := &Config{Host: "hostname", DeviceKey: "devicekey", Path: "/", Scheme: tt.scheme}
			original := *config

			assert.Equal(t, tt.wantQuery, config.GetURL().RawQuery)
			assert.Equal(t, original, *config)
		})
	}
}

// TestConfigQueryResolver verifies the config's query props.
//
// An unknown key is rejected and the defaults apply cleanly. The config has
// ten keys and no enums.
func TestConfigQueryResolver(t *testing.T) {
	t.Parallel()

	t.Run("unknown key", func(t *testing.T) {
		t.Parallel()

		value, err := format.GetConfigQueryResolver(&Config{}).Get("invalid query var")

		require.ErrorIs(t, err, format.ErrInvalidConfigKey)
		assert.Empty(t, value)
	})

	t.Run("default values", func(t *testing.T) {
		t.Parallel()

		config := &Config{}
		resolver := format.NewPropKeyResolver(config)

		require.NoError(t, resolver.SetDefaultProps(config))
		assert.Equal(t, Config{Scheme: "https"}, *config)
	})

	t.Run("counts", func(t *testing.T) {
		t.Parallel()

		config := &Config{}

		assert.Empty(t, config.Enums())
		assert.Len(t, format.GetConfigQueryResolver(config).QueryFields(), 11)
	})
}

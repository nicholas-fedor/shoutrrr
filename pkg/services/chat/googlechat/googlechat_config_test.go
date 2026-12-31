package googlechat

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/format"
)

// TestConfigSetURL verifies that SetURL reads the host, path, key, and token
// from a service URL and applies the default host when the URL omits it. The
// key, the token, and a webhook path are required. Only Google's host is valid,
// and a query key that is not a setting is an error.
func TestConfigSetURL(t *testing.T) {
	t.Parallel()

	// tests lists service URLs with the config or error SetURL produces.
	tests := []struct {
		name    string
		rawURL  string
		want    Config
		wantErr error
	}{
		{
			name:   "key and token",
			rawURL: "googlechat://chat.googleapis.com/v1/spaces/FOO/messages?key=bar&token=baz",
			want:   Config{Host: "chat.googleapis.com", Path: "/v1/spaces/FOO/messages", Key: "bar", Token: "baz"},
		},
		{
			name:   "omitted host",
			rawURL: "googlechat:///v1/spaces/FOO/messages?key=bar&token=baz",
			want:   Config{Host: "chat.googleapis.com", Path: "/v1/spaces/FOO/messages", Key: "bar", Token: "baz"},
		},
		{
			name:   "host in another letter case",
			rawURL: "googlechat://Chat.GoogleAPIs.com/v1/spaces/FOO/messages?key=bar&token=baz",
			want:   Config{Host: "chat.googleapis.com", Path: "/v1/spaces/FOO/messages", Key: "bar", Token: "baz"},
		},
		{
			name: "thread options as Google spells them",
			rawURL: "googlechat://chat.googleapis.com/v1/spaces/FOO/messages?key=bar&token=baz" +
				"&threadKey=nightly&messageReplyOption=REPLY_MESSAGE_OR_FAIL",
			want: Config{
				Host: "chat.googleapis.com", Path: "/v1/spaces/FOO/messages", Key: "bar", Token: "baz",
				ThreadKey: "nightly", MessageReplyOption: ReplyOrFail,
			},
		},
		{
			name:    "unknown query key",
			rawURL:  "googlechat://chat.googleapis.com/v1/spaces/FOO/messages?key=bar&token=baz&thread=nightly",
			wantErr: format.ErrInvalidConfigKey,
		},
		{
			name:    "another host",
			rawURL:  "googlechat://chat.example.com/v1/spaces/FOO/messages?key=bar&token=baz",
			wantErr: ErrInvalidHost,
		},
		{
			name:    "host that starts with Google's",
			rawURL:  "googlechat://chat.googleapis.com.example.com/v1/spaces/FOO/messages?key=bar&token=baz",
			wantErr: ErrInvalidHost,
		},
		{
			name:    "no query",
			rawURL:  "googlechat://chat.googleapis.com/v1/spaces/FOO/messages",
			wantErr: ErrMissingKey,
		},
		{
			name:    "missing key",
			rawURL:  "googlechat://chat.googleapis.com/v1/spaces/FOO/messages?token=baz",
			wantErr: ErrMissingKey,
		},
		{
			name:    "missing token",
			rawURL:  "googlechat://chat.googleapis.com/v1/spaces/FOO/messages?key=bar",
			wantErr: ErrMissingToken,
		},
		{
			name:    "bare scheme",
			rawURL:  "googlechat:",
			wantErr: ErrMissingKey,
		},
		{
			name:    "empty key",
			rawURL:  "googlechat://chat.googleapis.com/v1/spaces/FOO/messages?key=&token=baz",
			wantErr: ErrMissingKey,
		},
		{
			name:    "empty token",
			rawURL:  "googlechat://chat.googleapis.com/v1/spaces/FOO/messages?key=bar&token=",
			wantErr: ErrMissingToken,
		},
		{
			name:    "no path",
			rawURL:  "googlechat://chat.googleapis.com?key=bar&token=baz",
			wantErr: ErrMissingPath,
		},
		{
			name:    "root path",
			rawURL:  "googlechat://chat.googleapis.com/?key=bar&token=baz",
			wantErr: ErrMissingPath,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			serviceURL, err := url.Parse(tt.rawURL)
			require.NoError(t, err)

			config := &Config{}
			err = config.SetURL(serviceURL)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, *config)
		})
	}
}

// TestConfigSetURLReplacesConfig verifies that a setting which a URL leaves
// out does not keep the value that an earlier URL gave the same config.
func TestConfigSetURLReplacesConfig(t *testing.T) {
	t.Parallel()

	// tests lists later URLs with the config or error that SetURL produces.
	tests := []struct {
		name    string
		rawURL  string
		want    Config
		wantErr error
	}{
		{
			name:   "no thread settings",
			rawURL: "googlechat:///v1/spaces/OTHER/messages?key=k&token=t",
			want:   Config{Host: DefaultHost, Path: "/v1/spaces/OTHER/messages", Key: "k", Token: "t"},
		},
		{name: "no key", rawURL: "googlechat:///v1/spaces/OTHER/messages?token=t", wantErr: ErrMissingKey},
		{name: "no token", rawURL: "googlechat:///v1/spaces/OTHER/messages?key=k", wantErr: ErrMissingToken},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			serviceURL, err := url.Parse(tt.rawURL)
			require.NoError(t, err)

			// The config holds what an earlier URL with every setting leaves.
			config := &Config{
				Host:               DefaultHost,
				Path:               "/v1/spaces/FOO/messages",
				Token:              "baz",
				Key:                "bar",
				ThreadKey:          "nightly",
				MessageReplyOption: ReplyOrFail,
			}

			err = config.SetURL(serviceURL)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, *config)
		})
	}
}

// TestConfigGetURL verifies that GetURL rebuilds the service URL that SetURL
// read, so a config survives a round trip through its URL.
func TestConfigGetURL(t *testing.T) {
	t.Parallel()

	const rawURL = "googlechat://chat.googleapis.com/v1/spaces/FOO/messages?key=bar&messagereplyoption=REPLY_MESSAGE_OR_FAIL&threadkey=nightly&token=baz"

	serviceURL, err := url.Parse(rawURL)
	require.NoError(t, err)

	config := &Config{}
	require.NoError(t, config.SetURL(serviceURL))

	assert.Equal(t, rawURL, config.GetURL().String())
}

// TestConfigGetURLOmittedHost verifies that a config read from a URL without a
// host writes the default host, and that SetURL restores the same config.
func TestConfigGetURLOmittedHost(t *testing.T) {
	t.Parallel()

	serviceURL, err := url.Parse("googlechat:///v1/spaces/FOO/messages?key=bar&token=baz")
	require.NoError(t, err)

	config := &Config{}
	require.NoError(t, config.SetURL(serviceURL))

	got := config.GetURL()
	assert.Equal(t, "googlechat://chat.googleapis.com/v1/spaces/FOO/messages?key=bar&token=baz", got.String())

	restored := &Config{}
	require.NoError(t, restored.SetURL(got))
	assert.Equal(t, *config, *restored)
}

// TestConfigGetURLUnrootedPath verifies that GetURL writes a path without a
// leading slash, as a config built in code may hold, with one. The URL's text
// then reads back with the same host, or the default host for a config
// without one. An empty path stays empty.
//
// Without the slash, a URL without a host would read back with the path's
// first segment as its host.
func TestConfigGetURLUnrootedPath(t *testing.T) {
	t.Parallel()

	// tests lists hosts and paths with the path GetURL should write and the
	// host or error reading its text back should give.
	tests := []struct {
		wantErr  error
		name     string
		host     string
		path     string
		wantPath string
		wantHost string
	}{
		{name: "with a host", host: DefaultHost, path: "v1/spaces/FOO/messages", wantPath: "/v1/spaces/FOO/messages", wantHost: DefaultHost},
		{name: "without a host", path: "v1/spaces/FOO/messages", wantPath: "/v1/spaces/FOO/messages", wantHost: DefaultHost},
		{name: "without a path", host: DefaultHost, wantErr: ErrMissingPath},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			config := &Config{Host: tt.host, Path: tt.path, Key: "bar", Token: "baz"}
			written := config.GetURL()
			assert.Equal(t, tt.wantPath, written.Path)

			serviceURL, err := url.Parse(written.String())
			require.NoError(t, err)

			restored := &Config{}
			err = restored.SetURL(serviceURL)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.wantHost, restored.Host)
			assert.Equal(t, tt.wantPath, restored.Path)
		})
	}
}

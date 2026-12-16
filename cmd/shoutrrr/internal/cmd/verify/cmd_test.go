package verify

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/cmd/shoutrrr/internal/cmd/options"
)

// discordURL is a valid Discord URL whose token is a marker that must not leak.
const discordURL = "discord://SECRETtoken@123456789"

// execute runs the verify command with the arguments and environment and returns
// its stdout and error.
func execute(t *testing.T, args []string, env map[string]string) (string, error) {
	t.Helper()

	command := NewCommand(func(key string) (string, bool) {
		value, ok := env[key]

		return value, ok
	})

	var stdout bytes.Buffer

	// Cobra reads the process's own arguments when given nil, so the command
	// always gets a list.
	command.SetArgs(append([]string{}, args...))
	command.SetOut(&stdout)
	command.SetErr(&bytes.Buffer{})
	command.SilenceErrors = true
	command.SilenceUsage = true

	err := command.ExecuteContext(t.Context())

	return stdout.String(), err
}

// TestVerifyPrintsConfig verifies that a valid URL from a flag, an argument, or
// the environment prints its settings. Secrets are masked unless asked for.
func TestVerifyPrintsConfig(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		args       []string
		env        map[string]string
		wantSecret bool
	}{
		{name: "argument", args: []string{discordURL}},
		{name: "flag", args: []string{"--url", discordURL}},
		{name: "environment", env: map[string]string{"SHOUTRRR_URL": discordURL}},
		{name: "show sensitive flag", args: []string{"-x", discordURL}, wantSecret: true},
		{
			name:       "show sensitive from the environment",
			args:       []string{discordURL},
			env:        map[string]string{"SHOUTRRR_SHOW_SENSITIVE": "true"},
			wantSecret: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			stdout, err := execute(t, tc.args, tc.env)
			require.NoError(t, err)
			assert.Contains(t, stdout, "123456789")
			assert.Equal(t, tc.wantSecret, strings.Contains(stdout, "SECRETtoken"))
		})
	}
}

// TestVerifyRejectsInvalidURL verifies that a URL no service accepts fails with
// ErrConfig. The error gives the reason without the URL's secrets.
func TestVerifyRejectsInvalidURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		url    string
		reason string
	}{
		{name: "unknown service", url: "nope://SECRETtoken@x", reason: "unknown service"},
		{name: "invalid setting", url: "discord://SECRETtoken@abc", reason: "invalid webhook ID"},
		{name: "malformed query", url: "discord://SECRETtoken@123456789?%zz", reason: "invalid URL query"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			stdout, err := execute(t, []string{tc.url}, nil)
			require.ErrorIs(t, err, options.ErrConfig)
			assert.NotContains(t, err.Error(), "SECRETtoken")
			assert.Empty(t, stdout)
			assert.ErrorContains(t, err, tc.reason)
		})
	}
}

// TestVerifyUsage verifies that verify takes exactly one URL.
func TestVerifyUsage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{name: "no URL", wantErr: "no service URL given"},
		{name: "two URL flags", args: []string{"-u", "logger://", "-u", "logger://"}, wantErr: "exactly one service URL, not 2"},
		{name: "an argument after the URL flag", args: []string{"-u", "logger://", "logger://"}, wantErr: "no flag left to fill"},
		{name: "two arguments", args: []string{"logger://", "logger://"}, wantErr: "accepts at most 1 arg"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := execute(t, tc.args, nil)
			require.ErrorIs(t, err, options.ErrUsage)
			require.ErrorContains(t, err, tc.wantErr)
		})
	}
}

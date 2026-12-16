package docs

import (
	"bytes"
	"slices"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/cmd/shoutrrr/internal/cmd/options"
	"github.com/nicholas-fedor/shoutrrr/pkg/router"
)

// execute runs the docs command with the arguments and returns its stdout and
// error.
func execute(t *testing.T, args ...string) (string, error) {
	t.Helper()

	command := NewCommand()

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

// TestDocsRenders verifies both formats for one and several services, in any
// case.
func TestDocsRenders(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		args     []string
		contains []string
	}{
		{name: "console", args: []string{"discord"}, contains: []string{"WebhookID", "<URL: Host>"}},
		{name: "console is the default", args: []string{"-f", "console", "discord"}, contains: []string{"WebhookID"}},
		{name: "markdown", args: []string{"--format", "markdown", "ntfy"}, contains: []string{"### URL Fields", "`?key=value&key=value`"}},
		{name: "several services", args: []string{"discord", "gotify"}, contains: []string{"WebhookID", "Token"}},
		{name: "any case", args: []string{"DISCORD"}, contains: []string{"WebhookID"}},
		{name: "a service without props", args: []string{"-f", "markdown", "logger"}, contains: []string{"*This service takes no query or param props.*"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			stdout, err := execute(t, tc.args...)
			require.NoError(t, err)

			for _, want := range tc.contains {
				assert.Contains(t, stdout, want)
			}
		})
	}
}

// TestDocsEveryService verifies that every service renders in both formats.
func TestDocsEveryService(t *testing.T) {
	t.Parallel()

	services := (&router.ServiceRouter{}).ListServices()

	for _, docFormat := range formats {
		_, err := execute(t, append([]string{"-f", docFormat}, services...)...)
		require.NoError(t, err, docFormat)
	}
}

// TestDocsUsage verifies the usage errors, which list the choices.
func TestDocsUsage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{name: "no service", wantErr: "no service given (available: bark,"},
		{name: "unknown service", args: []string{"nope"}, wantErr: `unknown service "nope" (available: bark,`},
		{name: "unknown format", args: []string{"-f", "html", "discord"}, wantErr: `unknown format "html" (available: console, markdown)`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			stdout, err := execute(t, tc.args...)
			require.ErrorIs(t, err, options.ErrUsage)
			require.ErrorContains(t, err, tc.wantErr)
			assert.Empty(t, stdout)
		})
	}
}

// TestDocsCompletion verifies that completion offers the services the arguments
// do not name yet, sorted, and the output formats for the format flag. Neither
// offers file names.
func TestDocsCompletion(t *testing.T) {
	t.Parallel()

	command := NewCommand()

	services, directive := command.ValidArgsFunction(command, nil, "")
	assert.Contains(t, services, "discord")
	assert.True(t, slices.IsSorted(services))
	assert.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)

	rest, _ := command.ValidArgsFunction(command, []string{"discord", "ntfy"}, "")
	assert.Len(t, rest, len(services)-2)
	assert.NotContains(t, rest, "discord")
	assert.NotContains(t, rest, "ntfy")

	completeFormat, found := command.GetFlagCompletionFunc(flagFormat)
	require.True(t, found)

	got, directive := completeFormat(command, nil, "")
	assert.Equal(t, []cobra.Completion{formatConsole, formatMarkdown}, got)
	assert.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive)
}

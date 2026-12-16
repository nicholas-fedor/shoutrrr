package cmd

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/cmd/shoutrrr/internal/cmd/options"
)

// execute runs the root command with the arguments and returns its stdout and
// error.
func execute(t *testing.T, args ...string) (string, error) {
	t.Helper()

	var stdout bytes.Buffer

	root := NewRoot(Dependencies{
		Stdin:     strings.NewReader(""),
		Stdout:    &stdout,
		Stderr:    &bytes.Buffer{},
		LookupEnv: func(string) (string, bool) { return "", false },
		Version:   "v1.2.3",
	})

	// Cobra reads the process's own arguments when given nil, so the command
	// always gets a list.
	root.SetArgs(append([]string{}, args...))

	err := root.ExecuteContext(t.Context())

	return stdout.String(), err
}

// TestRootCommands verifies that every command is reachable. Cobra adds the
// completion command only when the root runs, which is why the test runs it and
// the help command.
func TestRootCommands(t *testing.T) {
	t.Parallel()

	root := NewRoot(Dependencies{LookupEnv: nil, Version: ""})

	for _, name := range []string{"send", "verify", "generate", "docs", "version"} {
		command, _, err := root.Find([]string{name})
		require.NoError(t, err, name)
		assert.Equal(t, name, command.Name())
	}

	completion, err := execute(t, "completion", "bash")
	require.NoError(t, err)
	assert.Contains(t, completion, "bash completion")

	help, err := execute(t, "help", "send")
	require.NoError(t, err)
	assert.Contains(t, help, "--message")
}

// TestRootHelpAndVersion verifies that the root prints its help without a command
// and its version with --version.
func TestRootHelpAndVersion(t *testing.T) {
	t.Parallel()

	help, err := execute(t)
	require.NoError(t, err)
	assert.Contains(t, help, "Available Commands:")

	version, err := execute(t, "--version")
	require.NoError(t, err)
	assert.Equal(t, "shoutrrr version v1.2.3\n", version)
}

// TestRootUsageErrors verifies that an unknown command or flag is a usage error,
// on the root and on a subcommand. A help topic that names no command is a usage
// error too.
func TestRootUsageErrors(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{
		{"bogus"},
		{"--bogus"},
		{"send", "--bogus"},
		{"help", "bogus"},
	} {
		_, err := execute(t, args...)
		require.ErrorIs(t, err, options.ErrUsage, args)
	}
}

// TestRootSuggestsCommands verifies that a mistyped command names the commands
// close to it, and that an argument close to none names no command. It also
// checks that a help topic must name a command in full.
func TestRootSuggestsCommands(t *testing.T) {
	t.Parallel()

	_, err := execute(t, "sned")
	require.ErrorIs(t, err, options.ErrUsage)
	require.EqualError(t, err, `invalid usage: unknown command "sned" for "shoutrrr" (did you mean send?)`)

	_, err = execute(t, "bogus")
	require.ErrorIs(t, err, options.ErrUsage)
	require.EqualError(t, err, `invalid usage: unknown command "bogus" for "shoutrrr"`)

	_, err = execute(t, "help", "sned")
	require.ErrorIs(t, err, options.ErrUsage)
	require.EqualError(t, err, `invalid usage: unknown command "sned" for "shoutrrr" (did you mean send?)`)

	_, err = execute(t, "help", "send", "bogus")
	require.ErrorIs(t, err, options.ErrUsage)
	require.EqualError(t, err, `invalid usage: unknown command "bogus" for "shoutrrr send"`)

	help, err := execute(t, "help", "completion", "bash")
	require.NoError(t, err)
	assert.Contains(t, help, "bash")
}

// TestRootCompletionDirective verifies that completion offers no file names
// unless a command asks for them. The send command asks for none, and the
// generate command asks for them after the generator.
func TestRootCompletionDirective(t *testing.T) {
	t.Parallel()

	send, err := execute(t, cobra.ShellCompRequestCmd, "send", "")
	require.NoError(t, err)
	assert.Contains(t, send, fmt.Sprintf(":%d\n", cobra.ShellCompDirectiveNoFileComp))

	generate, err := execute(t, cobra.ShellCompRequestCmd, "generate", "smtp", "oauth2", "")
	require.NoError(t, err)
	assert.Contains(t, generate, fmt.Sprintf(":%d\n", cobra.ShellCompDirectiveDefault))
}

// TestRootCompletionUsage verifies that an unknown shell or an extra argument to
// the completion command is a usage error, that a mistyped shell gets a
// suggestion, and that the completion command without a shell prints its help.
// It also checks that the scripts go to the command's output.
func TestRootCompletionUsage(t *testing.T) {
	t.Parallel()

	_, err := execute(t, "completion", "zsh", "extra")
	require.ErrorIs(t, err, options.ErrUsage)

	_, err = execute(t, "completion", "zhs")
	require.ErrorIs(t, err, options.ErrUsage)
	require.EqualError(t, err, `invalid usage: unknown command "zhs" for "shoutrrr completion" (did you mean zsh?)`)

	help, err := execute(t, "completion")
	require.NoError(t, err)
	assert.Contains(t, help, "Generate the autocompletion script")

	script, err := execute(t, "completion", "zsh")
	require.NoError(t, err)
	assert.Contains(t, script, "zsh completion")
}

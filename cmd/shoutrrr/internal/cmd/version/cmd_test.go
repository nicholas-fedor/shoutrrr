package version

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/cmd/shoutrrr/internal/cmd/options"
)

// TestVersion verifies the printed line and that arguments are a usage error.
func TestVersion(t *testing.T) {
	t.Parallel()

	command := NewCommand("v1.2.3")

	var stdout bytes.Buffer

	command.SetOut(&stdout)
	command.SetArgs([]string{})
	require.NoError(t, command.ExecuteContext(t.Context()))
	assert.Equal(t, "shoutrrr version v1.2.3\n", stdout.String())

	command = NewCommand("v1.2.3")
	command.SetArgs([]string{"extra"})
	command.SetOut(&bytes.Buffer{})
	command.SetErr(&bytes.Buffer{})
	command.SilenceErrors = true
	command.SilenceUsage = true
	require.ErrorIs(t, command.ExecuteContext(t.Context()), options.ErrUsage)
}

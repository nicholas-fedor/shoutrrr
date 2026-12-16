package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/shoutrrr/cmd/shoutrrr/internal/cmd/options"
)

// errUnexpected is an error no command classifies.
var errUnexpected = errors.New("unexpected")

// TestExecute verifies the exit code and stderr of whole runs, which include
// successful runs, usage errors with their help hint, and a URL no service
// accepts.
func TestExecute(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		args       []string
		env        map[string]string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{name: "version", args: []string{"version"}, wantCode: exitOK, wantStdout: "shoutrrr version "},
		{
			name:       "send through the logger service",
			args:       []string{"send", "logger://", "hello"},
			wantCode:   exitOK,
			wantStderr: "INFO hello service=logger\n",
		},
		{
			name:       "URL from the environment and message from stdin",
			env:        map[string]string{"SHOUTRRR_URL": "logger://"},
			args:       []string{"send"},
			wantCode:   exitOK,
			wantStderr: "INFO from stdin service=logger\n",
		},
		{
			name:       "usage error",
			args:       []string{"send"},
			wantCode:   exitUsage,
			wantStderr: "shoutrrr: invalid usage: no service URL given (use --url, a positional argument, or SHOUTRRR_URL)\nRun 'shoutrrr send --help' for usage.\n",
		},
		{
			name:       "unknown command",
			args:       []string{"bogus"},
			wantCode:   exitUsage,
			wantStderr: "Run 'shoutrrr --help' for usage.\n",
		},
		{
			name:       "unknown help topic",
			args:       []string{"help", "sned"},
			wantCode:   exitUsage,
			wantStderr: "(did you mean send?)\nRun 'shoutrrr --help' for usage.\n",
		},
		{
			name:       "completion with an extra argument",
			args:       []string{"completion", "zsh", "extra"},
			wantCode:   exitUsage,
			wantStderr: "Run 'shoutrrr completion zsh --help' for usage.\n",
		},
		{
			name:       "invalid URL",
			args:       []string{"verify", "nope://x"},
			wantCode:   exitConfig,
			wantStderr: "shoutrrr: invalid service URL: unknown service: \"nope\"\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr bytes.Buffer

			code := execute(t.Context(), strings.NewReader("from stdin"), &stdout, &stderr, tc.args,
				func(key string) (string, bool) {
					value, ok := tc.env[key]

					return value, ok
				})

			assert.Equal(t, tc.wantCode, code)
			assert.Contains(t, stdout.String(), tc.wantStdout)

			if tc.wantCode == exitOK {
				assert.Equal(t, tc.wantStderr, stderr.String())
			} else {
				assert.Contains(t, stderr.String(), tc.wantStderr)
			}
		})
	}
}

// TestCodeFor verifies the exit code for each kind of error, wrapped as commands
// return them.
func TestCodeFor(t *testing.T) {
	t.Parallel()

	tests := []struct {
		err  error
		want int
	}{
		{err: options.ErrUsage, want: exitUsage},
		{err: options.ErrConfig, want: exitConfig},
		{err: options.ErrSend, want: exitUnavailable},
		{err: options.ErrGenerate, want: exitUnavailable},
		{err: context.Canceled, want: exitInterrupted},
		{err: errUnexpected, want: exitSoftware},
	}

	for _, tc := range tests {
		t.Run(tc.err.Error(), func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, codeFor(fmt.Errorf("context: %w", tc.err)))
		})
	}
}

package options

import (
	"errors"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// errCheck is the error the wrapped argument check returns.
var errCheck = errors.New("check failed")

// newFlags returns a flag set with a url array flag, a message flag, and a
// show-sensitive flag, as the send and verify commands define them.
func newFlags() *pflag.FlagSet {
	flags := pflag.NewFlagSet("test", pflag.ContinueOnError)
	flags.StringArray("url", nil, "")
	flags.String("message", "", "")
	flags.Bool("show-sensitive", false, "")
	flags.Bool(helpFlag, false, "")

	return flags
}

// lookupFrom returns a [LookupEnv] that reads from a map.
func lookupFrom(env map[string]string) LookupEnv {
	return func(key string) (string, bool) {
		value, ok := env[key]

		return value, ok
	}
}

// TestApplyArgs verifies that arguments fill the named flags in order while
// skipping flags already set. It also checks that the arguments
// left over are returned.
func TestApplyArgs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		set         map[string]string
		args        []string
		wantURL     []string
		wantMessage string
		wantRest    []string
	}{
		{name: "no arguments", wantRest: nil},
		{name: "url only", args: []string{"logger://"}, wantURL: []string{"logger://"}, wantRest: []string{}},
		{
			name:        "url and message",
			args:        []string{"logger://", "hello"},
			wantURL:     []string{"logger://"},
			wantMessage: "hello",
			wantRest:    []string{},
		},
		{
			name:        "an argument skips a flag set on the command line",
			set:         map[string]string{"url": "logger://flag"},
			args:        []string{"hello"},
			wantURL:     []string{"logger://flag"},
			wantMessage: "hello",
			wantRest:    []string{},
		},
		{
			name:        "arguments left over",
			args:        []string{"logger://", "hello", "extra"},
			wantURL:     []string{"logger://"},
			wantMessage: "hello",
			wantRest:    []string{"extra"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			flags := newFlags()
			for name, value := range tc.set {
				require.NoError(t, flags.Set(name, value))
			}

			rest, err := ApplyArgs(flags, tc.args, "url", "message")
			require.NoError(t, err)

			urls, err := flags.GetStringArray("url")
			require.NoError(t, err)

			if tc.wantURL == nil {
				assert.Empty(t, urls)
			} else {
				assert.Equal(t, tc.wantURL, urls)
			}

			message, err := flags.GetString("message")
			require.NoError(t, err)
			assert.Equal(t, tc.wantMessage, message)
			assert.Equal(t, tc.wantRest, rest)
		})
	}
}

// TestApplyArgsRejectedValue verifies that a value its flag rejects is a usage
// error naming the flag.
func TestApplyArgsRejectedValue(t *testing.T) {
	t.Parallel()

	_, err := ApplyArgs(newFlags(), []string{"maybe"}, "show-sensitive")
	require.ErrorIs(t, err, ErrUsage)
	require.ErrorContains(t, err, "--show-sensitive")
}

// TestApplyEnv verifies the rules for environment variables:
//   - Only flags still unset are filled.
//   - An empty variable counts as unset.
//   - A flag taking several values takes one.
//   - The help flag is never read.
func TestApplyEnv(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name              string
		env               map[string]string
		set               map[string]string
		wantURL           []string
		wantMessage       string
		wantShowSensitive bool
	}{
		{
			name:              "variables fill unset flags",
			env:               map[string]string{"SHOUTRRR_URL": "logger://a,logger://b", "SHOUTRRR_MESSAGE": "hi", "SHOUTRRR_SHOW_SENSITIVE": "true"},
			wantURL:           []string{"logger://a,logger://b"},
			wantMessage:       "hi",
			wantShowSensitive: true,
		},
		{
			name:        "a flag set on the command line keeps its value",
			env:         map[string]string{"SHOUTRRR_MESSAGE": "from env"},
			set:         map[string]string{"message": "from flag"},
			wantMessage: "from flag",
		},
		{
			name: "an empty variable counts as unset",
			env:  map[string]string{"SHOUTRRR_MESSAGE": ""},
		},
		{
			name: "the help flag is not read",
			env:  map[string]string{"SHOUTRRR_HELP": "true"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			flags := newFlags()
			for name, value := range tc.set {
				require.NoError(t, flags.Set(name, value))
			}

			require.NoError(t, ApplyEnv(flags, lookupFrom(tc.env)))

			urls, err := flags.GetStringArray("url")
			require.NoError(t, err)

			if tc.wantURL == nil {
				assert.Empty(t, urls)
			} else {
				assert.Equal(t, tc.wantURL, urls)
			}

			message, err := flags.GetString("message")
			require.NoError(t, err)
			assert.Equal(t, tc.wantMessage, message)

			showSensitive, err := flags.GetBool("show-sensitive")
			require.NoError(t, err)
			assert.Equal(t, tc.wantShowSensitive, showSensitive)

			help, err := flags.GetBool(helpFlag)
			require.NoError(t, err)
			assert.False(t, help)
		})
	}
}

// TestApplyEnvRejectedValue verifies that a value its flag rejects is a usage
// error naming the variable.
func TestApplyEnvRejectedValue(t *testing.T) {
	t.Parallel()

	err := ApplyEnv(newFlags(), lookupFrom(map[string]string{"SHOUTRRR_SHOW_SENSITIVE": "maybe"}))
	require.ErrorIs(t, err, ErrUsage)
	require.ErrorContains(t, err, "SHOUTRRR_SHOW_SENSITIVE")
}

// TestEnvName verifies the variable names for single and multi-word flags.
func TestEnvName(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "SHOUTRRR_URL", EnvName("url"))
	assert.Equal(t, "SHOUTRRR_SHOW_SENSITIVE", EnvName("show-sensitive"))
}

// TestUsage verifies that an error is wrapped in ErrUsage with its own error
// kept. A nil error stays nil.
func TestUsage(t *testing.T) {
	t.Parallel()

	require.NoError(t, Usage(nil))

	err := Usage(errCheck)
	require.ErrorIs(t, err, ErrUsage)
	require.ErrorIs(t, err, errCheck)
}

// TestArgs verifies that a failing argument check becomes a usage error and a
// passing one passes.
func TestArgs(t *testing.T) {
	t.Parallel()

	failing := Args(func(*cobra.Command, []string) error { return errCheck })
	require.ErrorIs(t, failing(&cobra.Command{}, nil), ErrUsage)

	passing := Args(cobra.NoArgs)
	require.NoError(t, passing(&cobra.Command{}, nil))
}

// TestApplyAllArgs verifies that an argument with no flag left to fill is a usage
// error.
func TestApplyAllArgs(t *testing.T) {
	t.Parallel()

	require.NoError(t, ApplyAllArgs(newFlags(), []string{"logger://", "hello"}, "url", "message"))

	err := ApplyAllArgs(newFlags(), []string{"logger://", "hello", "extra"}, "url", "message")
	require.ErrorIs(t, err, ErrUsage)
	require.ErrorContains(t, err, `"extra" has no flag left to fill`)
}

// TestUnsetFlags verifies that the named flags still unset are returned in the
// order given, which is the order positional arguments fill them.
func TestUnsetFlags(t *testing.T) {
	t.Parallel()

	flags := newFlags()
	assert.Equal(t, []string{"url", "message"}, UnsetFlags(flags, "url", "message"))

	require.NoError(t, flags.Set("url", "logger://"))
	assert.Equal(t, []string{"message"}, UnsetFlags(flags, "url", "message"))

	require.NoError(t, flags.Set("message", "hello"))
	assert.Empty(t, UnsetFlags(flags, "url", "message"))
}

// TestRequired verifies that a set flag passes and a missing one is a usage error
// naming every way to set it.
func TestRequired(t *testing.T) {
	t.Parallel()

	flags := newFlags()
	require.NoError(t, flags.Set("message", "hi"))
	require.NoError(t, Required(flags, "message", "message"))

	err := Required(flags, "url", "service URL")
	require.ErrorIs(t, err, ErrUsage)
	require.EqualError(t, err,
		"invalid usage: no service URL given (use --url, a positional argument, or SHOUTRRR_URL)")
}

// TestUnknownService verifies the usage errors for a missing and an unknown
// service, which list the services.
func TestUnknownService(t *testing.T) {
	t.Parallel()

	missing := UnknownService("")
	require.ErrorIs(t, missing, ErrUsage)
	require.ErrorContains(t, missing, "no service given (available: bark, discord,")

	unknown := UnknownService("nope")
	require.ErrorIs(t, unknown, ErrUsage)
	require.ErrorContains(t, unknown, `unknown service "nope" (available: bark, discord,`)
}

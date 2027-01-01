package generate

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/cmd/shoutrrr/internal/cmd/options"
	"github.com/nicholas-fedor/shoutrrr/pkg/router"
)

// result holds what a run of the command wrote and returned.
type result struct {
	// stdout is what the command wrote to stdout.
	stdout string
	// stderr is what the command wrote to stderr.
	stderr string
	// err is the error the command returned.
	err error
}

// discordProps are properties that answer every required Discord setting.
var discordProps = []string{"-p", "token=SECRETtoken", "-p", "webhookid=123456789"}

// execute runs the generate command with the arguments and environment, and with
// empty stdin.
func execute(t *testing.T, args []string, env map[string]string) result {
	t.Helper()

	command := NewCommand(func(key string) (string, bool) {
		value, ok := env[key]

		return value, ok
	})

	var stdout, stderr bytes.Buffer

	// Cobra reads the process's own arguments when given nil, so the command
	// always gets a list.
	command.SetArgs(append([]string{}, args...))
	command.SetIn(strings.NewReader(""))
	command.SetOut(&stdout)
	command.SetErr(&stderr)
	command.SilenceErrors = true
	command.SilenceUsage = true

	err := command.ExecuteContext(t.Context())

	return result{stdout: stdout.String(), stderr: stderr.String(), err: err}
}

// TestGeneratePrintsURL verifies that the URL alone goes to stdout with its
// secrets masked unless asked for. Progress and prompts go to stderr.
func TestGeneratePrintsURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		env  map[string]string
		want string
	}{
		{name: "masked", args: append([]string{"discord"}, discordProps...), want: "discord://REDACTED@123456789\n"},
		{
			name: "shown",
			args: append([]string{"discord", "-x"}, discordProps...),
			want: "discord://SECRETtoken@123456789\n",
		},
		{
			name: "service from a flag",
			args: append([]string{"--service", "discord", "-x"}, discordProps...),
			want: "discord://SECRETtoken@123456789\n",
		},
		{
			name: "service and show sensitive from the environment",
			env:  map[string]string{"SHOUTRRR_SERVICE": "discord", "SHOUTRRR_SHOW_SENSITIVE": "true"},
			args: discordProps,
			want: "discord://SECRETtoken@123456789\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := execute(t, tc.args, tc.env)
			require.NoError(t, got.err)
			assert.Equal(t, tc.want, got.stdout)
			assert.Contains(t, got.stderr, "Generating a URL for discord with the basic generator\n")
		})
	}
}

// TestGenerateKeepsScheme verifies that the URL has the scheme the user chose for
// a service whose schemes differ in how they use TLS. The URL has no port,
// because the service finds the server without one.
func TestGenerateKeepsScheme(t *testing.T) {
	t.Parallel()

	for _, scheme := range []string{"xmpp", "xmpps"} {
		t.Run(scheme, func(t *testing.T) {
			t.Parallel()

			got := execute(t, []string{
				scheme, "-x", "-p", "host=xmpp.example.com", "-p", "user=alice",
				"-p", "password=secret", "-p", "to=bob@example.com",
			}, nil)
			require.NoError(t, got.err)
			assert.Equal(t, scheme+"://alice:secret@xmpp.example.com?to=bob%40example.com\n", got.stdout)
		})
	}
}

// TestGenerateUsage verifies the usage errors, which list the choices.
func TestGenerateUsage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{name: "no service", wantErr: "no service given (available: bark, discord,"},
		{name: "unknown service", args: []string{"nope"}, wantErr: `unknown service "nope" (available: bark,`},
		{name: "unknown generator", args: []string{"discord", "nope"}, wantErr: `unknown generator "nope" (available: basic, oauth2, telegram)`},
		{name: "property without a value", args: []string{"discord", "-p", "token"}, wantErr: `property "token" is not key=value`},
		{name: "property without a key", args: []string{"discord", "-p", "=x"}, wantErr: `property "=x" is not key=value`},
		{name: "property given twice", args: []string{"discord", "-p", "a=1", "-p", "a=2"}, wantErr: `property "a" is given more than once`},
		{name: "property naming no field", args: []string{"discord", "-p", "nope=1"}, wantErr: `not a valid config key: "nope"`},
		{name: "properties naming one field", args: []string{"discord", "-p", "token=1", "-p", "Token=2"}, wantErr: "config setting given under more than one key"},
		{name: "property oauth2 does not read", args: []string{"smtp", "oauth2", "-p", "nope=1"}, wantErr: `not a valid config key: "nope" (available: provider)`},
		{name: "property telegram does not read", args: []string{"telegram", "-p", "nope=1"}, wantErr: `not a valid config key: "nope" (available: apiurl, skiptlsverify, token)`},
		{name: "provider oauth2 does not know", args: []string{"smtp", "oauth2", "-p", "provider=gmial"}, wantErr: `provider "gmial" (available: gmail)`},
		{name: "telegram API URL that is not http", args: []string{"telegram", "-p", "apiurl=ftp://example.com"}, wantErr: "invalid telegram API URL"},
		{name: "gmail without a credentials file", args: []string{"smtp", "oauth2", "-p", "provider=gmail"}, wantErr: "the gmail provider needs a credentials file argument"},
		{name: "oauth2 with two files", args: []string{"smtp", "oauth2", "a.json", "b.json"}, wantErr: "invalid generator arguments: 2 given, at most 1 read"},
		{name: "argument basic does not read", args: []string{"discord", "basic", "extra"}, wantErr: "invalid generator arguments: 1 given, none read"},
		{name: "argument telegram does not read", args: []string{"telegram", "telegram", "extra"}, wantErr: "invalid generator arguments: 1 given, none read"},
		{name: "oauth2 for another service", args: []string{"discord", "oauth2"}, wantErr: "service not supported by the generator: it configures smtp only"},
		{name: "telegram for another service", args: []string{"discord", "telegram"}, wantErr: "service not supported by the generator: it configures telegram only"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := execute(t, tc.args, nil)
			require.ErrorIs(t, got.err, options.ErrUsage)
			require.ErrorContains(t, got.err, tc.wantErr)
			assert.Empty(t, got.stdout)
		})
	}
}

// TestGenerateFails verifies that a generator failure is ErrGenerate. A canceled
// context ends a generator still waiting for answers with the context's error.
func TestGenerateFails(t *testing.T) {
	t.Parallel()

	got := execute(t, []string{"discord", "-p", "webhookid=abc"}, nil)
	require.ErrorIs(t, got.err, options.ErrGenerate)
	assert.Empty(t, got.stdout)

	// The generator waits on stdin that never answers, so only the context can
	// end the command.
	stdin, writer := io.Pipe()

	t.Cleanup(func() { _ = writer.Close() })

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := run(ctx, streams{stdin: stdin, stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}},
		&settings{service: "discord", generator: "", properties: nil, showSensitive: false}, nil)
	require.ErrorIs(t, err, context.Canceled)
}

// TestGenerateRejectedURL verifies that a URL the service rejects is an error
// that gives the reason. Nothing is printed to stdout, and the error holds no
// secret. Only the service knows the rule each URL breaks.
func TestGenerateRejectedURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{
			name:    "value out of range",
			args:    []string{"pushover", "-x", "-p", "token=SECRET", "-p", "user=USER", "-p", "priority=9"},
			wantErr: "pushover: priority must be from -2 to 2: 9",
		},
		{
			name: "settings that exclude each other",
			args: []string{
				"xmpps", "-p", "host=xmpp.example.com", "-p", "user=alice",
				"-p", "password=SECRET", "-p", "to=bob@example.com", "-p", "disabletls=yes",
			},
			wantErr: "xmpps: disabletls is not allowed with xmpps://",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := execute(t, tc.args, nil)
			require.ErrorIs(t, got.err, options.ErrConfig)
			require.ErrorContains(t, got.err, tc.wantErr)
			assert.NotContains(t, got.err.Error(), "SECRET")
			assert.Empty(t, got.stdout)
		})
	}
}

// TestChooseGenerator verifies that a service's own generator is used unless the
// user names one. A service without its own uses the basic generator.
func TestChooseGenerator(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		service   string
		generator string
		want      string
	}{
		{name: "service with its own generator", service: "telegram", want: "telegram"},
		{name: "named generator over the service's own", service: "telegram", generator: "basic", want: "basic"},
		{name: "service without its own generator", service: "discord", want: "basic"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			std := streams{stdin: strings.NewReader(""), stdout: &bytes.Buffer{}, stderr: &bytes.Buffer{}}
			opts := &settings{service: tc.service, generator: tc.generator, properties: nil, showSensitive: false}

			name, generator, err := chooseGenerator(std, opts)
			require.NoError(t, err)
			assert.NotNil(t, generator)
			assert.Equal(t, tc.want, name)
		})
	}
}

// TestGenerateArgsGoToGenerator verifies that the arguments after the service and
// generator are left for the generator, here the OAuth2 generator's settings file.
func TestGenerateArgsGoToGenerator(t *testing.T) {
	t.Parallel()

	got := execute(t, []string{"smtp", "oauth2", "missing-credentials.json"}, nil)
	require.ErrorIs(t, got.err, options.ErrGenerate)
	require.ErrorContains(t, got.err, "missing-credentials.json")
}

// TestCompletion verifies that completion offers the next value a positional
// argument fills. That is a service, then a generator that supports it, then
// files while the generator reads more arguments. A flag already set takes its
// value's place, so completion moves on to the next one.
func TestCompletion(t *testing.T) {
	t.Parallel()

	services := router.SupportedSchemas()

	tests := []struct {
		// name describes the case.
		name string
		// flags are the flags set before completing, by name.
		flags map[string]string
		// args are the positional arguments already given.
		args []string
		// want is the expected completion.
		want []cobra.Completion
		// files reports whether the shell offers file names.
		files bool
	}{
		{name: "first argument", want: services},
		{name: "generators for smtp", args: []string{"smtp"}, want: []cobra.Completion{"basic", "oauth2"}},
		{name: "generators for telegram", args: []string{"telegram"}, want: []cobra.Completion{"basic", "telegram"}},
		{name: "generators for discord", args: []string{"discord"}, want: []cobra.Completion{"basic"}},
		{name: "generators for an unknown service", args: []string{"nope"}, want: []cobra.Completion{"basic", "oauth2", "telegram"}},
		{name: "oauth2 settings file", args: []string{"smtp", "oauth2"}, files: true},
		{name: "after the oauth2 settings file", args: []string{"smtp", "oauth2", "a.json"}},
		{name: "after a generator without arguments", args: []string{"discord", "basic"}},
		{name: "after an unknown generator", args: []string{"discord", "nope"}},
		{name: "after a generator for another service", args: []string{"discord", "oauth2"}},
		{name: "service flag", flags: map[string]string{flagService: "smtp"}, want: []cobra.Completion{"basic", "oauth2"}},
		{name: "generator flag", flags: map[string]string{flagGenerator: "basic"}, want: services},
		{name: "both flags", flags: map[string]string{flagService: "smtp", flagGenerator: "oauth2"}, files: true},
		{name: "both flags and the settings file", flags: map[string]string{flagService: "smtp", flagGenerator: "oauth2"}, args: []string{"a.json"}},
		{name: "service flag and generator argument", flags: map[string]string{flagService: "smtp"}, args: []string{"oauth2"}, files: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			command := NewCommand(func(string) (string, bool) { return "", false })
			for name, value := range tc.flags {
				require.NoError(t, command.Flags().Set(name, value))
			}

			got, directive := command.ValidArgsFunction(command, tc.args, "")
			assert.Equal(t, tc.want, got)

			wantDirective := cobra.ShellCompDirectiveNoFileComp
			if tc.files {
				wantDirective = cobra.ShellCompDirectiveDefault
			}

			assert.Equal(t, wantDirective, directive)
		})
	}
}

// TestFlagCompletion verifies that the service and generator flags complete the
// same values as the arguments that fill them, without file names. Without a
// service, every generator is offered.
func TestFlagCompletion(t *testing.T) {
	t.Parallel()

	command := NewCommand(func(string) (string, bool) { return "", false })

	for name, want := range map[string][]cobra.Completion{
		flagService:   router.SupportedSchemas(),
		flagGenerator: {"basic", "oauth2", "telegram"},
	} {
		complete, found := command.GetFlagCompletionFunc(name)
		require.True(t, found, name)

		got, directive := complete(command, nil, "")
		assert.Equal(t, want, got, name)
		assert.Equal(t, cobra.ShellCompDirectiveNoFileComp, directive, name)
	}

	// The service given as an argument limits the generators offered.
	complete, found := command.GetFlagCompletionFunc(flagGenerator)
	require.True(t, found)

	got, _ := complete(command, []string{"smtp"}, "")
	assert.Equal(t, []cobra.Completion{"basic", "oauth2"}, got)
}

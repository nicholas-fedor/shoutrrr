package generators

import (
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/generators/basic"
	"github.com/nicholas-fedor/shoutrrr/pkg/generators/xoauth2"
	"github.com/nicholas-fedor/shoutrrr/pkg/router"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/chat/telegram"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// supportedSchemes are the schemes each listed generator supports, so the
// generator tests can give each one a service it accepts. A generator missing
// here fails the tests.
var supportedSchemes = map[string][]string{
	"basic":    router.SupportedSchemas(),
	"oauth2":   {"smtp"},
	"telegram": {"telegram"},
}

// TestWithInput tests the WithInput option function to ensure it properly
// sets the input reader in generatorConfig.
func TestWithInput(t *testing.T) {
	t.Parallel()

	type args struct {
		reader io.Reader
	}

	tests := []struct {
		name   string
		args   args
		verify func(t *testing.T, config *generatorConfig)
	}{
		{
			name: "sets input reader correctly",
			args: args{
				reader: strings.NewReader("test input"),
			},
			verify: func(t *testing.T, config *generatorConfig) {
				t.Helper()
				assert.NotNil(t, config.input, "input should be set")

				// Verify the reader works by reading from it
				buf := make([]byte, 10)
				n, err := config.input.Read(buf)
				require.NoError(t, err, "should be able to read from input")
				assert.Equal(t, 10, n, "should read all bytes")
				assert.Equal(t, "test input", string(buf), "content should match")
			},
		},
		{
			name: "sets nil reader",
			args: args{
				reader: nil,
			},
			verify: func(t *testing.T, config *generatorConfig) {
				t.Helper()
				assert.Nil(t, config.input, "input should be nil")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Create a config and apply the option
			config := &generatorConfig{}
			option := WithInput(tt.args.reader)
			option(config)

			// Verify the config
			tt.verify(t, config)
		})
	}
}

// TestListGenerators verifies that every generator is listed, sorted by name,
// so messages that list them read the same on every run.
func TestListGenerators(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{"basic", "oauth2", "telegram"}, ListGenerators())
}

// TestGeneratorsRejectInvalidInput verifies that every listed generator rejects
// a property it does not read and more arguments than it reads before it asks
// anything, which the generate command reports as a usage error. No generator
// reads four arguments.
func TestGeneratorsRejectInvalidInput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		wantErr error
		props   map[string]string
		name    string
		args    []string
	}{
		{name: "unknown property", props: map[string]string{"no-such-prop": "x"}, wantErr: types.ErrInvalidProp},
		{name: "extra arguments", args: []string{"a", "b", "c", "d"}, wantErr: types.ErrInvalidArgs},
	}

	for _, name := range ListGenerators() {
		for _, tt := range tests {
			t.Run(name+"/"+tt.name, func(t *testing.T) {
				t.Parallel()

				schemes := supportedSchemes[name]
				require.NotEmpty(t, schemes, "no supported service listed for %s", name)

				service, err := (&router.ServiceRouter{}).NewService(schemes[0])
				require.NoError(t, err)

				var output strings.Builder

				generator, err := NewGenerator(name, WithInput(strings.NewReader("")), WithOutput(&output))
				require.NoError(t, err)

				_, err = generator.Generate(service, tt.props, tt.args)
				require.ErrorIs(t, err, tt.wantErr)
				assert.Empty(t, output.String(), "nothing is asked before the input is checked")
			})
		}
	}
}

// TestGeneratorsSupportedServices verifies which services each listed generator
// supports. The generator rejects every other service and a nil one with
// [types.ErrUnsupportedService] before it asks anything. The generate command
// reports that error as a usage error.
func TestGeneratorsSupportedServices(t *testing.T) {
	t.Parallel()

	for name, newGenerator := range generatorMap {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var output strings.Builder

			generator := newGenerator(generatorConfig{input: strings.NewReader(""), output: &output})

			var supported []string

			for _, scheme := range router.SupportedSchemas() {
				service, err := (&router.ServiceRouter{}).NewService(scheme)
				require.NoError(t, err)

				if generator.Supports(service) {
					supported = append(supported, scheme)

					continue
				}

				_, err = generator.Generate(service, nil, nil)
				require.ErrorIs(t, err, types.ErrUnsupportedService, scheme)
			}

			assert.Equal(t, supportedSchemes[name], supported)

			assert.False(t, generator.Supports(nil))

			_, err := generator.Generate(nil, nil, nil)
			require.ErrorIs(t, err, types.ErrUnsupportedService)

			assert.Empty(t, output.String(), "nothing is asked for a service the generator rejects")
		})
	}
}

// TestNewGeneratorStreams verifies that each generator reads from the reader
// WithInput gives and writes to the writer WithOutput gives.
func TestNewGeneratorStreams(t *testing.T) {
	t.Parallel()

	input := strings.NewReader("answers")
	output := &strings.Builder{}

	tests := []struct {
		name    string
		streams func(t *testing.T, generator types.Generator) (io.Reader, io.Writer)
	}{
		{
			name: "basic",
			streams: func(t *testing.T, generator types.Generator) (io.Reader, io.Writer) {
				t.Helper()

				typed, ok := generator.(*basic.Generator)
				require.True(t, ok)

				return typed.Input, typed.Output
			},
		},
		{
			name: "oauth2",
			streams: func(t *testing.T, generator types.Generator) (io.Reader, io.Writer) {
				t.Helper()

				typed, ok := generator.(*xoauth2.Generator)
				require.True(t, ok)

				return typed.Input, typed.Output
			},
		},
		{
			name: "telegram",
			streams: func(t *testing.T, generator types.Generator) (io.Reader, io.Writer) {
				t.Helper()

				typed, ok := generator.(*telegram.Generator)
				require.True(t, ok)

				return typed.Reader, typed.Writer
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			generator, err := NewGenerator(tc.name, WithInput(input), WithOutput(output))
			require.NoError(t, err)

			reader, writer := tc.streams(t, generator)
			assert.Same(t, input, reader)
			assert.Same(t, output, writer)
		})
	}
}

// TestNewGenerator tests the NewGenerator function with various scenarios
// including success cases and error cases.
func TestNewGenerator(t *testing.T) {
	t.Parallel()

	type args struct {
		identifier string
		opts       []GeneratorOption
	}

	tests := []struct {
		name           string
		args           args
		wantErr        bool
		wantErrIs      error
		verifyType     func(t *testing.T, g types.Generator)
		verifyInputSet bool
	}{
		{
			name: "successful creation of basic generator without options",
			args: args{
				identifier: "basic",
				opts:       nil,
			},
			wantErr: false,
			verifyType: func(t *testing.T, g types.Generator) {
				t.Helper()

				bg, ok := g.(*basic.Generator)
				require.True(t, ok, "generator should be *basic.Generator")
				assert.Nil(t, bg.Input, "Input should be nil when no WithInput option")
			},
		},
		{
			name: "successful creation of basic generator with WithInput option",
			args: args{
				identifier: "basic",
				opts: []GeneratorOption{
					WithInput(strings.NewReader("test data")),
				},
			},
			wantErr:        false,
			verifyInputSet: true,
			verifyType: func(t *testing.T, g types.Generator) {
				t.Helper()

				bg, ok := g.(*basic.Generator)
				require.True(t, ok, "generator should be *basic.Generator")
				assert.NotNil(t, bg.Input, "Input should be set")
			},
		},
		{
			name: "successful creation of oauth2 generator",
			args: args{
				identifier: "oauth2",
				opts:       nil,
			},
			wantErr: false,
			verifyType: func(t *testing.T, g types.Generator) {
				t.Helper()

				_, ok := g.(*xoauth2.Generator)
				assert.True(t, ok, "generator should be *xouath2.Generator")
			},
		},
		{
			name: "successful creation of telegram generator without options",
			args: args{
				identifier: "telegram",
				opts:       nil,
			},
			wantErr: false,
			verifyType: func(t *testing.T, g types.Generator) {
				t.Helper()

				tg, ok := g.(*telegram.Generator)
				require.True(t, ok, "generator should be *telegram.Generator")
				assert.Nil(t, tg.Reader, "Reader should be nil when no WithInput option")
			},
		},
		{
			name: "successful creation of telegram generator with WithInput option",
			args: args{
				identifier: "telegram",
				opts: []GeneratorOption{
					WithInput(strings.NewReader("telegram test")),
				},
			},
			wantErr: false,
			verifyType: func(t *testing.T, g types.Generator) {
				t.Helper()

				tg, ok := g.(*telegram.Generator)
				require.True(t, ok, "generator should be *telegram.Generator")
				assert.NotNil(t, tg.Reader, "Reader should be set")
			},
		},
		{
			name: "error on unknown generator",
			args: args{
				identifier: "unknown",
				opts:       nil,
			},
			wantErr:   true,
			wantErrIs: ErrUnknownGenerator,
			verifyType: func(t *testing.T, g types.Generator) {
				t.Helper()
				assert.Nil(t, g, "generator should be nil on error")
			},
		},
		{
			name: "error on empty identifier",
			args: args{
				identifier: "",
				opts:       nil,
			},
			wantErr:   true,
			wantErrIs: ErrUnknownGenerator,
			verifyType: func(t *testing.T, g types.Generator) {
				t.Helper()
				assert.Nil(t, g, "generator should be nil on error")
			},
		},
		{
			name: "case insensitive - uppercase BASIC",
			args: args{
				identifier: "BASIC",
				opts:       nil,
			},
			wantErr: false,
			verifyType: func(t *testing.T, g types.Generator) {
				t.Helper()

				_, ok := g.(*basic.Generator)
				assert.True(t, ok, "generator should be *basic.Generator (case insensitive)")
			},
		},
		{
			name: "case insensitive - mixed case Oauth2",
			args: args{
				identifier: "Oauth2",
				opts:       nil,
			},
			wantErr: false,
			verifyType: func(t *testing.T, g types.Generator) {
				t.Helper()

				_, ok := g.(*xoauth2.Generator)
				assert.True(t, ok, "generator should be *xouath2.Generator (case insensitive)")
			},
		},
		{
			name: "multiple options - only last WithInput wins",
			args: args{
				identifier: "basic",
				opts: []GeneratorOption{
					WithInput(strings.NewReader("first")),
					WithInput(strings.NewReader("second")),
				},
			},
			wantErr: false,
			verifyType: func(t *testing.T, g types.Generator) {
				t.Helper()

				bg, ok := g.(*basic.Generator)
				require.True(t, ok, "generator should be *basic.Generator")
				assert.NotNil(t, bg.Input, "Input should be set with the last option")

				// Note: We verify the Input is set but don't read from it,
				// as strings.Reader is single-use and would cause EOF error
				// if the generator already consumed it.
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := NewGenerator(tt.args.identifier, tt.args.opts...)

			if tt.wantErr {
				require.Error(t, err, "NewGenerator() should return an error")

				if tt.wantErrIs != nil {
					require.ErrorIs(t, err, tt.wantErrIs, "error should wrap %v", tt.wantErrIs)
				}
			} else {
				require.NoError(t, err, "NewGenerator() should not return an error")
				require.NotNil(t, got, "NewGenerator() should return a non-nil generator")

				// Verify it implements the types.Generator interface
				_ = got

				// Run type-specific verification
				if tt.verifyType != nil {
					tt.verifyType(t, got)
				}
			}

			// Run common verification
			if tt.verifyType != nil {
				tt.verifyType(t, got)
			}
		})
	}
}

// TestNewGenerator_VerifyInterface ensures all created generators implement
// the types.Generator interface properly.
func TestNewGenerator_VerifyInterface(t *testing.T) {
	t.Parallel()

	generators := []string{"basic", "oauth2", "telegram"}

	for _, gen := range generators {
		t.Run(gen, func(t *testing.T) {
			t.Parallel()

			g, err := NewGenerator(gen)
			require.NoError(t, err, "should create %s generator", gen)
			require.NotNil(t, g, "generator should not be nil")

			// Verify interface implementation
			assert.Implements(t, (*types.Generator)(nil), g, "generator should implement types.Generator")

			// Verify the Generate method exists and has correct signature
			// by checking it can be called (with nil args for this test)
			assert.NotPanics(t, func() {
				// We just verify the method exists, not the actual functionality
				_ = g.Generate
			}, "generator should have Generate method")
		})
	}
}

// TestErrUnknownGenerator checks that ErrUnknownGenerator is properly defined
// and can be used with errors.Is.
func TestErrUnknownGenerator(t *testing.T) {
	t.Parallel()

	// Verify the error is defined
	require.Error(t, ErrUnknownGenerator, "ErrUnknownGenerator should be defined")
	assert.Equal(t, "unknown generator", ErrUnknownGenerator.Error(), "error message should match")

	// Verify it works with errors.Is
	_, err := NewGenerator("nonexistent")
	require.Error(t, err)
	require.ErrorIs(t, err, ErrUnknownGenerator, "error should be ErrUnknownGenerator")
	assert.ErrorIs(t, err, ErrUnknownGenerator, "errors.Is should work")
}

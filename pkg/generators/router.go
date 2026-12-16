// Package generators provides a router for creating generator instances by identifier.
package generators

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/pkg/generators/basic"
	"github.com/nicholas-fedor/shoutrrr/pkg/generators/xoauth2"
	"github.com/nicholas-fedor/shoutrrr/pkg/services/chat/telegram"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// generatorConfig holds configuration options for generator creation.
type generatorConfig struct {
	// input is the reader the generator reads answers from, or nil for os.Stdin.
	input io.Reader
	// output is the writer the generator writes prompts to, or nil for os.Stdout.
	output io.Writer
}

// Generator is a listed generator. Beyond building a config, it reports which
// services it supports and how many arguments it reads.
type Generator interface {
	types.Generator
	// Supports reports whether the generator can build a config for the
	// service.
	//
	// Parameters:
	//   - service: the service to check.
	//
	// Returns:
	//   - bool: true when the generator can configure the service.
	Supports(service types.Service) bool
	// MaxArgs returns the most arguments the generator reads.
	//
	// Returns:
	//   - int: the most arguments.
	MaxArgs() int
}

// GeneratorOption configures how a generator is created.
type GeneratorOption func(*generatorConfig)

// ErrUnknownGenerator is returned when an unknown generator identifier is provided.
var ErrUnknownGenerator = errors.New("unknown generator")

// generatorMap is a registry that maps generator type names to their
// factory functions. It is used by NewGenerator to create instances of
// specific generator implementations based on the requested type.
var generatorMap = map[string]func(config generatorConfig) Generator{
	"basic": func(config generatorConfig) Generator {
		return &basic.Generator{
			Input:  config.input,
			Output: config.output,
		}
	},
	"oauth2": func(config generatorConfig) Generator {
		return &xoauth2.Generator{
			Input:  config.input,
			Output: config.output,
		}
	},
	"telegram": func(config generatorConfig) Generator {
		return &telegram.Generator{
			Reader: config.input,
			Writer: config.output,
		}
	},
}

// ListGenerators lists the names of all available generators.
//
// Returns:
//   - []string: the generator names, sorted.
func ListGenerators() []string {
	return slices.Sorted(maps.Keys(generatorMap))
}

// NewGenerator creates the generator with the given name.
//
// Parameters:
//   - identifier: the generator name, in any case, such as basic or oauth2.
//   - opts: options such as [WithInput] and [WithOutput].
//
// Returns:
//   - Generator: the generator.
//   - error: [ErrUnknownGenerator] for a name no generator has.
func NewGenerator(identifier string, opts ...GeneratorOption) (Generator, error) {
	config := generatorConfig{
		input:  nil,
		output: nil,
	}
	for _, opt := range opts {
		opt(&config)
	}

	generatorFactory, valid := generatorMap[strings.ToLower(identifier)]
	if !valid {
		return nil, fmt.Errorf("%w: %q", ErrUnknownGenerator, identifier)
	}

	return generatorFactory(config), nil
}

// WithInput sets the reader a generator reads its answers from, in place of
// os.Stdin.
//
// Parameters:
//   - reader: the answers.
//
// Returns:
//   - GeneratorOption: the option for [NewGenerator].
func WithInput(reader io.Reader) GeneratorOption {
	return func(c *generatorConfig) {
		c.input = reader
	}
}

// WithOutput sets the writer a generator writes its prompts and messages to, in
// place of os.Stdout.
//
// Parameters:
//   - writer: receives the prompts and messages.
//
// Returns:
//   - GeneratorOption: the option for [NewGenerator].
func WithOutput(writer io.Writer) GeneratorOption {
	return func(c *generatorConfig) {
		c.output = writer
	}
}

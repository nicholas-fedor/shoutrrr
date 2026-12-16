// Package basic provides a basic generator implementation for creating service configurations.
package basic

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/internal/prompt"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Generator is the Basic Generator implementation for creating service configurations.
type Generator struct {
	// Input is the reader the answers are read from. Nil reads os.Stdin.
	Input io.Reader
	// Output is the writer the prompts and messages go to. Nil writes to
	// os.Stdout.
	Output io.Writer
}

// Errors returned when a config is generated.
var (
	// ErrInvalidConfigField indicates a service without a Config field.
	ErrInvalidConfigField = errors.New("config field is invalid or nil")
	// ErrRequiredFieldMissing indicates a required field that got no value.
	ErrRequiredFieldMissing = errors.New("field is required and has no default value")
)

// Generate creates a service configuration by prompting the user for field values or using provided properties.
//
// A service with a config gets that config filled in. A service built without
// one, as the router's NewService builds it, gets a new zero config from
// [format.GetServiceConfig], which the service does not keep.
//
// Each field is asked for in turn. A prop answers its field, and an invalid
// prop or answer is reported and asked again. An empty answer takes the
// field's default. When the input ends, an optional field takes its default.
//
// Parameters:
//   - service: the service to generate a config for.
//   - props: field values used instead of prompting, each under one of the
//     field's URL keys or its name, in any case.
//   - args: none are read.
//
// Returns:
//   - types.ServiceConfig: the generated config.
//   - error: an error wrapping [types.ErrUnsupportedService] and
//     [ErrInvalidConfigField] for a service without a Config field.
//     Before any question, an error wrapping [types.ErrInvalidArgs] for any
//     argument, or one wrapping [types.ErrInvalidProp] and either
//     [format.ErrInvalidConfigKey] for a prop that names no field or
//     [format.ErrConflictingKeys] for two props that name one field.
//     When the input ends before a required field has a value, or after a
//     rejected prop or answer, it wraps [prompt.ErrInputClosed] and why the
//     field has no value, such as [ErrRequiredFieldMissing]. When reading
//     fails, it wraps the read error.
func (g *Generator) Generate(
	service types.Service,
	props map[string]string,
	args []string,
) (types.ServiceConfig, error) {
	if err := prompt.KnownArgs(args, g.MaxArgs()); err != nil {
		return nil, err
	}

	// format.GetServiceConfig panics for a service without a Config field, so
	// the field is checked first.
	if !g.Supports(service) {
		return nil, fmt.Errorf("%w: %w", types.ErrUnsupportedService, ErrInvalidConfigField)
	}

	config := format.GetServiceConfig(service)
	items := format.GetConfigFormat(config).Items

	propKeys, err := propKeysByField(items, props)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", types.ErrInvalidProp, err)
	}

	dialog := prompt.NewDialog(g.Input, g.Output, props)
	fields := reflect.Indirect(reflect.ValueOf(config))

	for _, item := range items {
		field := item.Field()
		if err := askField(dialog, fields, field, propKeys[field.Name]); err != nil {
			return nil, err
		}
	}

	return config, nil
}

// MaxArgs returns the most arguments [Generator.Generate] reads, which is none.
//
// Returns:
//   - int: the most arguments.
func (g *Generator) MaxArgs() int {
	return 0
}

// Supports reports whether the generator can build a config for the service,
// which it can for any service with a Config field.
//
// Parameters:
//   - service: the service to check.
//
// Returns:
//   - bool: true for a service with a Config field.
func (g *Generator) Supports(service types.Service) bool {
	value := reflect.Indirect(reflect.ValueOf(service))

	return value.Kind() == reflect.Struct && value.FieldByName("Config").IsValid()
}

// askField asks for a field's value and sets it.
//
// Parameters:
//   - dialog: the dialog that asks the question.
//   - config: the config struct value to set.
//   - field: the field to ask for.
//   - propKey: the key of the prop that answers the field, or empty for none.
//
// Returns:
//   - error: an error naming the field when the input stops before it has a
//     value, or nil.
func askField(dialog *prompt.Dialog, config reflect.Value, field *format.FieldInfo, propKey string) error {
	// rejection holds why the last prop or answer was rejected, if one was.
	var rejection error

	_, err := dialog.QueryString(fieldPrompt(field), func(answer string) error {
		rejection = setField(config, field, answer)

		return rejection
	}, propKey)
	if err == nil {
		return nil
	}

	if !errors.Is(err, prompt.ErrInputClosed) {
		return fmt.Errorf("%s: %w", field.Name, err)
	}

	// Input that ends after a rejected prop or answer fails the field with
	// that rejection. Input that ends otherwise counts as an empty answer.
	if rejection == nil {
		rejection = setField(config, field, "")
	}

	if rejection != nil {
		return fmt.Errorf("%s: %w: %w", field.Name, rejection, err)
	}

	return nil
}

// fieldPrompt returns the question for a field.
//
// Parameters:
//   - field: the field to ask for.
//
// Returns:
//   - string: the field's name, with its default in brackets when it has one,
//     followed by a colon.
func fieldPrompt(field *format.FieldInfo) string {
	name := format.ColorizeProp(field.Name)
	if field.DefaultValue != "" {
		return fmt.Sprintf("%s[%s]:", name, field.DefaultValue)
	}

	return name + ":"
}

// propKeysByField finds the field each prop names.
//
// A prop names a field by one of the field's keys or deprecated keys, or by
// the field's name in lower case. The name is the only way to name a field
// without keys, such as one read from a URL part. A key takes precedence over
// another field's name.
//
// Parameters:
//   - items: the config's fields, as [format.GetConfigFormat] lists them.
//   - props: the props by key.
//
// Returns:
//   - map[string]string: the key of the prop that names each field, by field
//     name.
//   - error: an error wrapping [format.ErrInvalidConfigKey] for a prop that
//     names no field, or [format.ErrConflictingKeys] for two props that name
//     one field.
func propKeysByField(items []format.Node, props map[string]string) (map[string]string, error) {
	propKeys := make(map[string]string, len(props))

	// The keys are sorted, so the error names the same props on every run.
	for _, key := range slices.Sorted(maps.Keys(props)) {
		// Keys are matched in lower case, as a URL's keys are read.
		lower := strings.ToLower(key)

		index := slices.IndexFunc(items, func(item format.Node) bool {
			field := item.Field()

			return slices.Contains(field.Keys, lower) || slices.Contains(field.DeprecatedKeys, lower)
		})
		if index < 0 {
			index = slices.IndexFunc(items, func(item format.Node) bool {
				// Lower case, not strings.EqualFold, which would read ſ in the
				// key as s.
				return strings.ToLower(item.Field().Name) == lower
			})
		}

		if index < 0 {
			return nil, fmt.Errorf("%w: %q", format.ErrInvalidConfigKey, key)
		}

		name := items[index].Field().Name
		if other, found := propKeys[name]; found {
			return nil, fmt.Errorf("%w: %q and %q", format.ErrConflictingKeys, other, key)
		}

		propKeys[name] = key
	}

	return propKeys, nil
}

// setField sets a field from an answer.
//
// An empty answer takes the field's default, or leaves an optional field
// without one unset.
//
// Parameters:
//   - config: the config struct value to set.
//   - field: the field to set.
//   - answer: the answer, or empty.
//
// Returns:
//   - error: [ErrRequiredFieldMissing] for an empty answer to a required
//     field, the value's parse error, or nil.
func setField(config reflect.Value, field *format.FieldInfo, answer string) error {
	answer = cmp.Or(answer, field.DefaultValue)
	if answer == "" {
		if field.Required {
			return ErrRequiredFieldMissing
		}

		return nil
	}

	_, err := format.SetConfigField(config, field, answer)

	return err
}

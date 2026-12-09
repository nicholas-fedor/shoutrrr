// Package basic provides a basic generator implementation for creating service configurations.
package basic

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"reflect"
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
// Each field is asked for in turn. A prop under the field's lowercased name
// answers it, and an invalid prop or answer is reported and asked again. An
// empty answer takes the field's default. When the input ends, an optional
// field takes its default.
//
// Parameters:
//   - service: the service to generate a config for.
//   - props: field values by lowercased field name, used instead of prompting.
//
// Returns:
//   - types.ServiceConfig: the generated config.
//   - error: [ErrInvalidConfigField] for a service without a Config field.
//     When the input ends before a required field has a value, or after a
//     rejected prop or answer, it wraps [prompt.ErrInputClosed] and why the
//     field has no value, such as [ErrRequiredFieldMissing]. When reading
//     fails, it wraps the read error.
func (g *Generator) Generate(
	service types.Service,
	props map[string]string,
	_ []string,
) (types.ServiceConfig, error) {
	// format.GetServiceConfig panics for a service without a Config field, so
	// the field is checked first.
	if !reflect.Indirect(reflect.ValueOf(service)).FieldByName("Config").IsValid() {
		return nil, ErrInvalidConfigField
	}

	config := format.GetServiceConfig(service)
	dialog := prompt.NewDialog(g.Input, g.Output, props)
	fields := reflect.Indirect(reflect.ValueOf(config))

	for _, item := range format.GetConfigFormat(config).Items {
		if err := askField(dialog, fields, item.Field()); err != nil {
			return nil, err
		}
	}

	return config, nil
}

// askField asks for a field's value and sets it.
//
// Parameters:
//   - dialog: the dialog that asks the question.
//   - config: the config struct value to set.
//   - field: the field to ask for.
//
// Returns:
//   - error: an error naming the field when the input stops before it has a
//     value, or nil.
func askField(dialog *prompt.Dialog, config reflect.Value, field *format.FieldInfo) error {
	// rejection holds why the last prop or answer was rejected, if one was.
	var rejection error

	_, err := dialog.QueryString(fieldPrompt(field), func(answer string) error {
		rejection = setField(config, field, answer)

		return rejection
	}, strings.ToLower(field.Name))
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

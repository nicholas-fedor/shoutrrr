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

// question is a setting that the generator asks for.
type question struct {
	// set sets the setting from a nonempty answer.
	set func(answer string) error
	// name is the setting's name, which the prompt shows and a prop can use.
	name string
	// defaultValue is the value that an empty answer takes, or empty.
	defaultValue string
	// keys are the URL query keys that a prop can use too, in lower case.
	keys []string
	// required reports that an empty answer fails without a default.
	required bool
}

// webhookURLName is the name of the question for the webhook URL.
const webhookURLName = "WebhookURL"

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
// one, as the router's NewService builds it, gets a new config from
// [format.GetServiceConfig], which the service does not keep.
//
// Each field is asked for in turn. A prop answers its field, and an invalid
// prop or answer is reported and asked again. An empty answer takes the
// field's default. When the input ends, an optional field takes its default.
//
// A config that implements [types.WebhookConfig] is asked for its required
// WebhookURL last, so the settings that the webhook URL names replace the
// answers before it.
//
// Parameters:
//   - service: the service to generate a config for.
//   - props: field values used instead of prompting, each under one of the
//     field's URL keys or its name, in any case. WebhookURL names the webhook
//     URL.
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
	questions := questionsFor(config)

	propKeys, err := propKeysByName(questions, props)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", types.ErrInvalidProp, err)
	}

	dialog := prompt.NewDialog(g.Input, g.Output, props)

	for i := range questions {
		if err := questions[i].ask(dialog, propKeys[questions[i].name]); err != nil {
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

// answer sets the setting from an answer.
//
// An empty answer takes the default, or leaves an optional setting without one
// unset.
//
// Parameters:
//   - text: the answer, or empty.
//
// Returns:
//   - error: [ErrRequiredFieldMissing] for an empty answer to a required
//     setting, the error that rejects the value, or nil.
func (q *question) answer(text string) error {
	text = cmp.Or(text, q.defaultValue)
	if text != "" {
		return q.set(text)
	}

	if q.required {
		return ErrRequiredFieldMissing
	}

	return nil
}

// ask asks for the setting's value and sets it.
//
// Parameters:
//   - dialog: the dialog that asks the question.
//   - propKey: the key of the prop that answers the question, or empty for none.
//
// Returns:
//   - error: an error naming the setting when the input stops before it has a
//     value, or nil.
func (q *question) ask(dialog *prompt.Dialog, propKey string) error {
	// rejection holds why the last prop or answer was rejected, if one was.
	var rejection error

	_, err := dialog.QueryString(q.prompt(), func(text string) error {
		rejection = q.answer(text)

		return rejection
	}, propKey)
	if err == nil {
		return nil
	}

	if !errors.Is(err, prompt.ErrInputClosed) {
		return fmt.Errorf("%s: %w", q.name, err)
	}

	// Input that ends after a rejected prop or answer fails the setting with
	// that rejection. Input that ends otherwise counts as an empty answer.
	if rejection == nil {
		rejection = q.answer("")
	}

	if rejection != nil {
		return fmt.Errorf("%s: %w: %w", q.name, rejection, err)
	}

	return nil
}

// prompt returns the text that asks the question.
//
// Returns:
//   - string: the setting's name, with its default in brackets when it has one,
//     followed by a colon.
func (q *question) prompt() string {
	name := format.ColorizeProp(q.name)
	if q.defaultValue != "" {
		return fmt.Sprintf("%s[%s]:", name, q.defaultValue)
	}

	return name + ":"
}

// propKeysByName finds the question that each prop answers.
//
// A prop names a question by one of its keys, or by its name in lower case. The
// name is the only way to name a question without keys, such as one for a URL
// part. A key takes precedence over another question's name.
//
// Parameters:
//   - questions: the questions, as [questionsFor] lists them.
//   - props: the props by key.
//
// Returns:
//   - map[string]string: the key of the prop that answers each question, by
//     question name.
//   - error: an error wrapping [format.ErrInvalidConfigKey] for a prop that
//     names no question, or [format.ErrConflictingKeys] for two props that name
//     one question.
func propKeysByName(questions []question, props map[string]string) (map[string]string, error) {
	propKeys := make(map[string]string, len(props))

	// The keys are sorted, so the error names the same props on every run.
	for _, key := range slices.Sorted(maps.Keys(props)) {
		// Keys are matched in lower case, as a URL's keys are read.
		lower := strings.ToLower(key)

		index := slices.IndexFunc(questions, func(q question) bool {
			return slices.Contains(q.keys, lower)
		})
		if index < 0 {
			index = slices.IndexFunc(questions, func(q question) bool {
				// Lower case, not strings.EqualFold, which would read ſ in the
				// key as s.
				name := strings.ToLower(q.name)

				return name == lower
			})
		}

		if index < 0 {
			return nil, fmt.Errorf("%w: %q", format.ErrInvalidConfigKey, key)
		}

		name := questions[index].name
		if other, found := propKeys[name]; found {
			return nil, fmt.Errorf("%w: %q and %q", format.ErrConflictingKeys, other, key)
		}

		propKeys[name] = key
	}

	return propKeys, nil
}

// questionsFor lists the questions for a config. It holds one for each field,
// by field name, then one for the webhook URL of a config that needs it.
//
// Parameters:
//   - config: the config that the answers set.
//
// Returns:
//   - []question: the questions in the order to ask them.
func questionsFor(config types.ServiceConfig) []question {
	items := format.GetConfigFormat(config).Items
	fields := reflect.Indirect(reflect.ValueOf(config))
	questions := make([]question, 0, len(items)+1)

	for _, item := range items {
		field := item.Field()
		questions = append(questions, question{
			set: func(answer string) error {
				_, err := format.SetConfigField(fields, field, answer)

				return err
			},
			name:         field.Name,
			defaultValue: field.DefaultValue,
			keys:         slices.Concat(field.Keys, field.DeprecatedKeys),
			required:     field.Required,
		})
	}

	if setter, ok := config.(types.WebhookConfig); ok {
		questions = append(questions, question{
			set:          setter.SetWebhookURL,
			name:         webhookURLName,
			defaultValue: "",
			keys:         nil,
			required:     true,
		})
	}

	return questions
}

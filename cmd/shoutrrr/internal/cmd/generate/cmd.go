package generate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/shoutrrr/cmd/shoutrrr/internal/cmd/options"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/generators"
	"github.com/nicholas-fedor/shoutrrr/pkg/router"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// settings holds the generate command's flags.
type settings struct {
	// service is the scheme of the service to build a URL for.
	service string
	// generator is the name of the generator that asks for the settings, or
	// empty for the service's own.
	generator string
	// properties are the settings given as key=value pairs.
	properties []string
	// showSensitive prints secrets in the URL instead of masking them.
	showSensitive bool
}

// streams are the readers and writers the generate command uses.
type streams struct {
	// stdin holds the answers to the generator's prompts.
	stdin io.Reader
	// stdout receives the URL.
	stdout io.Writer
	// stderr receives the prompts and progress.
	stderr io.Writer
}

// outcome is what a generator returned.
type outcome struct {
	// config is the generated config.
	config types.ServiceConfig
	// err is the generator's error.
	err error
}

// Flag names and defaults of the generate command.
const (
	// flagService names the flag that holds the service.
	flagService = "service"
	// flagGenerator names the flag that holds the generator.
	flagGenerator = "generator"
	// flagProperty names the flag that holds the properties.
	flagProperty = "property"
	// flagShowSensitive names the flag that prints secrets instead of masking them.
	flagShowSensitive = "show-sensitive"
	// defaultGenerator asks for each setting of the service in turn. It builds
	// the URL for a service without a generator of its own.
	defaultGenerator = "basic"
)

// positionalFlags are the flags that positional arguments fill, in order.
var positionalFlags = []string{flagService, flagGenerator}

// NewCommand creates the generate command.
//
// Parameters:
//   - lookupEnv: reads the SHOUTRRR_ environment variables.
//
// Returns:
//   - *cobra.Command: the command.
func NewCommand(lookupEnv options.LookupEnv) *cobra.Command {
	opts := &settings{service: "", generator: "", properties: nil, showSensitive: false}

	// completions complete the value of each flag that positional arguments can
	// fill, as a flag value or as an argument.
	completions := map[string]cobra.CompletionFunc{
		flagService: func(*cobra.Command, []string, string) ([]cobra.Completion, cobra.ShellCompDirective) {
			return router.SupportedSchemas(), cobra.ShellCompDirectiveNoFileComp
		},
		flagGenerator: func(command *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
			// An argument names the service when its flag does not.
			if _, err := options.ApplyArgs(command.Flags(), args, positionalFlags...); err != nil {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}

			return generatorsFor(opts.service), cobra.ShellCompDirectiveNoFileComp
		},
	}

	command := &cobra.Command{
		Use:   "generate [service] [generator] [generator args...]",
		Short: "Build a service URL by answering prompts",
		Long: `Build a service URL by answering prompts. A generator asks for each setting
the service needs, then prints the finished URL to stdout. The prompts and
progress go to stderr, which leaves the URL on its own for a script to capture.

A service with its own generator, such as telegram, uses it unless --generator
names another. Settings given with --property are used without asking. An
invalid one is asked for again. A generator that does not build URLs for the
service is an error. So is a property the generator does not read, or a value it
cannot use for a setting it does not ask about. So is a missing or extra
generator argument. The basic generator takes a setting's URL query key or field
name in any case. A URL that the service rejects is not printed, and the command
fails with the reason.

Secrets in the printed URL are masked unless --show-sensitive is given. Any flag
not given on the command line is read from its SHOUTRRR_ environment variable.`,
		Example: `  # Answer prompts for a Discord URL.
  shoutrrr generate discord

  # Give every setting as a property and keep the URL with its secrets.
  URL=$(shoutrrr generate discord -p token=TOKEN -p webhookid=WEBHOOK_ID --show-sensitive)

  # Use the OAuth2 generator for SMTP with a provider's settings file.
  shoutrrr generate smtp oauth2 credentials.json`,
		Args: cobra.ArbitraryArgs,
		ValidArgsFunction: func(command *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
			flags := command.Flags()

			generatorArgs, err := options.ApplyArgs(flags, args, positionalFlags...)
			if err != nil {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}

			// The arguments are applied, so the next flag they fill comes next.
			if slots := options.UnsetFlags(flags, positionalFlags...); len(slots) > 0 {
				return completions[slots[0]](command, nil, toComplete)
			}

			// The arguments after the generator are the generator's own, such as
			// a provider's settings file.
			return nil, generatorArgsDirective(opts.service, opts.generator, len(generatorArgs))
		},
		RunE: func(command *cobra.Command, args []string) error {
			flags := command.Flags()

			generatorArgs, err := options.ApplyArgs(flags, args, positionalFlags...)
			if err != nil {
				return err
			}

			if err := options.ApplyEnv(flags, lookupEnv); err != nil {
				return err
			}

			return run(command.Context(), streams{
				stdin:  command.InOrStdin(),
				stdout: command.OutOrStdout(),
				stderr: command.ErrOrStderr(),
			}, opts, generatorArgs)
		},
	}

	flags := command.Flags()
	flags.StringVarP(&opts.service, flagService, "s", "", "service to build a URL for, such as discord or smtp")
	flags.StringVarP(&opts.generator, flagGenerator, "g", "",
		"generator that asks for the settings, such as basic or oauth2 (default: the service's own, else basic)")
	flags.StringArrayVarP(&opts.properties, flagProperty, "p", nil, "setting as key=value, repeatable")
	flags.BoolVarP(&opts.showSensitive, flagShowSensitive, "x", false, "print secrets in the URL instead of masking them")

	for name, complete := range completions {
		//nolint:errcheck // Registering fails only for a missing flag or a second completion.
		_ = command.RegisterFlagCompletionFunc(name, complete)
	}

	return command
}

// run builds the URL and prints it.
//
// Parameters:
//   - ctx: ends the command when canceled.
//   - std: the streams for the answers, the URL, and the prompts.
//   - opts: the resolved flags.
//   - generatorArgs: the arguments for the generator.
//
// Returns:
//   - error: an [options.ErrUsage] error for a missing or unknown service, an
//     unknown generator, a malformed property, or a service, property, or
//     argument the generator rejects.
//     It is an [options.ErrGenerate] error when the generator fails. It is an
//     [options.ErrConfig] error when the service rejects the URL. It is the
//     context's error when the context ended.
func run(ctx context.Context, std streams, opts *settings, generatorArgs []string) error {
	props, err := parseProperties(opts.properties)
	if err != nil {
		return err
	}

	if opts.service == "" {
		return options.UnknownService("")
	}

	service, err := (&router.ServiceRouter{}).NewService(opts.service)
	if err != nil {
		return options.UnknownService(opts.service)
	}

	name, generator, err := chooseGenerator(std, opts)
	if err != nil {
		return err
	}

	_, _ = fmt.Fprintf(std.stderr, "Generating a URL for %s with the %s generator\n", opts.service, name)

	// A generator can wait on the network, such as Telegram's long poll, without
	// a context. The command stops waiting when the context ends, and the process
	// exits with the generator still running.
	done := make(chan outcome, 1)

	go func() {
		config, err := generator.Generate(service, props, generatorArgs)
		done <- outcome{config: config, err: err}
	}()

	var result outcome

	select {
	case <-ctx.Done():
		return fmt.Errorf("generating: %w", ctx.Err())
	case result = <-done:
	}

	// A service, property, or argument the generator rejects is input the user
	// got wrong.
	if errors.Is(result.err, types.ErrUnsupportedService) ||
		errors.Is(result.err, types.ErrInvalidProp) ||
		errors.Is(result.err, types.ErrInvalidArgs) {
		return options.Usage(result.err)
	}

	if result.err != nil {
		return fmt.Errorf("%w: %w", options.ErrGenerate, result.err)
	}

	url := result.config.GetURL()

	// A generator knows each setting's type but not every rule of the service, so
	// the service reads the URL before it is printed.
	if _, err := (&router.ServiceRouter{}).Locate(url.String()); err != nil {
		return fmt.Errorf("%w: %w", options.ErrConfig, err)
	}

	if !opts.showSensitive {
		url = format.MaskedURL(result.config)
	}

	if _, err := fmt.Fprintln(std.stdout, url); err != nil {
		return fmt.Errorf("writing the URL: %w", err)
	}

	return nil
}

// chooseGenerator returns the generator that builds the URL. A generator named by
// the user is used as given. Otherwise the service's own generator is used, or
// the basic generator when the service has none.
//
// Parameters:
//   - std: the streams the generator reads answers from and writes prompts to.
//   - opts: the resolved flags.
//
// Returns:
//   - string: the name of the chosen generator.
//   - types.Generator: the generator.
//   - error: an [options.ErrUsage] error for an unknown generator.
func chooseGenerator(std streams, opts *settings) (string, types.Generator, error) {
	streamOpts := []generators.GeneratorOption{generators.WithInput(std.stdin), generators.WithOutput(std.stderr)}

	name := opts.generator
	if name == "" {
		if generator, err := generators.NewGenerator(opts.service, streamOpts...); err == nil {
			return opts.service, generator, nil
		}

		name = defaultGenerator
	}

	generator, err := generators.NewGenerator(name, streamOpts...)
	if err != nil {
		return "", nil, fmt.Errorf("%w: unknown generator %q (available: %s)",
			options.ErrUsage, name, strings.Join(generators.ListGenerators(), ", "))
	}

	return name, generator, nil
}

// generatorsFor lists the generators that can build a config for a service.
//
// Parameters:
//   - scheme: the service's scheme, or text that names no service.
//
// Returns:
//   - []string: the generators that support the service, sorted. Every
//     generator when the scheme names no service.
func generatorsFor(scheme string) []string {
	names := generators.ListGenerators()

	service, err := (&router.ServiceRouter{}).NewService(scheme)
	if err != nil {
		return names
	}

	return slices.DeleteFunc(names, func(name string) bool {
		generator, err := generators.NewGenerator(name)

		return err != nil || !generator.Supports(service)
	})
}

// generatorArgsDirective tells the shell whether to offer file names for the
// next generator argument. It offers them while the generator still reads more
// arguments, such as the OAuth2 generator's settings file. It offers none when
// the generator does not build URLs for the service.
//
// Parameters:
//   - scheme: the service's scheme.
//   - name: the generator's name.
//   - given: how many of the generator's arguments are given.
//
// Returns:
//   - cobra.ShellCompDirective: the default directive, which offers file names,
//     or one that offers none.
func generatorArgsDirective(scheme, name string, given int) cobra.ShellCompDirective {
	service, err := (&router.ServiceRouter{}).NewService(scheme)
	if err != nil {
		return cobra.ShellCompDirectiveNoFileComp
	}

	generator, err := generators.NewGenerator(name)
	if err != nil || !generator.Supports(service) || given >= generator.MaxArgs() {
		return cobra.ShellCompDirectiveNoFileComp
	}

	return cobra.ShellCompDirectiveDefault
}

// parseProperties reads key=value pairs into a map.
//
// Parameters:
//   - properties: the pairs as given.
//
// Returns:
//   - map[string]string: the values by key.
//   - error: an [options.ErrUsage] error for a pair without a key or "=", or a key
//     given twice.
func parseProperties(properties []string) (map[string]string, error) {
	props := make(map[string]string, len(properties))

	for _, property := range properties {
		key, value, found := strings.Cut(property, "=")
		if !found || key == "" {
			return nil, fmt.Errorf("%w: property %q is not key=value", options.ErrUsage, property)
		}

		if _, repeated := props[key]; repeated {
			return nil, fmt.Errorf("%w: property %q is given more than once", options.ErrUsage, key)
		}

		props[key] = value
	}

	return props, nil
}

package options

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/nicholas-fedor/shoutrrr/pkg/router"
)

// LookupEnv reports the value of an environment variable and whether it is set,
// as [os.LookupEnv] does.
type LookupEnv = func(key string) (string, bool)

// Names the commands share.
const (
	// Name is the program's name.
	Name = "shoutrrr"
	// envPrefix starts the environment variable of every flag. For example,
	// --show-sensitive is read from SHOUTRRR_SHOW_SENSITIVE.
	envPrefix = "SHOUTRRR"
	// helpFlag is the flag that cobra adds to every command, which the environment
	// never sets.
	helpFlag = "help"
)

// Errors that decide the CLI's exit code. A command wraps one of them, which the
// app maps to a code.
var (
	// ErrUsage indicates arguments, flags, or environment variables the command
	// cannot use.
	ErrUsage = errors.New("invalid usage")
	// ErrConfig indicates a service URL that does not name a service or that the
	// service rejects.
	ErrConfig = errors.New("invalid service URL")
	// ErrSend indicates a notification that one or more services did not deliver.
	ErrSend = errors.New("sending failed")
	// ErrGenerate indicates a generator that could not produce a service URL.
	ErrGenerate = errors.New("generating URL failed")
)

// Usage wraps an error the command line caused in [ErrUsage], such as one cobra
// returns for arguments or flags.
//
// Parameters:
//   - err: the error, or nil.
//
// Returns:
//   - error: nil for a nil error, else the error wrapped in [ErrUsage].
func Usage(err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("%w: %w", ErrUsage, err)
}

// Args wraps a positional argument check so the error it returns is a usage error.
//
// Parameters:
//   - check: the cobra argument check, such as [cobra.MaximumNArgs].
//
// Returns:
//   - cobra.PositionalArgs: the check, with its error wrapped in [ErrUsage].
func Args(check cobra.PositionalArgs) cobra.PositionalArgs {
	return func(command *cobra.Command, args []string) error {
		return Usage(check(command, args))
	}
}

// ApplyArgs fills flags from positional arguments, in the order the flag names
// are given. Each argument fills the next flag that is still unset, as
// [UnsetFlags] lists them.
//
// Parameters:
//   - flags: the command's flags.
//   - args: the positional arguments.
//   - names: the flags that positional arguments fill, in order.
//
// Returns:
//   - []string: the arguments left over after every named flag is filled.
//   - error: an [ErrUsage] error naming the flag that rejected its argument.
func ApplyArgs(flags *pflag.FlagSet, args []string, names ...string) ([]string, error) {
	for _, name := range UnsetFlags(flags, names...) {
		if len(args) == 0 {
			break
		}

		if err := flags.Set(name, args[0]); err != nil {
			return nil, fmt.Errorf("%w: setting --%s from a positional argument: %w", ErrUsage, name, err)
		}

		args = args[1:]
	}

	return args, nil
}

// ApplyAllArgs fills flags from positional arguments as [ApplyArgs] does, for a
// command whose arguments only fill flags.
//
// Parameters:
//   - flags: the command's flags.
//   - args: the positional arguments.
//   - names: the flags that positional arguments fill, in order.
//
// Returns:
//   - error: an [ErrUsage] error for an argument with no flag left to fill or a
//     value its flag rejects.
func ApplyAllArgs(flags *pflag.FlagSet, args []string, names ...string) error {
	rest, err := ApplyArgs(flags, args, names...)
	if err != nil {
		return err
	}

	if len(rest) > 0 {
		return fmt.Errorf("%w: positional argument %q has no flag left to fill", ErrUsage, rest[0])
	}

	return nil
}

// UnsetFlags returns the named flags that are not set, in the order given. These
// are the flags positional arguments fill, so the first argument fills the first
// flag returned.
//
// Parameters:
//   - flags: the command's flags.
//   - names: the flags that positional arguments fill, in order.
//
// Returns:
//   - []string: the names of the flags still unset.
func UnsetFlags(flags *pflag.FlagSet, names ...string) []string {
	unset := make([]string, 0, len(names))

	for _, name := range names {
		if !flags.Changed(name) {
			unset = append(unset, name)
		}
	}

	return unset
}

// ApplyEnv fills every flag that is still unset from its environment variable,
// named as [EnvName] gives it. An empty variable counts as unset. A flag that
// takes several values takes one value from its variable. The help flag is never
// read from the environment.
//
// Parameters:
//   - flags: the command's flags.
//   - lookupEnv: reads an environment variable.
//
// Returns:
//   - error: an [ErrUsage] error naming the variable whose value its flag
//     rejected.
func ApplyEnv(flags *pflag.FlagSet, lookupEnv LookupEnv) error {
	var applyErr error

	flags.VisitAll(func(flag *pflag.Flag) {
		if applyErr != nil || flag.Changed || flag.Name == helpFlag {
			return
		}

		name := EnvName(flag.Name)

		value, _ := lookupEnv(name)
		if value == "" {
			return
		}

		if err := flags.Set(flag.Name, value); err != nil {
			applyErr = fmt.Errorf("%w: setting --%s from %s: %w", ErrUsage, flag.Name, name, err)
		}
	})

	return applyErr
}

// Required reports a flag that was not given by any of the ways a flag can be
// set, which are the flag itself, a positional argument, and its environment
// variable.
//
// Parameters:
//   - flags: the command's flags.
//   - name: the flag.
//   - setting: what the flag holds, such as "service URL".
//
// Returns:
//   - error: nil when the flag is set, else an [ErrUsage] error naming the ways to
//     set it.
func Required(flags *pflag.FlagSet, name, setting string) error {
	if flags.Changed(name) {
		return nil
	}

	return fmt.Errorf("%w: no %s given (use --%s, a positional argument, or %s)",
		ErrUsage, setting, name, EnvName(name))
}

// UnknownService reports a service that is missing or that no service has as its
// scheme, with the schemes there are.
//
// Parameters:
//   - scheme: the service given, or empty for none.
//
// Returns:
//   - error: an [ErrUsage] error listing the available services.
func UnknownService(scheme string) error {
	available := strings.Join(router.SupportedSchemas(), ", ")

	if scheme == "" {
		return fmt.Errorf("%w: no service given (available: %s)", ErrUsage, available)
	}

	return fmt.Errorf("%w: unknown service %q (available: %s)", ErrUsage, scheme, available)
}

// EnvName returns the environment variable that sets a flag. The name is
// SHOUTRRR and an underscore, followed by the flag name in upper case with its
// dashes turned into underscores.
//
// Parameters:
//   - flagName: the flag name, such as show-sensitive.
//
// Returns:
//   - string: the variable name, such as SHOUTRRR_SHOW_SENSITIVE.
func EnvName(flagName string) string {
	return envPrefix + "_" + strings.ToUpper(strings.ReplaceAll(flagName, "-", "_"))
}

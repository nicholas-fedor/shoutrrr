package verify

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/shoutrrr/cmd/shoutrrr/internal/cmd/options"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/router"
)

// settings holds the verify command's flags.
type settings struct {
	// urls are the service URLs given, which must be exactly one.
	urls []string
	// showSensitive prints secrets instead of masking them.
	showSensitive bool
}

// Flag names of the verify command.
const (
	// flagURL names the flag that holds the service URL.
	flagURL = "url"
	// flagShowSensitive names the flag that prints secrets instead of masking them.
	flagShowSensitive = "show-sensitive"
)

// NewCommand creates the verify command.
//
// Parameters:
//   - lookupEnv: reads the SHOUTRRR_ environment variables.
//
// Returns:
//   - *cobra.Command: the command.
func NewCommand(lookupEnv options.LookupEnv) *cobra.Command {
	opts := &settings{urls: nil, showSensitive: false}

	command := &cobra.Command{
		Use:   "verify [url]",
		Short: "Check a service URL and print its configuration",
		Long: `Check that a service URL names a known service with settings it accepts,
and print each setting with its value. Nothing is sent.

Secrets such as tokens and passwords are masked unless --show-sensitive is
given. Any flag not given on the command line is read from its SHOUTRRR_
environment variable.`,
		Example: `  # Check a URL.
  shoutrrr verify "discord://TOKEN@WEBHOOK_ID"

  # Check the URL in SHOUTRRR_URL and show its secrets.
  SHOUTRRR_URL="ntfy://ntfy.sh/TOPIC" shoutrrr verify --show-sensitive`,
		Args: options.Args(cobra.MaximumNArgs(1)),
		RunE: func(command *cobra.Command, args []string) error {
			if err := resolve(command, args, lookupEnv, opts); err != nil {
				return err
			}

			return run(command.OutOrStdout(), opts)
		},
	}

	flags := command.Flags()
	flags.StringArrayVarP(&opts.urls, flagURL, "u", nil, "service URL to check")
	flags.BoolVarP(&opts.showSensitive, flagShowSensitive, "x", false, "print secrets such as tokens and passwords instead of masking them")

	return command
}

// resolve fills the URL from a positional argument and the flags from
// environment variables, then checks that exactly one URL was given.
//
// Parameters:
//   - command: the verify command.
//   - args: the positional arguments.
//   - lookupEnv: reads the SHOUTRRR_ environment variables.
//   - opts: the flags, whose URLs are checked.
//
// Returns:
//   - error: an [options.ErrUsage] error for an argument with no flag left to
//     fill, a value a flag rejects, or anything but one URL.
func resolve(command *cobra.Command, args []string, lookupEnv options.LookupEnv, opts *settings) error {
	flags := command.Flags()

	if err := options.ApplyAllArgs(flags, args, flagURL); err != nil {
		return err
	}

	if err := options.ApplyEnv(flags, lookupEnv); err != nil {
		return err
	}

	if err := options.Required(flags, flagURL, "service URL"); err != nil {
		return err
	}

	if len(opts.urls) != 1 {
		return fmt.Errorf("%w: give exactly one service URL, not %d", options.ErrUsage, len(opts.urls))
	}

	return nil
}

// run checks the URL and prints its configuration.
//
// Parameters:
//   - stdout: receives the configuration.
//   - opts: the resolved flags, which hold one URL.
//
// Returns:
//   - error: an [options.ErrConfig] error saying why the service rejects the URL.
func run(stdout io.Writer, opts *settings) error {
	service, err := (&router.ServiceRouter{}).Locate(opts.urls[0])
	if err != nil {
		return fmt.Errorf("%w: %w", options.ErrConfig, err)
	}

	if closer, ok := service.(io.Closer); ok {
		defer func() { _ = closer.Close() }()
	}

	renderer := format.ConsoleTreeRenderer{WithValues: true, MaskSensitive: !opts.showSensitive}

	if _, err := io.WriteString(stdout, renderer.RenderTree(format.GetServiceConfigFormat(service), "")); err != nil {
		return fmt.Errorf("writing the configuration: %w", err)
	}

	return nil
}

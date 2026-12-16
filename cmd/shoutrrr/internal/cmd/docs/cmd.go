package docs

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/shoutrrr/cmd/shoutrrr/internal/cmd/options"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/router"
)

// Flag names and output formats of the docs command.
const (
	// flagFormat names the flag that holds the output format.
	flagFormat = "format"
	// formatConsole renders a tree for a terminal.
	formatConsole = "console"
	// formatMarkdown renders Markdown for the documentation site.
	formatMarkdown = "markdown"
)

// formats are the output formats the docs command accepts.
var formats = []string{formatConsole, formatMarkdown}

// NewCommand creates the docs command.
//
// Returns:
//   - *cobra.Command: the command.
func NewCommand() *cobra.Command {
	docFormat := formatConsole

	command := &cobra.Command{
		Use:   "docs service...",
		Short: "Print the settings each service's URL takes",
		Long: `Print each setting a service's URL takes, with its description, type, and
default. Give one or more services by scheme.`,
		Example: `  # Print Discord's settings.
  shoutrrr docs discord

  # Print Markdown for two services.
  shoutrrr docs --format markdown ntfy gotify`,
		ValidArgsFunction: func(_ *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
			// Offer every service the arguments do not name yet.
			return slices.DeleteFunc(router.SupportedSchemas(), func(scheme string) bool {
				return slices.Contains(args, scheme)
			}), cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(command *cobra.Command, args []string) error {
			if len(args) == 0 {
				return options.UnknownService("")
			}

			return run(command.OutOrStdout(), docFormat, args)
		},
	}

	command.Flags().StringVarP(&docFormat, flagFormat, "f", formatConsole,
		"output format ("+strings.Join(formats, " or ")+")")

	//nolint:errcheck // Registering fails only for a missing flag or a second completion.
	_ = command.RegisterFlagCompletionFunc(flagFormat, cobra.FixedCompletions(formats, cobra.ShellCompDirectiveNoFileComp))

	return command
}

// run renders the settings of each service in the requested format.
//
// Parameters:
//   - stdout: receives the rendered settings.
//   - docFormat: the output format.
//   - schemes: the services to document.
//
// Returns:
//   - error: an [options.ErrUsage] error for an unknown format or service.
func run(stdout io.Writer, docFormat string, schemes []string) error {
	renderer, err := newRenderer(docFormat)
	if err != nil {
		return err
	}

	for _, scheme := range schemes {
		service, err := (&router.ServiceRouter{}).NewService(scheme)
		if err != nil {
			return options.UnknownService(scheme)
		}

		// The settings come from a new service's zero config, which needs no URL.
		if _, err := io.WriteString(stdout, renderer.RenderTree(format.GetServiceConfigFormat(service), scheme)); err != nil {
			return fmt.Errorf("writing the documentation: %w", err)
		}
	}

	return nil
}

// newRenderer returns the renderer for an output format.
//
// Parameters:
//   - docFormat: the output format.
//
// Returns:
//   - format.TreeRenderer: the renderer.
//   - error: an [options.ErrUsage] error for an unknown format.
func newRenderer(docFormat string) (format.TreeRenderer, error) {
	switch docFormat {
	case formatConsole:
		return format.ConsoleTreeRenderer{WithValues: false, MaskSensitive: false}, nil
	case formatMarkdown:
		return format.MarkdownTreeRenderer{
			HeaderPrefix:      "### ",
			PropsDescription:  "Props can be given in the params argument or in the URL query, as `?key=value&key=value`.\n",
			PropsEmptyMessage: "*This service takes no query or param props.*\n",
		}, nil
	default:
		return nil, fmt.Errorf("%w: unknown format %q (available: %s)",
			options.ErrUsage, docFormat, strings.Join(formats, ", "))
	}
}

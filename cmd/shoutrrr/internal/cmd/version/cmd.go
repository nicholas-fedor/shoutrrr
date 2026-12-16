package version

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/shoutrrr/cmd/shoutrrr/internal/cmd/options"
)

// NewCommand creates the version command.
//
// Parameters:
//   - version: the version to print, such as v0.27.0.
//
// Returns:
//   - *cobra.Command: the command.
func NewCommand(version string) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version",
		Long:  "Print the version, as --version does.",
		Args:  options.Args(cobra.NoArgs),
		RunE: func(command *cobra.Command, _ []string) error {
			if _, err := fmt.Fprintf(command.OutOrStdout(), "%s version %s\n", options.Name, version); err != nil {
				return fmt.Errorf("writing the version: %w", err)
			}

			return nil
		},
	}
}

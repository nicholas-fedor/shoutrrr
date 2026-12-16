package cmd

import (
	"io"

	"github.com/nicholas-fedor/shoutrrr/cmd/shoutrrr/internal/cmd/options"
)

// Dependencies holds what the commands take from the process.
type Dependencies struct {
	// Stdin is the input of the commands, such as a message or a generator's
	// answers.
	Stdin io.Reader
	// Stdout receives the commands' results.
	Stdout io.Writer
	// Stderr receives prompts, progress, and errors.
	Stderr io.Writer
	// LookupEnv reads the SHOUTRRR_ environment variables.
	LookupEnv options.LookupEnv
	// Version is the version that --version and the version command print.
	Version string
}

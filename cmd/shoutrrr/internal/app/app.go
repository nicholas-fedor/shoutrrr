package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/mattn/go-colorable"

	"github.com/nicholas-fedor/shoutrrr/cmd/shoutrrr/internal/cmd"
	"github.com/nicholas-fedor/shoutrrr/cmd/shoutrrr/internal/cmd/options"
	"github.com/nicholas-fedor/shoutrrr/internal/meta"
)

// helpCommand is the name of the command that prints the help of another.
const helpCommand = "help"

// Exit codes, from sysexits.h where one fits.
const (
	// exitOK means the command succeeded.
	exitOK = 0
	// exitUsage means the arguments, flags, or environment variables were wrong.
	exitUsage = 64
	// exitUnavailable means a service did not deliver or a generator failed.
	exitUnavailable = 69
	// exitSoftware means an error the command did not expect.
	exitSoftware = 70
	// exitConfig means a service URL that no service accepts.
	exitConfig = 78
	// exitInterrupted means the command stopped at a signal, as a shell reports
	// a process ended by SIGINT.
	exitInterrupted = 130
)

// Run runs the CLI with the process's arguments, streams, and environment.
//
// Parameters:
//   - ctx: ends the command when canceled, such as by a signal.
//
// Returns:
//   - int: the exit code.
func Run(ctx context.Context) int {
	return execute(
		ctx,
		newContextReader(ctx, os.Stdin),
		colorable.NewColorable(os.Stdout),
		colorable.NewColorable(os.Stderr),
		os.Args[1:],
		os.LookupEnv,
	)
}

// execute runs the command tree with the given streams and arguments and prints
// any error to stderr.
//
// Parameters:
//   - ctx: ends the command when canceled.
//   - stdin: the input of the commands.
//   - stdout: receives the commands' results.
//   - stderr: receives prompts, progress, and errors.
//   - args: the command-line arguments, without the program name.
//   - lookupEnv: reads the SHOUTRRR_ environment variables.
//
// Returns:
//   - int: the exit code.
func execute(
	ctx context.Context,
	stdin io.Reader,
	stdout, stderr io.Writer,
	args []string,
	lookupEnv options.LookupEnv,
) int {
	root := cmd.NewRoot(cmd.Dependencies{
		Stdin:     stdin,
		Stdout:    stdout,
		Stderr:    stderr,
		LookupEnv: lookupEnv,
		Version:   meta.GetVersion(),
	})
	root.SetArgs(args)

	command, err := root.ExecuteContextC(ctx)
	if err == nil {
		return exitOK
	}

	_, _ = fmt.Fprintf(stderr, "%s: %v\n", options.Name, err)

	code := codeFor(err)
	if code == exitUsage && command != nil {
		// A help topic that names no command is a mistake in the parent's usage,
		// whose help lists the commands.
		if command.Name() == helpCommand && command.HasParent() {
			command = command.Parent()
		}

		_, _ = fmt.Fprintf(stderr, "Run '%s --help' for usage.\n", command.CommandPath())
	}

	return code
}

// codeFor returns the exit code for an error.
//
// Parameters:
//   - err: the error a command returned.
//
// Returns:
//   - int: the exit code.
func codeFor(err error) int {
	switch {
	case errors.Is(err, context.Canceled):
		return exitInterrupted
	case errors.Is(err, options.ErrUsage):
		return exitUsage
	case errors.Is(err, options.ErrConfig):
		return exitConfig
	case errors.Is(err, options.ErrSend), errors.Is(err, options.ErrGenerate):
		return exitUnavailable
	default:
		return exitSoftware
	}
}

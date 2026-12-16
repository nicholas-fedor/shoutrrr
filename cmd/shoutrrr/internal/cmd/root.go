package cmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/shoutrrr/cmd/shoutrrr/internal/cmd/docs"
	"github.com/nicholas-fedor/shoutrrr/cmd/shoutrrr/internal/cmd/generate"
	"github.com/nicholas-fedor/shoutrrr/cmd/shoutrrr/internal/cmd/options"
	"github.com/nicholas-fedor/shoutrrr/cmd/shoutrrr/internal/cmd/send"
	"github.com/nicholas-fedor/shoutrrr/cmd/shoutrrr/internal/cmd/verify"
	"github.com/nicholas-fedor/shoutrrr/cmd/shoutrrr/internal/cmd/version"
)

// suggestionDistance is the most edits between a mistyped command and a command
// name for the name to be suggested.
const suggestionDistance = 2

// errUnknownCommand indicates an argument to the root that names no command.
var errUnknownCommand = errors.New("unknown command")

// NewRoot creates the root command with every subcommand, reading from and
// writing to the given streams. The root prints its help when run without a
// command. Its caller prints the errors the commands return.
//
// Parameters:
//   - deps: what the commands take from the process.
//
// Returns:
//   - *cobra.Command: the root command.
func NewRoot(deps Dependencies) *cobra.Command {
	root := &cobra.Command{
		Use:   options.Name,
		Short: "Send notifications to chat, push, email, and other services",
		Long: `Shoutrrr sends notifications to about 30 services, such as Discord,
Slack, Telegram, ntfy, Gotify, and SMTP email. Each service is addressed with
one URL that holds its settings, such as discord://TOKEN@WEBHOOK_ID.`,
		Example: `  # Send a notification.
  shoutrrr send "discord://TOKEN@WEBHOOK_ID" "Backup finished"

  # Build a URL by answering prompts.
  shoutrrr generate ntfy

  # List the settings of a service.
  shoutrrr docs telegram`,
		Version:                    deps.Version,
		Args:                       options.Args(unknownCommand),
		SuggestionsMinimumDistance: suggestionDistance,
		SilenceUsage:               true,
		SilenceErrors:              true,
		RunE:                       runHelp,
	}

	root.SetIn(deps.Stdin)
	root.SetOut(deps.Stdout)
	root.SetErr(deps.Stderr)

	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return options.Usage(err)
	})

	// No argument or flag value takes a file unless its command says so, as
	// generate does for its generator's arguments.
	root.CompletionOptions.SetDefaultShellCompDirective(cobra.ShellCompDirectiveNoFileComp)

	root.AddCommand(
		send.NewCommand(deps.LookupEnv),
		verify.NewCommand(deps.LookupEnv),
		generate.NewCommand(deps.LookupEnv),
		docs.NewCommand(),
		version.NewCommand(deps.Version),
	)

	// Cobra adds its help command when the root runs, unless one exists. Adding
	// it here lets help reject a topic that names no command with a usage error.
	root.InitDefaultHelpCmd()

	if help, _, err := root.Find([]string{"help"}); err == nil {
		help.Args = options.Args(helpTopic)
	}

	// Cobra adds its completion command when the root runs too, writing each
	// script to the output the root has when the command is built. Adding it
	// here, after the streams are set, lets its argument checks report usage
	// errors. Cobra prints the help of a command without a run function before
	// checking its arguments, which is why the completion command runs its help
	// itself.
	root.InitDefaultCompletionCmd()

	if completion, _, err := root.Find([]string{"completion"}); err == nil {
		completion.Args = options.Args(unknownCommand)
		completion.RunE = runHelp
		completion.SuggestionsMinimumDistance = suggestionDistance

		for _, shell := range completion.Commands() {
			shell.Args = options.Args(shell.Args)
		}
	}

	return root
}

// unknownCommand rejects any argument to a command whose only arguments are its
// subcommands, and suggests the subcommands whose names are close to the first
// one.
//
// Parameters:
//   - command: the command, such as the root.
//   - args: the positional arguments.
//
// Returns:
//   - error: nil without arguments, else an error naming the first argument and
//     any commands close to it.
func unknownCommand(command *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}

	err := fmt.Errorf("%w %q for %q", errUnknownCommand, args[0], command.CommandPath())

	if suggestions := command.SuggestionsFor(args[0]); len(suggestions) > 0 {
		return fmt.Errorf("%w (did you mean %s?)", err, strings.Join(suggestions, " or "))
	}

	return err
}

// helpTopic rejects arguments to the help command that do not name a command in
// full, and suggests the commands whose names are close to the first word left
// over.
//
// Parameters:
//   - command: the help command.
//   - args: the command path whose help is asked for.
//
// Returns:
//   - error: nil without arguments or for a path that names a command, else an
//     error naming the first word that names no command, under the last command
//     the path names.
func helpTopic(command *cobra.Command, args []string) error {
	root := command.Root()

	target, rest, err := root.Find(args)
	if err != nil || target == root {
		return unknownCommand(root, args)
	}

	return unknownCommand(target, rest)
}

// runHelp prints the help of the command it runs for.
//
// Parameters:
//   - command: the command whose help is printed.
//   - _: the positional arguments, of which there are none.
//
// Returns:
//   - error: an error when the help cannot be written.
func runHelp(command *cobra.Command, _ []string) error {
	if err := command.Help(); err != nil {
		return fmt.Errorf("writing help: %w", err)
	}

	return nil
}

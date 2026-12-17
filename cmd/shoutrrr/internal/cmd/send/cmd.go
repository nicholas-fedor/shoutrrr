package send

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/shoutrrr/cmd/shoutrrr/internal/cmd/options"
	"github.com/nicholas-fedor/shoutrrr/internal/msgtext"
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/router"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// settings holds the send command's flags.
type settings struct {
	// message is the notification text, or "-" to read it from stdin.
	message string
	// title is the notification title, or empty for none.
	title string
	// urls are the service URLs to send to.
	urls []string
	// verbose logs the send and the services' output to stderr.
	verbose bool
}

// Flag names and limits of the send command.
const (
	// flagURL names the flag that holds the service URLs.
	flagURL = "url"
	// flagMessage names the flag that holds the message.
	flagMessage = "message"
	// flagTitle names the flag that holds the title.
	flagTitle = "title"
	// flagVerbose names the flag that turns on verbose output.
	flagVerbose = "verbose"
	// stdinMessage is the message value that reads the message from stdin.
	stdinMessage = "-"
	// maxArgs is the most positional arguments send takes, a URL and a message.
	maxArgs = 2
	// maxLoggedMessage is how many characters of the message verbose output shows.
	maxLoggedMessage = 100
)

// NewCommand creates the send command.
//
// Parameters:
//   - lookupEnv: reads the SHOUTRRR_ environment variables.
//
// Returns:
//   - *cobra.Command: the command.
func NewCommand(lookupEnv options.LookupEnv) *cobra.Command {
	opts := &settings{message: "", title: "", urls: nil, verbose: false}

	command := &cobra.Command{
		Use:   "send [url] [message]",
		Short: "Send a notification to one or more service URLs",
		Long: `Send a notification to every service URL given, at the same time.

A URL given twice is sent to once. The command succeeds only when every
service delivered the notification. Otherwise it names each service that did
not.

Any flag not given on the command line is read from its SHOUTRRR_ environment
variable. When the URL comes from SHOUTRRR_URL and no message is given, the
message is read from stdin.`,
		Example: `  # Send to one service.
  shoutrrr send --url "discord://TOKEN@WEBHOOK_ID" --message "Backup finished"

  # Send with a title, giving the URL and message as positional arguments.
  shoutrrr send "ntfy://ntfy.sh/TOPIC" "Disk almost full" --title "nas01"

  # Read the message from stdin.
  df -h | shoutrrr send --url "ntfy://ntfy.sh/TOPIC" --message -`,
		Args: options.Args(cobra.MaximumNArgs(maxArgs)),
		RunE: func(command *cobra.Command, args []string) error {
			if err := resolve(command, args, lookupEnv); err != nil {
				return err
			}

			return run(command.Context(), command.InOrStdin(), command.ErrOrStderr(), opts)
		},
	}

	flags := command.Flags()
	flags.StringArrayVarP(&opts.urls, flagURL, "u", nil, "service URL to send to, repeatable")
	flags.StringVarP(&opts.message, flagMessage, "m", "", `message to send, or "-" to read it from stdin`)
	flags.StringVarP(&opts.title, flagTitle, "t", "", "title, for services that show one")
	flags.BoolVarP(&opts.verbose, flagVerbose, "v", false, "log the masked URLs, the message, and each service's progress to stderr")

	return command
}

// resolve fills the flags from positional arguments and environment variables,
// then checks that a URL and a message were given.
//
// Positional arguments fill the URL and then the message, skipping flags set on
// the command line. Environment variables then fill any flag still unset. When the
// URL comes from the environment and no message was given, the message is read
// from stdin.
//
// Parameters:
//   - command: the send command.
//   - args: the positional arguments.
//   - lookupEnv: reads the SHOUTRRR_ environment variables.
//
// Returns:
//   - error: an [options.ErrUsage] error for an argument with no flag left to
//     fill, a value a flag rejects, or a missing URL or message.
func resolve(command *cobra.Command, args []string, lookupEnv options.LookupEnv) error {
	flags := command.Flags()

	if err := options.ApplyAllArgs(flags, args, flagURL, flagMessage); err != nil {
		return err
	}

	urlFromEnv := !flags.Changed(flagURL)

	if err := options.ApplyEnv(flags, lookupEnv); err != nil {
		return err
	}

	if urlFromEnv && flags.Changed(flagURL) && !flags.Changed(flagMessage) {
		if err := flags.Set(flagMessage, stdinMessage); err != nil {
			return fmt.Errorf("%w: reading the message from stdin: %w", options.ErrUsage, err)
		}
	}

	if err := options.Required(flags, flagURL, "service URL"); err != nil {
		return err
	}

	return options.Required(flags, flagMessage, "message")
}

// run sends the notification to every URL and reports the services that failed.
//
// Parameters:
//   - ctx: cancels the sends.
//   - stdin: holds the message when the message is "-".
//   - stderr: receives the services' warnings and the logger service's
//     notifications. With --verbose it also receives each service's progress
//     and the send's details.
//   - opts: the resolved flags.
//
// Returns:
//   - error: an [options.ErrConfig] error naming the position of a URL that no
//     service accepts, an [options.ErrSend] error naming each service that
//     failed, or the context's error when it ended.
func run(ctx context.Context, stdin io.Reader, stderr io.Writer, opts *settings) error {
	urls, positions := removeDuplicates(opts.urls)
	message := opts.message

	if message == stdinMessage {
		read, err := io.ReadAll(stdin)
		if err != nil {
			return fmt.Errorf("reading the message from stdin: %w", err)
		}

		message = string(read)
	}

	level := slog.LevelInfo
	if opts.verbose {
		level = slog.LevelDebug
	}

	serviceRouter := &router.ServiceRouter{}
	serviceRouter.SetLogger(newLogger(stderr, level))

	// Services such as MQTT hold a connection, which closing ends cleanly. Every
	// send has finished by then, which means a close failure cannot change the
	// result.
	defer func() { _ = serviceRouter.Close() }()

	// Each URL is added here rather than passed to the router, so a rejected URL
	// is named by the same position as a failed send.
	for i, rawURL := range urls {
		if err := serviceRouter.AddService(rawURL); err != nil {
			return fmt.Errorf("%w: URL %d: %w", options.ErrConfig, positions[i], err)
		}
	}

	if opts.verbose {
		logSend(stderr, urls, message, opts.title)
	}

	params := types.Params{}
	if opts.title != "" {
		params[types.TitleKey] = opts.title
	}

	if err := report(serviceRouter.SendContext(ctx, message, &params), positions); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return fmt.Errorf("sending: %w", ctxErr)
		}

		return err
	}

	if opts.verbose {
		_, _ = fmt.Fprintf(stderr, "Sent to %d service(s)\n", len(urls))
	}

	return nil
}

// report joins the failed sends into one error that names each service by its
// position among the URLs given and its scheme.
//
// Parameters:
//   - errs: one error or nil per service, in the order of the URLs sent to.
//   - positions: the position each URL sent to had among the URLs given.
//
// Returns:
//   - error: nil when every send succeeded, else an [options.ErrSend] error.
func report(errs []error, positions []int) error {
	var failed []string

	for i, err := range errs {
		if err == nil {
			continue
		}

		position := positions[i]

		if target, ok := errors.AsType[*types.TargetError](err); ok {
			failed = append(failed, fmt.Sprintf("URL %d (%s): %v", position, target.URL, target.Err))

			continue
		}

		failed = append(failed, fmt.Sprintf("URL %d: %v", position, err))
	}

	if len(failed) == 0 {
		return nil
	}

	return fmt.Errorf("%w for %d of %d service(s)\n  %s",
		options.ErrSend, len(failed), len(errs), strings.Join(failed, "\n  "))
}

// logSend writes the masked URLs, the start of the message, and the title to
// stderr for verbose output.
//
// Parameters:
//   - stderr: receives the lines.
//   - urls: the service URLs.
//   - message: the message.
//   - title: the title, or empty for none.
func logSend(stderr io.Writer, urls []string, message, title string) {
	for _, rawURL := range urls {
		_, _ = fmt.Fprintf(stderr, "URL: %s\n", maskedURL(rawURL))
	}

	_, _ = fmt.Fprintf(stderr, "Message: %s\n", msgtext.Ellipsis(message, maxLoggedMessage))

	if title != "" {
		_, _ = fmt.Fprintf(stderr, "Title: %s\n", title)
	}
}

// maskedURL returns a service URL with its secrets replaced by
// [format.MaskedValue]. The URL has already been accepted by its service.
//
// Parameters:
//   - rawURL: the service URL as given.
//
// Returns:
//   - string: the masked URL, or [format.MaskedValue] alone when locating the
//     service fails.
func maskedURL(rawURL string) string {
	service, err := (&router.ServiceRouter{}).Locate(rawURL)
	if err != nil {
		return format.MaskedValue
	}

	if closer, ok := service.(io.Closer); ok {
		defer func() { _ = closer.Close() }()
	}

	return format.MaskedURL(format.GetServiceConfig(service)).String()
}

// removeDuplicates returns the strings in their first order with repeats left
// out, and the position where each was first given.
//
// Parameters:
//   - src: the strings, such as the service URLs of one send.
//
// Returns:
//   - []string: a new slice holding each string once.
//   - []int: the position of each kept string in src, counted from 1.
func removeDuplicates(src []string) ([]string, []int) {
	unique := make([]string, 0, len(src))
	positions := make([]int, 0, len(src))

	for i, s := range src {
		if !slices.Contains(unique, s) {
			unique = append(unique, s)
			positions = append(positions, i+1)
		}
	}

	return unique, positions
}

// Package main is the entry point of the Shoutrrr CLI.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/nicholas-fedor/shoutrrr/cmd/shoutrrr/internal/app"
)

// main runs the CLI and exits with its code. SIGINT and SIGTERM cancel the
// command, which stops a send in progress and closes its services cleanly.
func main() {
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM, //nolint:forbidigo // Defined on every platform, unlike golang.org/x/sys/unix.SIGTERM.
	)

	// The first signal cancels the command. A second one ends the process at
	// once, in case the command is slow to stop.
	context.AfterFunc(ctx, stop)

	code := app.Run(ctx)

	stop()
	os.Exit(code)
}

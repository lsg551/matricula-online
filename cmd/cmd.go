package cmd

import (
	"context"
	"fmt"
	"matricula-online/internal/config"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/urfave/cli/v3"
)

// stopFuncKey is a context key type to avoid collisions
type stopFuncKey struct{}

var CLI = &cli.Command{
	Name:     "matricula",
	Usage:    "CLI to download data from data.matricula-online.eu",
	Commands: []*cli.Command{getCmd, listCmd},
	Version:  config.Version,
	Before: func(ctx context.Context, cmd *cli.Command) (context.Context, error) {
		// NOTE: os.Interrupt == syscall.SIGINT (but cross-platform)
		sigCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		go func() {
			<-sigCtx.Done()
			fmt.Fprintln(os.Stderr, "Signal received (SIGINT/SIGTERM). Shutting down gracefully…")
		}()
		return context.WithValue(sigCtx, stopFuncKey{}, stop), nil
	},
	After: func(ctx context.Context, cmd *cli.Command) error {
		// call the stop func returned by signal.NotifyContext to clean up
		// resources. The cancellation itself will already have happened if a
		// signal was received; calling stop just releases the signal handler.
		if v := ctx.Value(stopFuncKey{}); v != nil {
			if stop, ok := v.(context.CancelFunc); ok {
				stop()
			}
		}
		return nil
	},
}

// VersionPrinter is a custom version printer for the CLI application.
func VersionPrinter(cmd *cli.Command) {
	var build string

	date, err := time.Parse(time.RFC3339, config.Date)
	if err != nil {
		build = "parsing error"
		fmt.Printf("failed to parse build date: %v", err)
	} else {
		build = date.Format("2006-01-02 15:04:05 MST")
	}

	fmt.Printf(
		"matricula %s (rev %s, built %s)\n",
		cmd.Root().Version,
		config.Commit,
		build,
	)
}

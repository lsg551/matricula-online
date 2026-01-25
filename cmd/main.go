package main

import (
	"context"
	"os"

	"github.com/urfave/cli/v3"
)

func main() {
	// write everything to stderr except actual data
	cmd.Writer = os.Stderr
	cmd.ErrWriter = os.Stderr

	cli.VersionPrinter = versionPrinter // set custom version printer

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		// TODO: when err is nil and exit code 0, don't print anything
		cli.HandleExitCoder(err)
	}
}

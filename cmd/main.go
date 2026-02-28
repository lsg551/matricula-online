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

	cli.VersionPrinter = versionPrinter

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		cli.HandleExitCoder(err)
	}
}

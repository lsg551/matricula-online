//go:build !experimental

package main

import "github.com/urfave/cli/v3"

// extraCommands returns commands contributed by build tags. In builds without
// the experimental tag there are none.
func extraCommands() []*cli.Command { return nil }

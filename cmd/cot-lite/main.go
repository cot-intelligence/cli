// Command cot-lite is a lightweight, standalone version of cot.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/cot-intelligence/cli/internal/cli"
)

func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return cli.Execute(ctx, os.Args[1:], os.Stdout, os.Stderr)
}

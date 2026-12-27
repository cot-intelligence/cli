// Package cli defines the cot command tree.
package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"slices"

	"charm.land/fang/v2"
	"github.com/spf13/cobra"

	"github.com/cot-intelligence/cli/internal/buildinfo"
	"github.com/cot-intelligence/cli/internal/ui"
)

// Execute runs the command line in args and returns the process exit code.
func Execute(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	a, err := newApp(os.Stdin, stdout)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "Error:", err)
		return 1
	}
	if run(ctx, a, args, stdout, stderr) != nil {
		return 1
	}
	return 0
}

// run executes a command and prints its error, if any.
func run(ctx context.Context, a *app, args []string, stdout, stderr io.Writer) error {
	root := newRootCmd(a)
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	if asksForHelp(args) {
		// fang writes the help itself, and has no place for a logo.
		page := ui.NewScreen(stdout)
		page.Header("Help", root.Short)
		if err := page.Flush(); err != nil {
			return err
		}
	}
	return fang.Execute(ctx, root, fang.WithColorSchemeFunc(ui.HelpColors), fang.WithoutVersion(), fang.WithoutManpage())
}

func asksForHelp(args []string) bool {
	return slices.Contains(args, "--help") || slices.Contains(args, "-h") || len(args) > 0 && args[0] == "help"
}

func newRootCmd(a *app) *cobra.Command {
	opts := &options{}
	cmd := &cobra.Command{
		Use:   buildinfo.Name,
		Short: "See how you and your coding agent work, and what to change",
		Long: `cot reads the sessions your coding agent has saved on this machine and shows
what is worth changing, in how you work and how the agent works.

Local checks come first. Then your own Claude Code investigates, if you agree.
Inside a git project cot looks at that project, and anywhere else at everything.
It never changes a session.`,
		Example: `cot-lite --global
cot-lite show long-output --since 7d`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.analyze(cmd, opts)
		},
	}
	opts.register(cmd.PersistentFlags())
	opts.registerInvestigation(cmd.Flags())
	cmd.MarkFlagsMutuallyExclusive("project", "global")
	cmd.MarkFlagsMutuallyExclusive("ai", "no-ai")
	cmd.MarkFlagsMutuallyExclusive("fresh", "no-ai")
	cmd.AddCommand(newShowCmd(a, opts), newDismissCmd(a, opts), newDoctorCmd(a, opts), newVersionCmd(), newToolsCmd(a, opts))
	return cmd
}

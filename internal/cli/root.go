// Package cli defines the cot command tree.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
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
	err = run(ctx, a, args, stdout, stderr)
	var app *exec.ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &app) && app.ExitCode() > 0:
		return app.ExitCode()
	}
	return 1
}

// run executes a command and prints its error, if any.
func run(ctx context.Context, a *app, args []string, stdout, stderr io.Writer) error {
	root := newRootCmd(a)
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	if app := a.installedApp(); app != "" && !isOurs(root, args) {
		return handOver(ctx, app, args, a.stdin, stdout, stderr)
	}
	if asksForHelp(args) {
		// fang writes the help itself, and has no place for a logo.
		page := ui.NewScreen(stdout)
		page.Header("Help", root.Short)
		if err := page.Flush(); err != nil {
			return err
		}
	}
	err := fang.Execute(ctx, root, fang.WithColorSchemeFunc(ui.HelpColors), fang.WithoutVersion(), fang.WithoutManpage())
	if err == nil && len(args) == 1 && asksForHelp(args) {
		return a.writeAppCommands(ctx, stdout)
	}
	return err
}

func asksForHelp(args []string) bool {
	return slices.Contains(args, "--help") || slices.Contains(args, "-h") || len(args) > 0 && args[0] == "help"
}

func newRootCmd(a *app) *cobra.Command {
	opts := &options{}
	cmd := &cobra.Command{
		Use:   buildinfo.Name,
		Short: "See how you and your coding agent work, and what to change",
		Long: `cot reads the sessions that Claude Code and OpenCode saved on this machine and shows
what is worth changing, in how you work and how the agent works.

Local checks come first. Then your own Claude Code or OpenCode investigates, if you agree.
Inside a git project cot looks at that project, and anywhere else at everything.
It never changes a session.`,
		Example: `cot --global
cot show long-output --since 7d`,
		Args: cobra.NoArgs,
		PersistentPreRun: func(cmd *cobra.Command, _ []string) {
			// A hidden command is for a program, which says itself what it wants.
			// If the memory is damaged, the command that needs it says so.
			if m, err := a.memory.Load(); err == nil && !cmd.Hidden {
				opts.follow(m.Settings, cmd.Flags())
			}
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.analyze(cmd, opts)
		},
	}
	opts.register(cmd.PersistentFlags())
	opts.registerInvestigation(cmd.Flags())
	cmd.MarkFlagsMutuallyExclusive("project", "global")
	cmd.MarkFlagsMutuallyExclusive("ai", "no-ai")
	cmd.MarkFlagsMutuallyExclusive("fresh", "no-ai")
	cmd.AddCommand(newShowCmd(a, opts), newDismissCmd(a, opts), newDoctorCmd(a, opts), newVersionCmd(), newToolsCmd(a, opts), newGuardCmd(a))
	return cmd
}

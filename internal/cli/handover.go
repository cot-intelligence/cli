package cli

import (
	"context"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/cot-intelligence/cli/internal/buildinfo"
	"github.com/cot-intelligence/cli/internal/memory"
	"github.com/cot-intelligence/cli/internal/redact"
	"github.com/cot-intelligence/cli/internal/ui"
)

// The full cot app has a command that is called cot too. The two share no
// subcommands, so whichever comes first on the PATH, people can type both.

// installedApp returns the command of the full app, or "" without the app.
func (a *app) installedApp() string {
	info, err := os.Stat(a.appCommand)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return ""
	}
	if self, err := os.Executable(); err == nil && sameFile(self, a.appCommand) {
		return ""
	}
	return a.appCommand
}

// isOurs reports whether args are for this program, and not for the app, such
// as "cot status".
func isOurs(root *cobra.Command, args []string) bool {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") || strings.HasPrefix(args[0], "__") {
		return true
	}
	ours := []string{"help", "completion"}
	for _, c := range root.Commands() {
		ours = append(ours, c.Name())
	}
	return slices.Contains(ours, args[0])
}

func handOver(ctx context.Context, app string, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	cmd := exec.CommandContext(ctx, app, args...) //nolint:gosec // the person typed this for the app, whose path is fixed
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	// An interrupt reaches the app by itself. Let it finish in its own way.
	cmd.Cancel = func() error { return nil }
	return cmd.Run()
}

// appUsage matches a line such as "  cot sources [list]   # what it does".
var appUsage = regexp.MustCompile(`(?m)^\s+cot ([a-z][a-z-]*)\b.*?\s# +(.+?)\s*$`)

// appCommands asks the app what it can do, so that the list fits its version. It
// is empty if the app does not say.
func appCommands(ctx context.Context, app string) [][2]string {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	// Without arguments the app only prints its usage, and reports a failure.
	out, _ := exec.CommandContext(ctx, app).CombinedOutput() //nolint:gosec // the path is fixed
	var commands [][2]string
	for _, m := range appUsage.FindAllStringSubmatch(redact.Text(string(out)), -1) {
		// Agents call the hook. It is no use to a person.
		if m[1] != "hook" {
			commands = append(commands, [2]string{buildinfo.Name + " " + m[1], m[2]})
		}
	}
	return commands
}

// writeAppCommands adds the app's commands to the help, if there is an app.
func (a *app) writeAppCommands(ctx context.Context, w io.Writer) error {
	app := a.installedApp()
	if app == "" {
		return nil
	}
	page := ui.NewScreen(w)
	c := page.Plain()
	c.Title("Looks like you have the cot app too.")
	if commands := appCommands(ctx, app); len(commands) > 0 {
		c.Dim("These commands manage it:")
		page.Space()
		c.Rows(commands)
	} else {
		c.Dim("Its commands work from here as well.")
	}
	return page.Flush()
}

// aboutApp tells about the app's commands, once.
func (a *app) aboutApp(m *memory.Memory) string {
	if m.ToldAboutApp || a.installedApp() == "" {
		return ""
	}
	m.ToldAboutApp = true
	if err := a.memory.Save(m); err != nil {
		return ""
	}
	return "Looks like you have the cot app too. Commands to manage it work from here, such as cot status. To see them all, quit and run cot --help."
}

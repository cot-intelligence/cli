package cli

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"time"

	"github.com/cot-intelligence/cli/internal/buildinfo"
	"github.com/cot-intelligence/cli/internal/change"
	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/memory"
)

// Older versions of the full app print a list of commands when someone types
// cot, and their cot comes first on the PATH. An alias goes before both.

// commandID is the finding that typing cot does not open this program.
const commandID = "cot-command"

// ownCommand matches a cot that the person made for their shell.
var ownCommand = regexp.MustCompile(`(?m)^\s*(?:alias\s+(?:-\S+\s+)*cot[=\s]|function\s+cot\b|cot\s*\(\))`)

// commandFinding offers to let cot open this program. It returns nil if that is
// so already, or if there is any doubt about how to do it.
func (a *app) commandFinding(ctx context.Context, m *memory.Memory) *finding.Finding {
	if _, hidden := m.Dismissed[commandID]; hidden {
		return nil
	}
	for _, f := range m.Fixed {
		if f.Finding.ID == commandID {
			return nil // it is among the fixed ones
		}
	}
	app := a.installedApp()
	first, err := exec.LookPath(buildinfo.Name)
	if app == "" || err != nil || !sameFile(first, app) {
		return nil
	}
	file, target := shellFile(), aliasTarget()
	if file == "" || target == "" {
		return nil
	}
	text, err := os.ReadFile(file) //nolint:gosec // the person's own shell file
	if err != nil && !errors.Is(err, os.ErrNotExist) || ownCommand.Match(text) || !showsUsage(ctx, app) {
		return nil
	}
	return &finding.Finding{
		ID: commandID, Subject: finding.You, Counted: true,
		Title:    "Typing cot opens your cot app's commands, not this",
		Impact:   "You have the cot app too, and its cot comes first in your terminal.",
		Evidence: []finding.Evidence{{Detail: "Typing cot runs " + app}},
		Fix: &finding.Fix{
			Kind:  finding.Alias,
			About: "Typing cot opens this. The app's own commands, such as cot status, keep working.",
			Text:  "alias " + buildinfo.Name + "=" + target,
		},
	}
}

func addAlias(f finding.Finding) (change.Receipt, error) {
	return change.AddLine(shellFile(), "added by cot: typing cot opens the cot CLI", f.Fix.Text)
}

// showsUsage reports whether the app is one that does not know this program. A
// newer one passes "version" on to it, and an older one fails.
func showsUsage(ctx context.Context, app string) bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	err := exec.CommandContext(ctx, app, "version").Run() //nolint:gosec // the path is fixed
	var failed *exec.ExitError
	return errors.As(err, &failed) && failed.ExitCode() > 0
}

// aliasTarget is what cot should run, or "" if that is hard to write down.
func aliasTarget() string {
	if _, err := exec.LookPath(buildinfo.Alias); err == nil {
		return buildinfo.Alias
	}
	// Without the second name, as after "go install", only the path is left.
	self, err := os.Executable()
	if err != nil || needsQuotes.MatchString(self) {
		return ""
	}
	return self
}

// shellFile is what the person's shell reads when a terminal opens, or "" for a
// shell that cot does not know.
func shellFile() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	switch filepath.Base(os.Getenv("SHELL")) {
	case "zsh":
		if dir := os.Getenv("ZDOTDIR"); dir != "" {
			home = dir
		}
		return filepath.Join(home, ".zshrc")
	case "bash":
		if runtime.GOOS != "darwin" {
			return filepath.Join(home, ".bashrc")
		}
		// A terminal on a Mac starts a login shell, which reads only the first
		// of these.
		for _, name := range []string{".bash_profile", ".bash_login", ".profile"} {
			if _, err := os.Stat(filepath.Join(home, name)); err == nil {
				return filepath.Join(home, name)
			}
		}
		return filepath.Join(home, ".bash_profile")
	case "fish":
		dir := os.Getenv("XDG_CONFIG_HOME")
		if dir == "" {
			dir = filepath.Join(home, ".config")
		}
		return filepath.Join(dir, "fish", "config.fish")
	}
	return ""
}

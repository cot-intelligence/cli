package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/charmbracelet/x/term"

	"github.com/cot-intelligence/cli/internal/analysis"
	"github.com/cot-intelligence/cli/internal/browse"
	"github.com/cot-intelligence/cli/internal/investigate"
	"github.com/cot-intelligence/cli/internal/investigate/claude"
	"github.com/cot-intelligence/cli/internal/investigate/opencode"
	"github.com/cot-intelligence/cli/internal/memory"
	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/toolserver"
	"github.com/cot-intelligence/cli/internal/ui"
)

// app is what the commands need from the outside.
type app struct {
	machine analysis.Machine
	memory  memory.Store
	stdin   io.Reader
	// interactive is set when a person is there to answer a question.
	interactive bool
	// runner returns an agent for investigating a project, or "" for all of
	// them. It returns nil if there is no agent to use.
	runner func(project string, opts *options) investigate.Runner
	// installed reports whether a coding agent is there to investigate.
	installed func(agent string) bool
	// browse lets the person go through the findings.
	browse func(io.Reader, io.Writer, browse.Content) error
	// openURL shows a page in the person's browser.
	openURL func(url string) error
	// appCommand is where the full cot app keeps its command, if installed.
	appCommand string
}

func newApp(stdin io.Reader, stdout io.Writer) (*app, error) {
	machine, err := analysis.ThisMachine()
	if err != nil {
		return nil, err
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	openCodeDir := machine.OpenCodeDir
	return &app{
		machine:     machine,
		memory:      memory.Store{Path: filepath.Join(config, "cot-cli", "memory.json")},
		stdin:       stdin,
		interactive: isTerminal(stdin) && isTerminal(stdout),
		runner: func(project string, opts *options) investigate.Runner {
			return newRunner(openCodeDir, project, opts)
		},
		installed:  func(agent string) bool { return programOf(agent) != "" },
		browse:     browse.Run,
		openURL:    openURL,
		appCommand: filepath.Join(home, ".cot", "bin", "cot"),
	}, nil
}

func openURL(url string) error {
	if !strings.HasPrefix(url, "https://") {
		return fmt.Errorf("%q is not a web page", url)
	}
	program, args := "xdg-open", []string{url}
	switch runtime.GOOS {
	case "darwin":
		program = "open"
	case "windows":
		program, args = "rundll32", []string{"url.dll,FileProtocolHandler", url}
	}
	return exec.CommandContext(context.Background(), program, args...).Run() //nolint:gosec // the program is fixed, and the page is an https one
}

func isTerminal(v any) bool {
	file, ok := v.(term.File)
	return ok && term.IsTerminal(file.Fd())
}

// programOf returns the path of a coding agent, or "" if it is not installed.
func programOf(agent string) string {
	program, err := exec.LookPath(map[string]string{session.ClaudeCode: "claude", session.OpenCode: "opencode"}[agent])
	if err != nil {
		return ""
	}
	return program
}

func newRunner(openCodeDir, project string, opts *options) investigate.Runner {
	program := programOf(opts.investigator)
	if program == "" {
		return nil
	}
	self, err := os.Executable()
	if err != nil {
		return nil
	}
	command := []string{self, "tools", "--since", opts.since.String()}
	if project == "" {
		command = append(command, "--global")
	} else {
		command = append(command, "--project", project)
	}
	command = append(command, "--sessions", opts.sessions.String())
	if opts.investigator == session.OpenCode {
		return opencode.Runner{
			Program: program, Model: opts.model, BudgetUSD: opts.budget, ConfigDir: openCodeDir,
			Server: toolserver.Name, Command: command, Tools: toolserver.Tools(),
		}
	}
	return claude.Runner{
		Program: program, Model: opts.model, BudgetUSD: opts.budget,
		Server: toolserver.Name, Command: command, Tools: toolserver.Tools(),
	}
}

// open reads the material and, since that can take a few seconds, says so.
func (a *app) open(ctx context.Context, stderr io.Writer, opts *options) (*analysis.Study, error) {
	status := ui.NewStatus(stderr)
	defer status.Clear()
	status.Say("Finding your sessions", 0, 0)
	machine := a.machine
	machine.Reading = func(done, total int) {
		if done < total {
			status.Say(fmt.Sprintf("Reading your sessions, %d of %d", done, total), done, total)
		} else {
			status.Say("Looking for what keeps happening", 0, 0)
		}
	}
	return machine.Open(ctx, opts.scope())
}

// known opens the material and adds what earlier investigations found.
func (a *app) known(ctx context.Context, stderr io.Writer, opts *options) (*analysis.Study, *memory.Memory, error) {
	study, err := a.open(ctx, stderr, opts)
	if err != nil {
		return nil, nil, err
	}
	m, err := a.memory.Load()
	if err != nil {
		return nil, nil, err
	}
	study.Complete(m, m.Scope(study.Report.Project, study.Report.Days, study.Report.Agent))
	return study, m, nil
}

// Package harness knows the coding agents that cot works with. Each one is an
// adapter in a file of its own. The rest of cot only sees the list, so whatever
// is special about one of them belongs here or in what its adapter uses.
package harness

import (
	"context"
	"fmt"
	"os/exec"

	"github.com/cot-intelligence/cli/internal/agent"
	"github.com/cot-intelligence/cli/internal/change"
	"github.com/cot-intelligence/cli/internal/investigate"
	"github.com/cot-intelligence/cli/internal/setup"
)

// Harness is a coding agent. Its sessions are always read. It can also be the
// one that investigates, whoever the sessions are from.
type Harness struct {
	// ID is what a person types, and Name what they read.
	ID, Name string
	Source   agent.Source
	// Docs reads its setup, globally and in projects.
	Docs func(projects []string) []setup.Doc
	// Skills lists the installed ones, if cot can tell which are never used.
	Skills func() ([]setup.Skill, error)
	// Target is where a fix goes. Program is the path of cot.
	Target func(program string) change.Target

	// Program is the command that starts it.
	Program string
	// Models lists what it can investigate with, the suggested one first.
	Models func(context.Context) []string
	// Provider says who gets to see what a model reads.
	Provider func(model string) string
	// ModelHint is an optional remark for whoever chooses a model.
	ModelHint string
	// AtOnce is how many areas it investigates at the same time.
	AtOnce int
	// Runner starts it. It has to hold the agent to the tools of the job.
	Runner func(program string, job Job) (investigate.Runner, error)
}

// Job is what a Runner needs to know.
type Job struct {
	Model string
	// BudgetUSD is the limit for each agent.
	BudgetUSD float64
	// Server is the name of the server with cot's read-only tools, Command how
	// to start it, and Tools what it offers.
	Server  string
	Command []string
	Tools   []string
}

// All returns every harness, for a home directory.
func All(home string) []Harness { return []Harness{claudeCode(home), openCode(home)} }

// Path returns where the program is, or "" if it is not installed.
func (h Harness) Path() string {
	path, err := exec.LookPath(h.Program)
	if err != nil {
		return ""
	}
	return path
}

// Start returns what investigates.
func (h Harness) Start(job Job) (investigate.Runner, error) {
	path := h.Path()
	if path == "" {
		return nil, fmt.Errorf("%s is not installed", h.Name)
	}
	return h.Runner(path, job)
}

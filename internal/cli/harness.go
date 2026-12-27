package cli

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/cot-intelligence/cli/internal/harness"
	"github.com/cot-intelligence/cli/internal/investigate"
	"github.com/cot-intelligence/cli/internal/memory"
	"github.com/cot-intelligence/cli/internal/toolserver"
)

// choice is a harness that investigates, and the model that it uses.
type choice struct {
	harness.Harness
	model string
}

// receives says who gets to see what the agent reads.
func (c choice) receives() string {
	return c.Provider(c.model) + " (" + c.model + ")"
}

// ready returns the harnesses that can investigate: they are installed, and
// there is a model to use.
func (a *app) ready(ctx context.Context, s memory.Settings) []choice {
	var ready []choice
	for _, h := range a.machine.Harnesses {
		if h.Path() == "" {
			continue
		}
		model := s.Models[h.Name]
		if model == "" {
			if models := h.Models(ctx); len(models) > 0 {
				model = models[0]
			}
		}
		if model != "" {
			ready = append(ready, choice{h, model})
		}
	}
	return ready
}

// chosen returns the harness that investigates in this run: the one of the
// flag, else that of the settings, else the first that is ready. If it is not
// there, the note says so.
func (a *app) chosen(ctx context.Context, opts *options, s memory.Settings) (c choice, note string, err error) {
	name := s.Harness
	if opts.harness != "" {
		i := slices.IndexFunc(a.machine.Harnesses, func(h harness.Harness) bool { return h.ID == opts.harness })
		if i < 0 {
			return c, "", fmt.Errorf("%q cannot investigate. Use %s", opts.harness, strings.Join(harnessIDs(), " or "))
		}
		name = a.machine.Harnesses[i].Name
	}
	ready := a.ready(ctx, s)
	i := slices.IndexFunc(ready, func(c choice) bool { return name == "" || c.Name == name })
	switch {
	case i >= 0:
		c = ready[i]
		c.model = cmp.Or(opts.model, c.model)
		return c, "", nil
	case name != "":
		return c, name + " is not installed or was never used. Choose another harness in the settings to find more.", nil
	}
	return c, "Install " + strings.Join(a.harnessNames(), " or ") + " to find more.", nil
}

func (a *app) harnessNames() []string {
	var names []string
	for _, h := range a.machine.Harnesses {
		names = append(names, h.Name)
	}
	return names
}

// harnessIDs are what a person can type.
func harnessIDs() []string {
	var ids []string
	for _, h := range harness.All("") {
		ids = append(ids, h.ID)
	}
	return ids
}

// start returns what investigates a project, or all of them if it is "".
func (c choice) start(project string, opts *options) (investigate.Runner, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("find cot: %w", err)
	}
	command := []string{self, "tools", "--since", opts.since.String()}
	if project == "" {
		command = append(command, "--global")
	} else {
		command = append(command, "--project", project)
	}
	if opts.sessions != "" {
		command = append(command, "--sessions", opts.sessions.String())
	}
	return c.Start(harness.Job{
		Model: c.model, BudgetUSD: opts.budget,
		Server: toolserver.Name, Command: command, Tools: toolserver.Tools(),
	})
}

// agree records that a harness may read all sessions, with the model that the
// person was told about.
func agree(m *memory.Memory, c choice) {
	if !slices.Contains(m.Agreed, c.Name) {
		m.Agreed = append(slices.Clone(m.Agreed), c.Name)
	}
	m.Settings.Use(c.Name, c.model)
	m.Settings.Harness = cmp.Or(m.Settings.Harness, c.Name)
}

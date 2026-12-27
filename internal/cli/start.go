package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/cot-intelligence/cli/internal/analysis"
	"github.com/cot-intelligence/cli/internal/area"
	"github.com/cot-intelligence/cli/internal/browse"
	"github.com/cot-intelligence/cli/internal/memory"
	"github.com/cot-intelligence/cli/internal/text"
)

const (
	allProjects = "All projects"
	allAgents   = "All agents"
	quickOnly   = "Quick checks only"
)

// asksFirst reports whether the person chooses what to study before it starts.
// Whoever types an option has chosen already.
func (a *app) asksFirst(cmd *cobra.Command) bool {
	return a.interactive && cmd.Flags().NFlag() == 0
}

// picks are what a person has chosen on the start page so far.
type picks struct {
	*app
	opts     *options
	material *analysis.Material
	// settings are changed at once, but only saved when the person starts.
	settings memory.Settings
	projects []string
	project  string
	// agent is whose sessions to look at, and with who does it.
	agent, with string
	// ready are the harnesses that can investigate, and models what each offers.
	ready  []choice
	models map[string][]string
	// changed is the row changed last.
	changed string
}

// chooseStart lets the person choose what to study, and who does it, and reads
// that. It returns nil if they leave. Only starting counts, as a yes to what
// the page said about it.
func (a *app) chooseStart(cmd *cobra.Command, opts *options, m *memory.Memory) (*analysis.Material, error) {
	p := &picks{app: a, opts: opts, settings: m.Settings, models: map[string][]string{}}
	for {
		var err error
		if p.material, err = a.load(cmd.Context(), cmd.ErrOrStderr(), opts); err != nil {
			return nil, err
		}
		if p.changed == "" {
			if p.material.Sessions("", "") == 0 {
				return p.material, nil // the report says what to do
			}
			if err := p.begin(cmd, m); err != nil {
				return nil, err
			}
		}
		p.listProjects()
		yes, err := a.ask(a.stdin, cmd.OutOrStdout(), p.page())
		if err != nil {
			return nil, err
		}
		if p.outdated() {
			continue // another period has other sessions
		}
		if !yes {
			return nil, nil
		}
		return p.material, p.start(m)
	}
}

// begin chooses what the person most likely wants.
func (p *picks) begin(cmd *cobra.Command, m *memory.Memory) error {
	here, err := p.material.Here()
	if err != nil {
		return err
	}
	if here != "" && p.material.Sessions(here, "") > 0 {
		p.project = here
	}
	p.ready = p.app.ready(cmd.Context(), m.Settings)
	for _, c := range p.ready {
		models := c.Models(cmd.Context())
		if !slices.Contains(models, c.model) {
			models = append([]string{c.model}, models...)
		}
		p.models[c.Name] = models
		if c.Name == m.Settings.Harness && slices.Contains(m.Agreed, c.Name) {
			p.with = c.Name // else a person has to choose it, as a yes
		}
	}
	if m.Settings.NoAI || len(p.ready) == 0 {
		p.with = quickOnly
	}
	return nil
}

func (p *picks) listProjects() {
	all := p.material.Sessions("", "")
	// One with every session, such as the home directory, is the same as all.
	others := slices.DeleteFunc(p.material.Projects(), func(dir string) bool {
		return dir == p.project || p.material.Sessions(dir, "") == all
	})
	p.projects = []string{""}
	if p.project != "" { // where they are comes first
		p.projects = append(p.projects, p.project)
	}
	p.projects = append(p.projects, others...)
}

// outdated reports whether the material is not of the chosen period.
func (p *picks) outdated() bool { return p.material.Days() != int(p.opts.since) }

// chosen returns who analyzes, or nil if that is nobody or not known yet.
func (p *picks) chosen() *choice {
	for i := range p.ready {
		if p.ready[i].Name == p.with {
			return &p.ready[i]
		}
	}
	return nil
}

func (p *picks) page() browse.Start {
	return browse.Start{
		Title: "What should cot look at?", About: "cot finds what to improve, and fixes it for you",
		After: p.changed, Rows: p.rows, Set: p.set, Means: p.means, Missing: p.missing, Reload: p.outdated,
	}
}

func (p *picks) rows() []browse.Setting {
	sessions := func(project, agent string) string {
		return text.Count(p.material.Sessions(project, agent), "session")
	}
	agents := append([]string{""}, p.harnessNames()...)
	var who, receives []string
	for _, c := range p.ready {
		who, receives = append(who, c.Name), append(receives, c.receives())
	}
	rows := []browse.Setting{
		{
			ID: "project", Name: "Project", Value: projectName(p.project), Values: texts(p.projects, projectName),
			Remarks: texts(p.projects, func(dir string) string { return sessions(dir, p.agent) }),
		},
		{
			ID: "sessions", Name: "Sessions from", Value: agentName(p.agent), Values: texts(agents, agentName),
			Remarks: texts(agents, func(name string) string { return sessions(p.project, name) }),
		},
		{ID: "days", Name: "Look back", Value: dayText(int(p.opts.since)), Values: texts(with(dayChoices, int(p.opts.since)), dayText)},
		{ID: "harness", Name: "Analyzed by", Value: p.with, Values: append(who, quickOnly), Remarks: append(receives, "sends nothing")},
	}
	if c := p.chosen(); c != nil {
		rows = append(
			rows,
			browse.Setting{ID: "model", Name: "Model", Value: c.model, Values: p.models[c.Name], Remarks: texts(p.models[c.Name], c.Provider), About: c.ModelHint},
			browse.Setting{ID: "run-budget", Name: "Usage limit", Value: dollars(p.opts.runBudget), Values: texts(with(runBudgetChoices, p.opts.runBudget), dollars)},
		)
	}
	return rows
}

// with returns the choices, and the present one if it is not among them.
func with[T comparable](choices []T, present T) []T {
	if slices.Contains(choices, present) {
		return choices
	}
	return append([]T{present}, choices...)
}

func (p *picks) set(id, value string) {
	p.changed = id
	switch id {
	case "project":
		p.project = p.projects[slices.Index(texts(p.projects, projectName), value)]
	case "sessions":
		p.agent = ""
		if value != allAgents {
			p.agent = value
		}
	case "harness":
		p.with = value
	case "model":
		if c := p.chosen(); c != nil {
			c.model = value
		}
	case "days":
		if i := slices.Index(texts(dayChoices, dayText), value); i >= 0 {
			p.settings.Days = dayChoices[i]
			p.opts.since, p.opts.usual = days(dayChoices[i]), days(dayChoices[i])
		}
	case "run-budget":
		if i := slices.Index(texts(runBudgetChoices, dollars), value); i >= 0 {
			p.settings.RunBudgetUSD = runBudgetChoices[i]
			p.opts.runBudget = runBudgetChoices[i]
		}
	}
}

func (p *picks) missing() (id, why string) {
	switch {
	case p.material.Sessions(p.project, p.agent) == 0:
		return "sessions", "There are no sessions to look at. Choose others here."
	case p.with == "":
		return "harness", "Choose who analyzes your sessions first."
	}
	return "", ""
}

func (p *picks) means() string {
	return fmt.Sprintf("%s from the last %s. ", text.Count(p.material.Sessions(p.project, p.agent), "session"), text.Count(int(p.opts.since), "day")) + meansOf(p.with, p.ready, p.opts)
}

// start uses the choices for this run, and keeps those that are settings.
func (p *picks) start(m *memory.Memory) error {
	p.opts.project, p.opts.global, p.opts.sessions = p.project, p.project == "", sessionsOf(p.agent)
	if p.with == "" {
		return nil // the question about it follows
	}
	m.Settings = p.settings
	m.Settings.NoAI = p.with == quickOnly
	if c := p.chosen(); c != nil {
		m.Settings.Harness = c.Name
		agree(m, *c)
	}
	return p.memory.Save(m)
}

// meansOf says who gets to see the sessions, and what that can use up.
func meansOf(with string, ready []choice, opts *options) string {
	if with == quickOnly {
		return "Quick checks only count what can be counted. Nothing leaves this machine."
	}
	var means []string
	for _, c := range ready {
		if with == "" {
			means = append(means, "With "+c.Name+", parts of them go to "+c.receives()+".")
		} else if c.Name == with {
			means = append(means, fmt.Sprintf("Start lets %s read them. Parts go to %s, on your own account. It stops at about %s of usage, if %s knows the price. A small plan can run out before that, also for your other work. What is up to date is not studied again.",
				c.Name, c.receives(), dollars(opts.atMost(len(area.All))), c.Name))
		}
	}
	return strings.Join(append(means, "It can only read, and secrets are hidden as far as cot can recognize them."), " ")
}

func projectName(dir string) string {
	switch name := short(dir); {
	case dir == "":
		return allProjects
	case name == "~/.":
		return "~"
	default:
		return name
	}
}

func agentName(name string) string {
	if name == "" {
		return allAgents
	}
	return name
}

package cli

import (
	"fmt"
	"io"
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

// chooseStart lets the person choose what to study, and who does it. It reports
// whether to go on. Only then their choice counts, as a yes to what the screen
// said about it.
func (a *app) chooseStart(cmd *cobra.Command, out io.Writer, opts *options, m *memory.Memory, material *analysis.Material) (bool, error) {
	if material.Sessions("", "") == 0 {
		return true, nil // the report says what to do
	}
	project, err := material.Here()
	if err != nil {
		return false, err
	}
	if project != "" && material.Sessions(project, "") == 0 {
		project = ""
	}
	// One with every session, such as the home directory, is the same as all.
	projects := slices.DeleteFunc(material.Projects(), func(p string) bool {
		return p != project && material.Sessions(p, "") == material.Sessions("", "")
	})
	if project != "" { // where they are comes first
		projects = append([]string{project}, slices.DeleteFunc(projects, func(p string) bool { return p == project })...)
	}
	projects = append([]string{""}, projects...)
	agents := append([]string{""}, a.harnessNames()...)
	ready := a.ready(cmd.Context(), m.Settings)

	agent, with := "", ""
	switch {
	case m.Settings.NoAI:
		with = quickOnly
	case slices.Contains(m.Agreed, m.Settings.Harness) && slices.ContainsFunc(ready, func(c choice) bool { return c.Name == m.Settings.Harness }):
		with = m.Settings.Harness // else a person has to choose it, as a yes
	case len(ready) == 0:
		with = quickOnly
	}

	start := browse.Start{
		Title: "What should cot look at?", About: "cot finds what to improve, and fixes it for you",
		Rows: func() []browse.Setting {
			var who, receives []string
			for _, c := range ready {
				who, receives = append(who, c.Name), append(receives, c.receives())
			}
			inProject := func(p string) string { return text.Count(material.Sessions(p, agent), "session") }
			ofAgent := func(name string) string { return text.Count(material.Sessions(project, name), "session") }
			return []browse.Setting{
				{ID: "project", Name: "Project", Value: projectName(project), Values: texts(projects, projectName), Remarks: texts(projects, inProject)},
				{ID: "sessions", Name: "Sessions from", Value: agentName(agent), Values: texts(agents, agentName), Remarks: texts(agents, ofAgent)},
				{ID: "harness", Name: "Analyzed by", Value: with, Values: append(who, quickOnly), Remarks: append(receives, "sends nothing")},
			}
		},
		Set: func(id, value string) {
			switch id {
			case "project":
				project = projects[slices.Index(texts(projects, projectName), value)]
			case "sessions":
				agent = agents[slices.Index(texts(agents, agentName), value)]
			case "harness":
				with = value
			}
		},
		Means: func() string {
			return fmt.Sprintf("%s from the last %s. ", text.Count(material.Sessions(project, agent), "session"), text.Count(int(opts.since), "day")) + meansOf(with, ready, opts)
		},
		Missing: func() (id, why string) {
			switch {
			case material.Sessions(project, agent) == 0:
				return "sessions", "There are no sessions to look at. Choose others here."
			case with == "":
				return "harness", "Choose who analyzes your sessions first."
			}
			return "", ""
		},
	}
	if yes, err := a.ask(a.stdin, out, start); err != nil || !yes {
		return false, err
	}

	opts.project, opts.global, opts.sessions = project, project == "", sessionsOf(agent)
	if with == "" {
		return true, nil // the question about it follows
	}
	m.Settings.NoAI = with == quickOnly
	for _, c := range ready {
		if c.Name == with {
			m.Settings.Harness = with
			agree(m, c)
		}
	}
	return true, a.memory.Save(m)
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

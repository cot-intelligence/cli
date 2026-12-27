// Package analysis answers what cot is asked: which habits show up in the
// sessions on this machine, and whether those sessions can be read at all.
package analysis

import (
	"context"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/cot-intelligence/cli/internal/area"
	"github.com/cot-intelligence/cli/internal/behavior"
	"github.com/cot-intelligence/cli/internal/change"
	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/harness"
	"github.com/cot-intelligence/cli/internal/investigate"
	"github.com/cot-intelligence/cli/internal/library"
	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/setup"
)

// Machine is the computer that cot looks at.
type Machine struct {
	// Harnesses are the coding agents that cot works with.
	Harnesses []harness.Harness
	// WorkDir is the directory cot was started in.
	WorkDir string
	// SearchPath lists the directories with commands, as in $PATH.
	SearchPath string
	Now        time.Time
	// Reading, if set, is told how many session files have been read.
	Reading func(done, total int)
}

// ThisMachine describes the machine cot runs on.
func ThisMachine() (Machine, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Machine{}, fmt.Errorf("find home directory: %w", err)
	}
	workDir, err := os.Getwd()
	if err != nil {
		return Machine{}, fmt.Errorf("find current directory: %w", err)
	}
	return Machine{Harnesses: harness.All(home), WorkDir: workDir, SearchPath: os.Getenv("PATH"), Now: time.Now()}, nil
}

// Setup is what a fix changes on this machine. Program is the path of cot.
func (m Machine) Setup(program string) change.Setup {
	var setup change.Setup
	for _, h := range m.Harnesses {
		setup = append(setup, h.Target(program))
	}
	return setup
}

// skills returns the installed skills of the harnesses that were used. Those of
// the others say little about the person.
func (m Machine) skills(used func(harness string) bool) ([]setup.Skill, error) {
	var all []setup.Skill
	for _, h := range m.Harnesses {
		if h.Skills == nil || !used(h.Name) {
			continue
		}
		skills, err := h.Skills()
		if err != nil {
			return nil, fmt.Errorf("read skills: %w", err)
		}
		all = append(all, skills...)
	}
	return all, nil
}

// Scope says which sessions to look at. With neither Project nor Global set, it
// is the git project around the work directory, or everything outside of one.
type Scope struct {
	// Project is a directory. A relative one starts at the work directory.
	Project string
	Global  bool
	Days    int
	// Agent limits it to the sessions of one coding agent.
	Agent string
}

// Study is the material within a scope, and what is known about it so far.
type Study struct {
	Report  *Report
	Library *library.Library
	now     time.Time
	prompts []time.Time
	// projects are the directories that the sessions belong to.
	projects []string
}

// Report is the result of an analysis, and the JSON that cot prints.
type Report struct {
	// Project is the directory looked at. It is empty for every project.
	Project string `json:"project,omitempty"`
	// Agent is whose sessions were looked at. It is empty for every agent's.
	Agent    string            `json:"agent,omitempty"`
	Days     int               `json:"days"`
	Sessions int               `json:"sessions"`
	Findings []finding.Finding `json:"findings"`
	// SetAside are findings an agent looked into and found harmless or weak.
	SetAside []investigate.Rejection `json:"set_aside,omitempty"`
	// Waiting are findings that held up once and need a second look.
	Waiting []investigate.Rejection `json:"waiting,omitempty"`
	// Faded are earlier findings that have become much rarer.
	Faded []finding.Finding `json:"faded,omitempty"`
	// Areas says when each area was last investigated.
	Areas []AreaStatus `json:"areas,omitempty"`
	// CostUSD is what this run's investigations would cost at API prices.
	CostUSD float64 `json:"cost_usd,omitempty"`
	Tokens  int64   `json:"tokens,omitempty"`
	// Stopped says which limit ended the investigations early.
	Stopped string `json:"stopped,omitempty"`
	// UnreadableFiles and UnreadableLines say how much could not be analyzed.
	UnreadableFiles int `json:"unreadable_files"`
	UnreadableLines int `json:"unreadable_lines"`
}

// AreaStatus says whether an area was investigated.
type AreaStatus struct {
	ID string `json:"id"`
	// At is zero if it never was.
	At time.Time `json:"at,omitzero"`
	// Error says why it could not be investigated in this run.
	Error string `json:"error,omitempty"`
	// Left is set if a limit was reached before it was done.
	Left bool `json:"left,omitempty"`
}

// Open reads the material within a scope and runs the local checks.
func (m Machine) Open(ctx context.Context, scope Scope) (*Study, error) {
	material, err := m.Load(ctx, scope.Days)
	if err != nil {
		return nil, err
	}
	return material.Study(scope)
}

// Study runs the local checks on what is within a scope. Its days are those of
// the material.
func (l *Material) Study(scope Scope) (*Study, error) {
	m, loaded := l.machine, l.loaded
	project, err := m.project(scope)
	if err != nil {
		return nil, err
	}
	in := behavior.Input{Sessions: l.sessions(project, scope.Agent)}
	if project == "" {
		if in.Skills, err = m.skills(func(harness string) bool {
			return slices.ContainsFunc(in.Sessions, func(s *session.Session) bool { return s.Agent == harness })
		}); err != nil {
			return nil, err
		}
	}

	study := &Study{now: m.Now, Report: &Report{
		Project:         project,
		Agent:           scope.Agent,
		Days:            l.days,
		Findings:        behavior.Analyze(in),
		UnreadableFiles: len(loaded.Problems),
	}}
	r := study.Report
	for i := range r.Findings {
		r.Findings[i].Area = area.OfCheck(r.Findings[i].ID)
	}
	for _, s := range in.Sessions {
		r.UnreadableLines += s.Unreadable
		for _, e := range s.Events {
			if e.Kind == session.Prompt {
				study.prompts = append(study.prompts, e.Time)
			}
		}
	}
	r.Sessions = conversations(in.Sessions)

	projects := []string{project}
	if project == "" {
		projects = projectsOf(in.Sessions)
	}
	var docs []setup.Doc
	for _, h := range m.Harnesses {
		if scope.Agent != "" && h.Name != scope.Agent {
			continue
		}
		docs = append(docs, h.Docs(projects)...)
	}
	study.projects = projects
	study.Library = library.New(in.Sessions, docs)
	return study, nil
}

// projectsOf returns the directories that sessions belong to, without repeats.
func projectsOf(sessions []*session.Session) []string {
	var projects []string
	for _, s := range sessions {
		dir := s.Dir
		if root, err := gitRoot(dir); err == nil && root != "" {
			dir = root
		}
		if dir != "" && !slices.Contains(projects, dir) {
			projects = append(projects, dir)
		}
	}
	return projects
}

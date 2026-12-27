// Package analysis answers what cot is asked: which habits show up in the
// sessions on this machine, and whether those sessions can be read at all.
package analysis

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/cot-intelligence/cli/internal/agent"
	"github.com/cot-intelligence/cli/internal/agent/claude"
	"github.com/cot-intelligence/cli/internal/area"
	"github.com/cot-intelligence/cli/internal/behavior"
	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/investigate"
	"github.com/cot-intelligence/cli/internal/library"
	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/setup"
)

// Machine is the computer that cot looks at.
type Machine struct {
	// ClaudeDir is Claude Code's config directory.
	ClaudeDir string
	// ClaudeState is the file in which Claude Code lists MCP servers.
	ClaudeState string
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
	claudeDir, claudeState := filepath.Join(home, ".claude"), filepath.Join(home, ".claude.json")
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		claudeDir, claudeState = dir, filepath.Join(dir, ".claude.json")
	}
	return Machine{ClaudeDir: claudeDir, ClaudeState: claudeState, WorkDir: workDir, SearchPath: os.Getenv("PATH"), Now: time.Now()}, nil
}

func (m Machine) sources() []agent.Source {
	return []agent.Source{claude.New(m.ClaudeDir)}
}

func (m Machine) load(ctx context.Context, days int) (agent.Loaded, error) {
	return agent.Load(ctx, m.sources(), m.Now.AddDate(0, 0, -days), m.Reading)
}

func (m Machine) skills() ([]setup.Skill, error) {
	skills, err := setup.ClaudeSkills(m.ClaudeDir)
	if err != nil {
		return nil, fmt.Errorf("read skills: %w", err)
	}
	return skills, nil
}

// Scope says which sessions to look at. With neither Project nor Global set, it
// is the git project around the work directory, or everything outside of one.
type Scope struct {
	// Project is a directory. A relative one starts at the work directory.
	Project string
	Global  bool
	Days    int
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
	Project  string            `json:"project,omitempty"`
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
}

// Open reads the material within a scope and runs the local checks.
func (m Machine) Open(ctx context.Context, scope Scope) (*Study, error) {
	project, err := m.project(scope)
	if err != nil {
		return nil, err
	}
	loaded, err := m.load(ctx, scope.Days)
	if err != nil {
		return nil, err
	}

	in := behavior.Input{Sessions: loaded.Sessions}
	if project == "" {
		if in.Skills, err = m.skills(); err != nil {
			return nil, err
		}
	} else {
		in.Sessions = slices.DeleteFunc(in.Sessions, func(s *session.Session) bool { return !within(project, s.Dir) })
	}

	study := &Study{now: m.Now, Report: &Report{
		Project:         project,
		Days:            scope.Days,
		Findings:        behavior.Analyze(in),
		UnreadableFiles: len(loaded.Problems),
	}}
	r := study.Report
	for i := range r.Findings {
		r.Findings[i].Area = area.OfCheck(r.Findings[i].ID)
	}
	ids := map[string]bool{}
	for _, s := range in.Sessions {
		ids[s.Conversation()] = true
		r.UnreadableLines += s.Unreadable
		for _, e := range s.Events {
			if e.Kind == session.Prompt {
				study.prompts = append(study.prompts, e.Time)
			}
		}
	}
	r.Sessions = len(ids)

	projects := []string{project}
	if project == "" {
		projects = projectsOf(in.Sessions)
	}
	docs := setup.Claude{ConfigDir: m.ClaudeDir, StateFile: m.ClaudeState}.Docs(projects)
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

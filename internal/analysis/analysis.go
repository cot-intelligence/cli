// Package analysis answers what cot is asked: which habits show up in the
// sessions on this machine, and whether those sessions can be read at all.
package analysis

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/cot-intelligence/cli/internal/agent"
	"github.com/cot-intelligence/cli/internal/agent/claude"
	"github.com/cot-intelligence/cli/internal/agent/opencode"
	"github.com/cot-intelligence/cli/internal/area"
	"github.com/cot-intelligence/cli/internal/behavior"
	"github.com/cot-intelligence/cli/internal/change"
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
	// OpenCodeDir is OpenCode's config directory, and OpenCodeDB its database.
	// Without a database, cot leaves OpenCode out.
	OpenCodeDir, OpenCodeDB string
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
	openDir, openDB := openCodePlaces(home)
	return Machine{ClaudeDir: claudeDir, ClaudeState: claudeState, OpenCodeDir: openDir, OpenCodeDB: openDB, WorkDir: workDir, SearchPath: os.Getenv("PATH"), Now: time.Now()}, nil
}

// openCodePlaces returns the config directory and the database of OpenCode,
// which uses the same places on every system.
func openCodePlaces(home string) (configDir, database string) {
	config := cmp.Or(os.Getenv("XDG_CONFIG_HOME"), filepath.Join(home, ".config"))
	data := filepath.Join(cmp.Or(os.Getenv("XDG_DATA_HOME"), filepath.Join(home, ".local", "share")), "opencode")
	database = cmp.Or(os.Getenv("OPENCODE_DB"), "opencode.db")
	if !filepath.IsAbs(database) {
		database = filepath.Join(data, database)
	}
	return filepath.Join(config, "opencode"), database
}

// sources are where the sessions of an agent are, or of all if it is "".
func (m Machine) sources(of string) []agent.Source {
	var sources []agent.Source
	if of != session.OpenCode {
		sources = append(sources, claude.New(m.ClaudeDir))
	}
	if of != session.ClaudeCode && m.OpenCodeDB != "" {
		sources = append(sources, opencode.New(m.OpenCodeDB, m.OpenCodeDir))
	}
	return sources
}

// Setup is what a fix changes on this machine. Program is the path of cot.
func (m Machine) Setup(program string) change.Setup {
	return change.Setup{ConfigDir: m.ClaudeDir, OpenCodeDir: m.OpenCodeDir, Program: program, OpenCodeOutdated: func() (bool, error) {
		return opencode.New(m.OpenCodeDB, m.OpenCodeDir).Outdated(context.Background())
	}}
}

// OpenCodeModels returns the models that OpenCode can investigate with, the one
// used last first. There are none if it is not used, or too old.
func (m Machine) OpenCodeModels(ctx context.Context) []string {
	if m.OpenCodeDB == "" {
		return nil
	}
	models, _ := opencode.New(m.OpenCodeDB, m.OpenCodeDir).Models(ctx)
	return models
}

// UsesOpenCode reports whether the material has sessions of OpenCode.
func (s *Study) UsesOpenCode() bool { return slices.Contains(s.Library.Agents(), session.OpenCode) }

func (m Machine) load(ctx context.Context, days int, of string) (agent.Loaded, error) {
	return agent.Load(ctx, m.sources(of), m.Now.AddDate(0, 0, -days), m.Reading)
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
	Days    int    `json:"days"`
	// Agent is whose sessions were looked at. It is empty for every agent's.
	Agent    string            `json:"agent,omitempty"`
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
	project, err := m.project(scope)
	if err != nil {
		return nil, err
	}
	loaded, err := m.load(ctx, scope.Days, scope.Agent)
	if err != nil {
		return nil, err
	}

	in := behavior.Input{Sessions: loaded.Sessions}
	// These are the skills of Claude Code, so they say little about anyone who
	// does not use it.
	if project == "" && slices.ContainsFunc(in.Sessions, func(s *session.Session) bool { return s.Agent == session.ClaudeCode }) {
		if in.Skills, err = m.skills(); err != nil {
			return nil, err
		}
	} else if project != "" {
		in.Sessions = slices.DeleteFunc(in.Sessions, func(s *session.Session) bool { return !within(project, s.Dir) })
	}

	study := &Study{now: m.Now, Report: &Report{
		Project:         project,
		Days:            scope.Days,
		Agent:           scope.Agent,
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
	var docs []setup.Doc
	if scope.Agent != session.OpenCode {
		docs = setup.Claude{ConfigDir: m.ClaudeDir, StateFile: m.ClaudeState}.Docs(projects)
	}
	if scope.Agent != session.ClaudeCode && m.OpenCodeDB != "" {
		docs = append(docs, setup.OpenCodeDocs(m.OpenCodeDir, projects)...)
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

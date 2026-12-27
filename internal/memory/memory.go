// Package memory keeps what cot learned between runs, in one file that belongs
// to the lite cot alone. It never touches the full app's ~/.cot.
package memory

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/cot-intelligence/cli/internal/change"
	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/investigate"
)

const version = 1

// Memory is everything cot remembers.
type Memory struct {
	Version int `json:"version"`
	// Agreed is set once the person has agreed that Claude Code may read
	// excerpts of their sessions.
	Agreed bool `json:"agreed"`
	// OpenCode says whether that agent may also read sessions of OpenCode, which
	// can be from another AI provider. It is nil until the person was asked.
	OpenCode *bool    `json:"opencode,omitempty"`
	Settings Settings `json:"settings,omitzero"`
	// ToldAboutApp is set once the person knows that the full app's commands
	// work from here.
	ToldAboutApp bool `json:"told_about_app,omitempty"`
	// Dismissed are findings the person does not want to see, by ID.
	Dismissed map[string]time.Time `json:"dismissed"`
	Scopes    map[string]*Scope    `json:"scopes"`
	// Fixed are the changes that cot made, oldest first.
	Fixed []Fixed `json:"fixed,omitempty"`
}

// Settings are what the person chose for every run. What is zero was not chosen.
type Settings struct {
	// NoAI keeps cot from starting agents.
	NoAI bool `json:"no_ai,omitempty"`
	// Investigator is the coding agent that investigates. Choosing OpenCode is
	// also a yes to what it reads. Empty is Claude Code, which needs Agreed.
	Investigator string `json:"investigator,omitempty"`
	// OpenCodeModel is what OpenCode investigates with, as provider/model. It is
	// saved with the choice, since it decides who gets to see the sessions.
	OpenCodeModel string `json:"opencode_model,omitempty"`
	// Sessions is the coding agent whose sessions are studied, or "" for all.
	Sessions string `json:"sessions,omitempty"`
	// Days is how far back to look.
	Days int `json:"days,omitempty"`
	// Model is what Claude Code investigates with. BudgetUSD is the limit for
	// each agent, and RunBudgetUSD for all of them in a run.
	Model        string  `json:"model,omitempty"`
	BudgetUSD    float64 `json:"budget_usd,omitempty"`
	RunBudgetUSD float64 `json:"run_budget_usd,omitempty"`
}

// Fixed is a finding that cot fixed. Its Fixed field says when.
type Fixed struct {
	Finding finding.Finding `json:"finding"`
	Receipt change.Receipt  `json:"receipt"`
}

// FixedIn returns what was fixed in a project directory, or "" for everywhere.
// A fix for all projects counts in each of them.
func (m *Memory) FixedIn(project string) []Fixed {
	var fixed []Fixed
	for _, f := range m.Fixed {
		if dir := f.Finding.Fix.Dir; project == "" || dir == "" || dir == project {
			fixed = append(fixed, f)
		}
	}
	return fixed
}

// Scope is what is known about a project, or all of them, over a number of days.
type Scope struct {
	// Areas holds the latest investigation of each area, by area ID.
	Areas   map[string]Investigation `json:"areas"`
	Verdict investigate.Verdict      `json:"verdict"`
	// Past holds findings that were not reported again but can be measured, to
	// notice when a behavior fades.
	Past map[string]finding.Finding `json:"past"`
	// History says how common each finding was over time, oldest first.
	History map[string][]Point `json:"history"`
}

// findingFormat changes when saved findings can no longer be used.
const findingFormat = 3 // since findings are challenged

// Usable reports whether an investigation took place and can still be used.
func (i Investigation) Usable() bool { return i.Format == findingFormat }

// Investigation is the result of studying one area.
type Investigation struct {
	// Format is that of the findings. Those in an old one are not used.
	Format int                `json:"format"`
	At     time.Time          `json:"at"`
	Result investigate.Result `json:"result"`
}

// Point is how common a finding was at one moment.
type Point struct {
	At time.Time `json:"at"`
	// Percent is the share of sessions it was seen in.
	Percent int `json:"percent"`
}

// Scope returns what is known about a project directory, or "" for all of
// them, over a number of days. An agent limits it to its sessions, and "" is all
// of them. It starts empty.
func (m *Memory) Scope(project string, days int, agent string) *Scope {
	key := fmt.Sprintf("%s:%d", project, days)
	if agent != "" {
		key += ":" + agent
	}
	s := m.Scopes[key]
	if s == nil {
		s = &Scope{}
		m.Scopes[key] = s
	}
	if s.Areas == nil {
		s.Areas = map[string]Investigation{}
	}
	if s.Past == nil {
		s.Past = map[string]finding.Finding{}
	}
	if s.History == nil {
		s.History = map[string][]Point{}
	}
	return s
}

// Replace records what is known about an area by now. A finding that is gone may
// still be measured, to tell when the behavior fades.
func (s *Scope) Replace(area string, at time.Time, result investigate.Result) {
	if last := s.Areas[area]; last.Usable() {
		for _, old := range last.Result.Findings {
			if finding.Find(result.Findings, old.ID) == nil && old.Measure != nil && old.Challenge.Established() {
				s.Past[old.ID] = old
			}
		}
	}
	s.Areas[area] = Investigation{Format: findingFormat, At: at, Result: result}
	for _, i := range s.Areas {
		for _, f := range i.Result.Findings {
			delete(s.Past, f.ID)
		}
	}
}

const (
	// pointEvery keeps one point a day, however often cot runs.
	pointEvery = 20 * time.Hour
	// trendAfter is the least time over which a change means anything.
	trendAfter = 7 * 24 * time.Hour
	maxPoints  = 60
)

// Track records how common a finding is now, and compares it with the oldest
// point that is still from the last two months or so.
func (s *Scope) Track(id string, now time.Time, percent int) *finding.Trend {
	points := s.History[id]
	if n := len(points); n > 0 && now.Sub(points[n-1].At) < pointEvery {
		points[n-1].Percent = percent
	} else {
		points = append(points, Point{now, percent})
	}
	points = points[max(0, len(points)-maxPoints):]
	s.History[id] = points
	if first := points[0]; now.Sub(first.At) >= trendAfter {
		return &finding.Trend{Since: first.At, Before: first.Percent, Now: percent}
	}
	return nil
}

// Store is where the memory is kept.
type Store struct {
	Path string
}

// Load reads the memory, which starts empty.
func (s Store) Load() (*Memory, error) {
	m := &Memory{Version: version}
	data, err := os.ReadFile(s.Path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, fmt.Errorf("read memory: %w", err)
	default:
		if err := json.Unmarshal(data, m); err != nil {
			return nil, fmt.Errorf("read memory: %s is damaged; move it away to start over: %w", s.Path, err)
		}
		if m.Version != version {
			return nil, fmt.Errorf("read memory: %s was written by another version of cot", s.Path)
		}
	}
	if m.Scopes == nil {
		m.Scopes = map[string]*Scope{}
	}
	if m.Dismissed == nil {
		m.Dismissed = map[string]time.Time{}
	}
	return m, nil
}

// Save writes the memory in one step, so that it is never half written. It
// holds quotes from sessions, so only its owner may read it.
func (s Store) Save(m *Memory) error {
	data, err := json.MarshalIndent(m, "", " ")
	if err != nil {
		return fmt.Errorf("save memory: %w", err)
	}
	dir := filepath.Dir(s.Path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("save memory: %w", err)
	}
	temp, err := os.CreateTemp(dir, "memory-*")
	if err != nil {
		return fmt.Errorf("save memory: %w", err)
	}
	defer func() { _ = os.Remove(temp.Name()) }()
	_, writeErr := temp.Write(data)
	if err := errors.Join(writeErr, temp.Close()); err != nil {
		return fmt.Errorf("save memory: %w", err)
	}
	if err := os.Rename(temp.Name(), s.Path); err != nil {
		return fmt.Errorf("save memory: %w", err)
	}
	return nil
}

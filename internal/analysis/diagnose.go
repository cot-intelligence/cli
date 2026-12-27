package analysis

import (
	"context"
	"os"
	"path/filepath"

	"github.com/cot-intelligence/cli/internal/buildinfo"
	"github.com/cot-intelligence/cli/internal/text"
)

// Diagnosis says what cot can read on a machine, and what it cannot.
type Diagnosis struct {
	Agents []AgentStatus `json:"agents"`
	Skills int           `json:"skills"`
	// Unreadable lists session files with a problem.
	Unreadable []Unreadable `json:"unreadable"`
	// Commands lists every cot on the PATH. The first one is the one that runs.
	Commands []string `json:"commands"`
}

// AgentStatus is what was found of one coding agent.
type AgentStatus struct {
	Name  string `json:"name"`
	Root  string `json:"root"`
	Files int    `json:"files"`
}

// Unreadable is a session file with a problem.
type Unreadable struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// Diagnose checks every installed agent, and the sessions of the last days.
func (m Machine) Diagnose(ctx context.Context, days int) (*Diagnosis, error) {
	d := &Diagnosis{Unreadable: []Unreadable{}, Commands: commandsNamed(buildinfo.Name, m.SearchPath)}
	for _, h := range m.Harnesses {
		source := h.Source
		refs, err := source.Discover(ctx)
		if err != nil {
			// The others still count. Loading them says what is wrong here.
			d.Agents = append(d.Agents, AgentStatus{source.Name(), source.Root(), 0})
			continue
		}
		d.Agents = append(d.Agents, AgentStatus{source.Name(), source.Root(), len(refs)})
	}
	skills, err := m.skills(func(string) bool { return true })
	if err != nil {
		return nil, err
	}
	d.Skills = len(skills)

	material, err := m.Load(ctx, days)
	if err != nil {
		return nil, err
	}
	for _, p := range material.loaded.Problems {
		d.Unreadable = append(d.Unreadable, Unreadable{p.Path, p.Err.Error()})
	}
	for _, s := range material.loaded.Sessions {
		if s.Unreadable > 0 {
			d.Unreadable = append(d.Unreadable, Unreadable{s.Path, text.Count(s.Unreadable, "line") + " could not be read"})
		}
	}
	return d, nil
}

// commandsNamed lists the executables with a name in a search path, in order.
func commandsNamed(name, searchPath string) []string {
	found := []string{}
	seen := map[string]bool{}
	for _, dir := range filepath.SplitList(searchPath) {
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		if err != nil || info.IsDir() || info.Mode().Perm()&0o111 == 0 || seen[path] {
			continue
		}
		seen[path] = true
		found = append(found, path)
	}
	return found
}

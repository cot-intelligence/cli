package analysis

import (
	"cmp"
	"context"
	"os"
	"slices"

	"github.com/cot-intelligence/cli/internal/agent"
	"github.com/cot-intelligence/cli/internal/session"
)

// Material is every session of a period. Reading it takes the time, so that a
// person can choose from it what to study without waiting again.
type Material struct {
	machine Machine
	days    int
	loaded  agent.Loaded
}

// Load reads the sessions of the last days.
func (m Machine) Load(ctx context.Context, days int) (*Material, error) {
	var sources []agent.Source
	for _, h := range m.Harnesses {
		sources = append(sources, h.Source)
	}
	loaded, err := agent.Load(ctx, sources, m.Now.AddDate(0, 0, -days), m.Reading)
	if err != nil {
		return nil, err
	}
	return &Material{m, days, loaded}, nil
}

// Days is how far back it goes.
func (m *Material) Days() int { return m.days }

// Here returns the project that cot was started in, or "" outside of one.
func (m *Material) Here() (string, error) { return m.machine.project(Scope{}) }

// Projects lists the projects that have sessions and still exist, the busiest
// first.
func (m *Material) Projects() []string {
	projects := slices.DeleteFunc(projectsOf(m.loaded.Sessions), func(dir string) bool {
		info, err := os.Stat(dir)
		return err != nil || !info.IsDir()
	})
	count := map[string]int{}
	for _, p := range projects {
		count[p] = m.Sessions(p, "")
	}
	slices.SortFunc(projects, func(a, b string) int { return cmp.Or(count[b]-count[a], cmp.Compare(a, b)) })
	return projects
}

// Sessions counts the conversations of a project and a coding agent. Either is
// "" for all of them.
func (m *Material) Sessions(project, agent string) int {
	return conversations(m.sessions(project, agent))
}

func (m *Material) sessions(project, agent string) []*session.Session {
	return slices.DeleteFunc(slices.Clone(m.loaded.Sessions), func(s *session.Session) bool {
		return project != "" && !within(project, s.Dir) || agent != "" && s.Agent != agent
	})
}

// conversations counts a session and its forks once.
func conversations(sessions []*session.Session) int {
	ids := map[string]bool{}
	for _, s := range sessions {
		ids[s.Conversation()] = true
	}
	return len(ids)
}

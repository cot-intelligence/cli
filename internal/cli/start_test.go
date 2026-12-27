package cli

import (
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/cot-intelligence/cli/internal/browse"
	"github.com/cot-intelligence/cli/internal/session"
)

// starts has a person make choices before cot starts, and start it or not.
func (m *machine) starts(choices map[string]string, yes bool, look func(browse.Start)) *int {
	asked := new(int)
	m.app.ask = func(_ io.Reader, _ io.Writer, s browse.Start) (bool, error) {
		*asked++
		for id, value := range choices {
			i := slices.IndexFunc(s.Rows(), func(r browse.Setting) bool { return r.ID == id })
			if !slices.Contains(s.Rows()[i].Values, value) {
				m.t.Fatalf("%s has no %q: %q", id, value, s.Rows()[i].Values)
			}
			s.Set(id, value)
		}
		if look != nil {
			look(s)
		}
		return yes, nil
	}
	return asked
}

func rows(s browse.Start) string {
	var values []string
	for _, r := range s.Rows() {
		values = append(values, r.Value)
	}
	return strings.Join(values, ", ")
}

func newStart(t *testing.T) (*machine, *watcher) {
	t.Helper()
	m := newMachine(t)
	m.addSession("c", m.project, now.AddDate(0, 0, -2), "git push --force claude-branch", 10)
	m.addSession("d", m.other, now.AddDate(0, 0, -2), "git push --force other-branch", 10)
	m.addOpenCode("git reset --hard open-branch", now.AddDate(0, 0, -1), "o")
	agent := &watcher{}
	m.install(agent, session.ClaudeCode, session.OpenCode)
	return m, agent
}

func TestStartChoosesWhatIsStudied(t *testing.T) {
	for _, tt := range []struct {
		name         string
		choices      map[string]string
		has, missing []string
		sessions     string
	}{
		{"as it is", nil, []string{"claude-branch", "open-branch"}, []string{"other-branch"}, "2 sessions"},
		{"everything", map[string]string{"project": allProjects}, []string{"claude-branch", "open-branch", "other-branch"}, nil, "3 sessions"},
		{"one agent", map[string]string{"sessions": session.OpenCode}, []string{"open-branch"}, []string{"claude-branch", "other-branch"}, "1 OpenCode session"},
		{"another project", map[string]string{"project": "OTHER"}, []string{"other-branch"}, []string{"claude-branch", "open-branch"}, "1 session"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, agent := newStart(t)
			choices := map[string]string{"harness": session.ClaudeCode}
			for id, value := range tt.choices {
				choices[id] = strings.Replace(value, "OTHER", projectName(m.other), 1)
			}
			m.starts(choices, true, func(s browse.Start) {
				if id, why := s.Missing(); why != "" {
					t.Errorf("%s: %s", id, why)
				}
			})
			extent := ""
			out := m.visit(func(c browse.Content) { extent = c.Extent })
			told := strings.Join(agent.told, "")
			wantContains(t, told, tt.has...)
			for _, s := range tt.missing {
				if strings.Contains(told, s) {
					t.Errorf("the agent was told of %s", s)
				}
			}
			if !strings.HasPrefix(extent, tt.sessions+",") || strings.Contains(out, "Yes or no?") {
				t.Errorf("extent %q, want %q, or it asked again: %s", extent, tt.sessions, out)
			}
		})
	}
}

// TestStartIsAYes: nothing is chosen for a person who never agreed, and only
// going on counts.
func TestStartIsAYes(t *testing.T) {
	m, agent := newStart(t)
	m.starts(nil, false, func(s browse.Start) {
		if id, _ := s.Missing(); id != "harness" || !strings.HasSuffix(rows(s), "All agents, ") {
			t.Errorf("missing %q of %s", id, rows(s))
		}
		s.Set("harness", session.OpenCode)
		wantContains(t, s.Means(), "2 sessions", "Start lets OpenCode read", "the provider acme (acme/big)", "$10")
	})
	opened := false
	m.visit(func(browse.Content) { opened = true })
	saved, err := m.app.memory.Load()
	if err != nil {
		t.Fatal(err)
	}
	if opened || len(agent.told) > 0 || len(saved.Agreed) > 0 || saved.Settings.Harness != "" {
		t.Errorf("leaving counted as a yes: opened %v, %+v", opened, saved)
	}

	m.starts(map[string]string{"harness": session.OpenCode}, true, nil)
	m.visit(func(browse.Content) {})
	if len(agent.told) == 0 {
		t.Error("no agent was started")
	}
	m.starts(nil, true, func(s browse.Start) { // the next time it is chosen already
		if id, why := s.Missing(); why != "" || !strings.HasSuffix(rows(s), session.OpenCode) {
			t.Errorf("missing %q of %s", id, rows(s))
		}
	})
	m.visit(func(browse.Content) {})
}

func TestStartWithQuickChecks(t *testing.T) {
	m, agent := newStart(t)
	m.starts(map[string]string{"harness": quickOnly}, true, func(s browse.Start) {
		wantContains(t, s.Means(), "Nothing leaves this machine")
	})
	m.visit(func(c browse.Content) {
		if len(c.Findings) == 0 {
			t.Error("the quick checks found nothing")
		}
	})
	if len(agent.told) > 0 {
		t.Error("an agent was started")
	}
}

// TestOptionsSkipTheStart: whoever types an option has chosen, and so has a script.
func TestOptionsSkipTheStart(t *testing.T) {
	m, _ := newStart(t)
	asked := m.starts(nil, false, nil)
	m.visit(func(browse.Content) {}, "--no-ai")
	m.visit(func(browse.Content) {}, "--global", "--no-ai")
	m.app.interactive = false
	wantContains(t, m.mustRun("--sessions", "opencode"), "1 OpenCode session", "--sessions opencode")
	m.mustRun()
	if *asked != 0 {
		t.Errorf("asked %d times", *asked)
	}
	if _, err := m.run("--sessions", "nope"); err == nil || !strings.Contains(err.Error(), "claude, opencode or all") {
		t.Errorf("err = %v", err)
	}
}

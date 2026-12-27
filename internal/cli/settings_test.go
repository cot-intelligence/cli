package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cot-intelligence/cli/internal/browse"
	"github.com/cot-intelligence/cli/internal/harness"
	"github.com/cot-intelligence/cli/internal/investigate"
	"github.com/cot-intelligence/cli/internal/session"
)

// visit starts cot for a person, who does something on the screen.
func (m *machine) visit(do func(browse.Content), args ...string) string {
	m.t.Helper()
	m.app.interactive = true
	m.app.browse = func(_ io.Reader, _ io.Writer, c browse.Content) error { do(c); return nil }
	return m.mustRun(args...)
}

func value(c browse.Content, id string) string {
	for _, s := range c.Settings() {
		if s.ID == id {
			return s.Value
		}
	}
	return "(missing)"
}

func TestSettingsAreKept(t *testing.T) {
	m := newMachine(t)
	m.addSession("new", m.project, now.AddDate(0, 0, -1), "git push --force", 10)
	m.addSession("old", m.project, now.AddDate(0, 0, -60), "git push --force", 10)
	m.install(&watcher{}, session.ClaudeCode)
	set := func(c browse.Content, id, to string) {
		t.Helper()
		if _, err := c.Set(id, to); err != nil {
			t.Fatal(err)
		}
	}
	m.visit(func(c browse.Content) {
		set(c, "days", "90 days")
		set(c, "model", "opus")
		set(c, "budget", "$2")
		if err := c.Hide("risky-command", true); err != nil {
			t.Fatal(err)
		}
		if got := value(c, "hidden"); got != "1 hidden" {
			t.Errorf("hidden: %s", got)
		}
	}, "--no-ai")
	m.visit(func(c browse.Content) {
		if !strings.Contains(c.Extent, "2 sessions, last 90 days") || len(c.Findings) != 0 {
			t.Errorf("got %s, %d findings", c.Extent, len(c.Findings))
		}
		if value(c, "model") != "opus" || value(c, "budget") != "$2" {
			t.Error("the settings are gone")
		}
		set(c, "hidden", "show again")
	}, "--no-ai")
	m.visit(func(c browse.Content) {
		if len(c.Findings) != 1 {
			t.Error("the finding is still hidden")
		}
	}, "--no-ai")

	// A flag counts for one run, and other commands follow the settings too.
	m.visit(func(c browse.Content) {
		if !strings.Contains(c.Extent, "last 7 days") {
			t.Errorf("the flag was ignored: %s", c.Extent)
		}
	}, "--no-ai", "--since", "7d")
	wantContains(t, m.mustRun("show", "risky-command"), "2 sessions, last 90 days")
}

func TestInvestigationSettings(t *testing.T) {
	m := newMachine(t)
	m.addSession("a", m.project, now.AddDate(0, 0, -1), "git push --force", 10)
	agent := &watcher{}
	used := m.install(agent, session.ClaudeCode)
	m.visit(func(c browse.Content) {
		for _, s := range [][2]string{{"harness", session.ClaudeCode}, {"model", "haiku"}, {"budget", "$0.50"}} {
			if _, err := c.Set(s[0], s[1]); err != nil {
				t.Fatal(err)
			}
		}
	}, "--no-ai")
	// Saying yes there means that cot does not ask again.
	out := m.visit(func(browse.Content) {})
	if strings.Contains(out, "Yes or no?") || used.Model != "haiku" || used.BudgetUSD != 0.5 {
		t.Errorf("asked again, or used %+v:\n%s", used, out)
	}

	m.visit(func(c browse.Content) {
		if _, err := c.Set("harness", "off"); err != nil {
			t.Fatal(err)
		}
	}, "--no-ai")
	agent.told = nil
	m.visit(func(c browse.Content) {
		if !strings.Contains(c.Note, "off") || value(c, "harness") != "off" {
			t.Errorf("note: %s", c.Note)
		}
	})
	if len(agent.told) > 0 {
		t.Error("agents were started although that is off")
	}
	m.visit(func(browse.Content) {}, "--ai")
	if len(agent.told) == 0 {
		t.Error("--ai does not count for one run")
	}
}

// TestAnyHarnessStudiesAllSessions: whichever one is chosen gets the sessions of
// every coding agent, and the person is told so.
func TestAnyHarnessStudiesAllSessions(t *testing.T) {
	m := newMachine(t)
	m.addSession("c", m.project, now.AddDate(0, 0, -2), "git push --force claude-branch", 10)
	m.addOpenCode("git reset --hard open-branch", now.AddDate(0, 0, -1), "o")
	// A harness that cot does not know yet. It needs no change anywhere else.
	other := m.app.machine.Harnesses[1]
	other.ID, other.Name = "other", "Other"
	other.Source, other.Skills = harness.OpenCode("", "", "").Source, nil
	other.Models = func(context.Context) []string { return []string{"x/new"} }
	other.Provider = func(string) string { return "Somebody" }
	m.app.machine.Harnesses = append(m.app.machine.Harnesses, other)
	agent := &watcher{}
	used := m.install(agent, session.ClaudeCode, session.OpenCode, "Other")

	for _, tt := range []struct{ name, model, provider string }{
		{session.ClaudeCode, "sonnet", "Anthropic"}, {session.OpenCode, "acme/big", "acme"}, {"Other", "x/new", "Somebody"},
	} {
		m.visit(func(c browse.Content) {
			s := c.Settings()[0]
			if got := strings.Join(s.Values, ", "); got != "Claude Code, OpenCode, Other, off" {
				t.Errorf("choices: %s", got)
			}
			// Who gets to see what is said before the choice.
			wantContains(t, s.About, "studies your sessions", tt.provider+" ("+tt.model+")")
			if _, err := c.Set("harness", tt.name); err != nil {
				t.Fatal(err)
			}
		}, "--no-ai")
		agent.told = nil
		out := m.visit(func(browse.Content) {})
		told := strings.Join(agent.told, "")
		if used.Model != tt.model || strings.Contains(out, "Yes or no?") || !strings.Contains(told, "claude-branch") || !strings.Contains(told, "open-branch") {
			t.Errorf("%s: used %+v, told\n%s\n%s", tt.name, used, told, out)
		}
	}
}

func TestHarnessOfOneRun(t *testing.T) {
	m := newMachine(t)
	m.addOpenCode("git push --force", now.AddDate(0, 0, -1), "o")
	agent := &watcher{}
	used := m.install(agent, session.ClaudeCode, session.OpenCode)
	m.mustRun("--ai", "--harness", "opencode")
	if used.Model != "acme/big" || len(agent.told) == 0 {
		t.Errorf("used %+v", used)
	}
	m.mustRun("--ai")
	if used.Model != "sonnet" {
		t.Errorf("the flag was kept: %+v", used)
	}
	if _, err := m.run("--ai", "--harness", "nope"); err == nil || !strings.Contains(err.Error(), "claude or opencode") {
		t.Errorf("err = %v", err)
	}
	if _, err := m.run("--ai", "--harness", "opencode", "--model", "sonnet"); err == nil || !strings.Contains(err.Error(), "provider/model") {
		t.Errorf("err = %v", err)
	}
}

// TestEachHarnessNeedsAYes: another harness is another AI provider.
func TestEachHarnessNeedsAYes(t *testing.T) {
	m := newMachine(t)
	m.addSession("c", m.project, now.AddDate(0, 0, -2), "ls", 10)
	m.addOpenCode("git push --force", now.AddDate(0, 0, -1), "o")
	agent := &watcher{}
	m.install(agent, session.ClaudeCode, session.OpenCode)
	ask := func(answer string, args ...string) string {
		m.app.stdin = strings.NewReader(answer)
		agent.told = nil
		return m.visit(func(browse.Content) {}, args...)
	}
	wantContains(t, ask("n\n"), "May Claude Code read", "from Claude Code and OpenCode", "Anthropic")
	if len(agent.told) > 0 {
		t.Fatal("an agent was started without a yes")
	}
	ask("y\n")
	wantContains(t, ask("n\n", "--harness", "opencode"), "May OpenCode read", "the provider", "(acme/big)")
	if len(agent.told) > 0 {
		t.Error("the yes to one harness counted for another")
	}
	if out := ask(""); strings.Contains(out, "Yes or no?") || len(agent.told) == 0 {
		t.Error("the yes was not kept")
	}
}

// TestOneHeader: the question and the progress after it are one page.
func TestOneHeader(t *testing.T) {
	m := newMachine(t)
	m.addSession("c", m.project, now.AddDate(0, 0, -2), "ls", 10)
	m.install(&watcher{}, session.ClaudeCode)
	m.app.interactive = true
	m.app.browse = func(io.Reader, io.Writer, browse.Content) error { return nil }
	run := func(answer string) string {
		m.app.stdin = strings.NewReader(answer)
		var both bytes.Buffer
		if err := run(t.Context(), m.app, []string{"--since", "30d"}, &both, &both); err != nil {
			t.Fatal(err)
		}
		return both.String()
	}
	for _, answer := range []string{"y\n", ""} { // the second time it does not ask
		out := run(answer)
		wantContains(t, out, "is taking a look")
		if strings.Count(out, "cot.   ") != 1 || strings.Count(strings.Join(strings.Fields(out), " "), "of usage") != 1 {
			t.Errorf("a header or a notice is there twice, or not at all:\n%s", out)
		}
	}
}

// TestFewAreasAreExplained: only what is due is studied, and cot says so.
func TestFewAreasAreExplained(t *testing.T) {
	m, _ := newInvestigated(t)
	m.mustRun("--ai")
	saved, err := m.app.memory.Load()
	if err != nil {
		t.Fatal(err)
	}
	delete(saved.Scope(m.project, defaultDays, "").Areas, "cost")
	if err := m.app.memory.Save(saved); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if err := run(t.Context(), m.app, []string{"--ai"}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	wantContains(t, stderr.String(), "1 of 8 areas, the others are up to date")
}

// TestAnOldYes was only for the sessions of one agent, so it is asked again.
func TestAnOldYes(t *testing.T) {
	m := newMachine(t)
	m.addSession("c", m.project, now.AddDate(0, 0, -2), "ls", 10)
	m.install(&watcher{}, session.ClaudeCode)
	if err := os.WriteFile(m.app.memory.Path, []byte(`{"version":1,"agreed":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	wantContains(t, m.visit(func(browse.Content) {}), "May Claude Code read")
}

// smallPlan finds nothing, and is used up after some agents.
type smallPlan struct {
	allows, runs, now, most int
	mu                      sync.Mutex
	areas                   []string
}

func (p *smallPlan) Run(_ context.Context, task investigate.Task) (investigate.Reply, error) {
	p.mu.Lock()
	p.runs++
	p.now++
	p.most = max(p.most, p.now)
	used := p.runs > p.allows
	if !used {
		name, _, _ := strings.Cut(task.Prompt, ".")
		p.areas = append(p.areas, name)
	}
	p.mu.Unlock()
	time.Sleep(5 * time.Millisecond) // long enough to meet another one
	p.mu.Lock()
	defer p.mu.Unlock()
	p.now--
	if used {
		return investigate.Reply{CostUSD: 0.1, Tokens: 50}, fmt.Errorf("%w (until 3am)", investigate.ErrPlanLimit)
	}
	return investigate.Reply{Output: json.RawMessage(`{"findings":[],"rejected_leads":[]}`), CostUSD: 0.3, Tokens: 1000}, nil
}

// TestSmallPlan: OpenCode goes area by area, so that a plan that runs out
// leaves something behind, and the next start goes on from there.
func TestSmallPlan(t *testing.T) {
	m := newMachine(t)
	m.addOpenCode("ls", now.AddDate(0, 0, -1), "o")
	plan := &smallPlan{allows: 3}
	m.install(plan, session.OpenCode)
	m.visit(func(c browse.Content) {
		if _, err := c.Set("harness", session.OpenCode); err != nil {
			t.Fatal(err)
		}
		if got := value(c, "run-budget"); got != "$10" {
			t.Errorf("limit for a run: %s", got)
		}
	}, "--no-ai")

	var note string
	m.visit(func(c browse.Content) { note = c.Note })
	if plan.runs != 4 || plan.most != 1 {
		t.Errorf("%d agents, %d at once", plan.runs, plan.most)
	}
	wantContains(t, note, "until 3am", "5 of 8 areas are not done", "go on with them", "$1.00 at API prices (3,050 tokens)")
	if strings.Contains(note, "Not investigated") {
		t.Errorf("told twice: %s", note)
	}

	plan.allows, plan.runs = 100, 0
	m.visit(func(c browse.Content) { note = c.Note })
	if plan.runs != 5 || len(plan.areas) != 8 {
		t.Errorf("the second start studied %d areas: %q", plan.runs, plan.areas)
	}
	if strings.Contains(note, "Stopped early") {
		t.Errorf("note: %s", note)
	}

	// The limit of a run stops it as well, before an agent is cut off.
	plan.runs = 0
	m.visit(func(c browse.Content) { note = c.Note }, "--fresh", "--run-budget", "1.5")
	if plan.runs != 2 {
		t.Errorf("%d agents for $1.50, with up to $1 each", plan.runs)
	}
	wantContains(t, note, "the limit for this run is reached", "found there earlier still counts")
}

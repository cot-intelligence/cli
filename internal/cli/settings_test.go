package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cot-intelligence/cli/internal/browse"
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
	set := func(c browse.Content, id, to string) {
		t.Helper()
		if _, err := c.Set(id, to); err != nil {
			t.Fatal(err)
		}
	}
	m.visit(func(c browse.Content) {
		if got := value(c, "opencode"); got != "(missing)" {
			t.Errorf("a setting for OpenCode without OpenCode: %s", got)
		}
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
	started := 0
	var used options
	m.app.runner = func(_ string, o *options) investigate.Runner {
		used = *o
		return &watcher{}
	}
	m.visit(func(c browse.Content) {
		for _, s := range [][2]string{{"investigator", "Claude Code"}, {"model", "haiku"}, {"budget", "$0.50"}} {
			if _, err := c.Set(s[0], s[1]); err != nil {
				t.Fatal(err)
			}
		}
	}, "--no-ai")
	// Saying yes there means that cot does not ask again.
	out := m.visit(func(browse.Content) { started++ })
	if strings.Contains(out, "Yes or no?") || used.model != "haiku" || used.budget != 0.5 {
		t.Errorf("asked again, or used %+v:\n%s", used, out)
	}

	m.visit(func(c browse.Content) {
		if _, err := c.Set("investigator", "off"); err != nil {
			t.Fatal(err)
		}
	}, "--no-ai")
	used = options{}
	m.visit(func(c browse.Content) {
		if !strings.Contains(c.Note, "off") || value(c, "investigator") != "off" {
			t.Errorf("note: %s", c.Note)
		}
	})
	if used.model != "" {
		t.Error("agents were started although that is off")
	}
	m.visit(func(browse.Content) {}, "--ai")
	if used.model == "" {
		t.Error("--ai does not count for one run")
	}
}

func TestInvestigateUsingOpenCode(t *testing.T) {
	m := newMachine(t)
	m.addSession("c", m.project, now.AddDate(0, 0, -2), "git push --force", 10)
	m.app.installed = func(string) bool { return true }
	var used options
	agent := &watcher{}
	m.app.runner = func(_ string, o *options) investigate.Runner {
		used = *o
		return agent
	}
	choices := func(c browse.Content) string {
		return strings.Join(c.Settings()[0].Values, ", ")
	}
	m.visit(func(c browse.Content) {
		if got := choices(c); got != "Claude Code, off" {
			t.Errorf("OpenCode was never used, but the choices are %s", got)
		}
	}, "--no-ai")

	m.addOpenCode("git reset --hard private-branch", now.AddDate(0, 0, -1), "o")
	m.visit(func(c browse.Content) {
		if got := choices(c); got != "Claude Code, OpenCode, off" {
			t.Errorf("choices: %s", got)
		}
		// Who gets to see the sessions is said before the choice.
		wantContains(t, c.Settings()[0].About, "acme/big", "also those of Claude Code")
		if _, err := c.Set("investigator", "OpenCode"); err != nil {
			t.Fatal(err)
		}
		if value(c, "model") != "acme/big" || value(c, "opencode") != "(missing)" {
			t.Errorf("model %s", value(c, "model"))
		}
	}, "--no-ai")
	out := m.visit(func(browse.Content) {})
	if used.investigator != session.OpenCode || used.model != "acme/big" || strings.Contains(out, "Yes or no?") {
		t.Errorf("used %+v\n%s", used, out)
	}
	if told := strings.Join(agent.told, ""); !strings.Contains(told, "private-branch") || !strings.Contains(told, "git push --force") {
		t.Error("it did not get to see all sessions")
	}
	if _, err := m.run("--ai", "--model", "sonnet"); err == nil || !strings.Contains(err.Error(), "provider/model") {
		t.Errorf("a Claude model was accepted: %v", err)
	}
}

func TestOnlyOpenCodeInstalled(t *testing.T) {
	m := newMachine(t)
	m.addOpenCode("git push --force", now.AddDate(0, 0, -1), "o")
	m.app.installed = func(agent string) bool { return agent == session.OpenCode }
	agent := &watcher{}
	m.app.runner = func(string, *options) investigate.Runner { return agent }

	// From a script nobody can agree to who gets to see the sessions.
	wantContains(t, m.mustRun("--ai"), "to agree that OpenCode")
	m.app.stdin = strings.NewReader("n\n")
	wantContains(t, m.visit(func(browse.Content) {}), "May OpenCode read", "acme/big")
	if len(agent.told) > 0 {
		t.Fatal("an agent was started without a yes")
	}
	m.app.stdin = strings.NewReader("y\n")
	m.visit(func(c browse.Content) {
		if value(c, "investigator") != session.OpenCode || value(c, "model") != "acme/big" {
			t.Error("the yes was not kept")
		}
	})
	if len(agent.told) == 0 {
		t.Error("no agent was started after a yes")
	}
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
	m.app.installed = func(string) bool { return true }
	plan := &smallPlan{allows: 3}
	m.app.runner = func(string, *options) investigate.Runner { return plan }
	m.visit(func(c browse.Content) {
		if _, err := c.Set("investigator", session.OpenCode); err != nil {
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

func TestSuggestedModel(t *testing.T) {
	for _, tt := range []struct {
		used []string
		want string
	}{
		{nil, ""},
		{[]string{"acme/big", "opencode-go/glm-5.3"}, "acme/big"},
		{[]string{"opencode-go/glm-5.4", "opencode-go/glm-5.3"}, "opencode-go/glm-5.3"},
		{[]string{"opencode-go/glm-5.4"}, "opencode-go/glm-5.4"},
	} {
		if got := suggested(tt.used); got != tt.want {
			t.Errorf("%q: got %q", tt.used, got)
		}
	}
}

// TestWarnsAboutSmallPlans: who starts OpenCode knows what it can use up.
func TestWarnsAboutSmallPlans(t *testing.T) {
	said := func(investigator string) string {
		var b strings.Builder
		o := &options{investigator: investigator, model: "acme/big", budget: defaultBudget, runBudget: defaultRunBudget}
		if err := warn(&b, o, o.pace()); err != nil {
			t.Fatal(err)
		}
		return strings.Join(strings.Fields(b.String()), " ")
	}
	wantContains(t, said(session.OpenCode), "acme/big", "stops at about $10", "small plan can run out")
	if got := said(session.ClaudeCode); got != "" {
		t.Errorf("Claude Code: %s", got)
	}
}

func TestWhoseSessions(t *testing.T) {
	m := newMachine(t)
	m.addSession("c", m.project, now.AddDate(0, 0, -2), "git push --force claude-branch", 10)
	m.visit(func(c browse.Content) {
		if value(c, "sessions") != "(missing)" {
			t.Error("there is nothing to choose without OpenCode")
		}
	}, "--no-ai")
	m.addOpenCode("git reset --hard open-branch", now.AddDate(0, 0, -1), "o")
	m.app.installed = func(string) bool { return true }
	agent := &watcher{}
	var started agentName
	m.app.runner = func(_ string, o *options) investigate.Runner {
		started = o.sessions
		return agent
	}

	for _, tt := range []struct{ choose, extent, sees, not string }{
		{"OpenCode", "1 OpenCode session,", "open-branch", "claude-branch"},
		{"Claude Code", "1 Claude Code session,", "claude-branch", "open-branch"},
		{"all", "2 sessions,", "open-branch", "nothing is left out"},
	} {
		m.visit(func(c browse.Content) {
			for _, s := range [][2]string{{"investigator", "OpenCode"}, {"sessions", tt.choose}} {
				if _, err := c.Set(s[0], s[1]); err != nil {
					t.Fatal(err)
				}
			}
		}, "--no-ai", "--sessions", "all")
		agent.told = nil
		m.visit(func(c browse.Content) {
			if !strings.HasPrefix(c.Extent, tt.extent) || value(c, "sessions") != tt.choose {
				t.Errorf("%s: extent %s", tt.choose, c.Extent)
			}
		})
		told := strings.Join(agent.told, "")
		if !strings.Contains(told, tt.sees) || strings.Contains(told, tt.not) {
			t.Errorf("%s: the agent was told\n%s", tt.choose, told)
		}
		if started.String() != map[string]string{"OpenCode": "opencode", "Claude Code": "claude", "all": "all"}[tt.choose] {
			t.Errorf("%s: its tools serve %s", tt.choose, started.String())
		}
	}
	if _, err := m.run("--sessions", "cursor"); err == nil {
		t.Error("an unknown agent was accepted")
	}
}

// TestOnlyOpenCodeSessionsNeedAYes: choosing them for study does not let Claude
// Code read them.
func TestOnlyOpenCodeSessionsNeedAYes(t *testing.T) {
	m := newMachine(t)
	m.addSession("c", m.project, now.AddDate(0, 0, -2), "ls", 10)
	m.addOpenCode("git reset --hard open-branch", now.AddDate(0, 0, -1), "o")
	agent := &watcher{}
	m.app.runner = func(string, *options) investigate.Runner { return agent }
	m.app.stdin = strings.NewReader("y\nn\n")
	var note string
	m.visit(func(c browse.Content) { note = c.Note }, "--sessions", "opencode")
	if len(agent.told) > 0 {
		t.Error("Claude Code was started")
	}
	wantContains(t, note, "may not read your OpenCode sessions")
}

func TestNoSessionsOfThatAgent(t *testing.T) {
	m := newMachine(t)
	m.addSession("c", m.project, now.AddDate(0, 0, -2), "ls", 10)
	wantContains(t, m.mustRun("--no-ai", "--sessions", "opencode"), "No OpenCode sessions here yet", "--sessions all")
}

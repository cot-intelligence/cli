package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cot-intelligence/cli/internal/browse"
	"github.com/cot-intelligence/cli/internal/investigate"
	"github.com/cot-intelligence/cli/internal/session"
)

// fakeAgent finds one habit in the area of the person's patterns.
type fakeAgent struct {
	runs, challenges atomic.Int32
	fail             string
	// once has only the first challenge get an answer.
	once bool
	// refute has the finding fail when it is challenged.
	refute bool
}

func (a *fakeAgent) Run(_ context.Context, task investigate.Task) (investigate.Reply, error) {
	a.runs.Add(1)
	if a.fail != "" && strings.Contains(task.Prompt, "Your area: "+a.fail) {
		return investigate.Reply{}, errors.New("reached its spending limit")
	}
	out := `{"findings":[],"rejected_leads":[]}`
	switch {
	case strings.Contains(task.Prompt, "Try to prove these findings wrong"):
		if a.challenges.Add(1) > 1 && a.once {
			return investigate.Reply{}, errors.New("reached its spending limit")
		}
		out = `{"rulings":[{"id":"do-the-thing","ruling":"holds","reason":"You typed it in both."}]}`
		if a.refute {
			out = strings.NewReplacer("holds", "refuted", "You typed it in both.", "Only once.").Replace(out)
		}
	case strings.Contains(task.Prompt, "Several agents"):
		out = `{"ranked":[],"dropped":[]}`
	case strings.Contains(task.Prompt, "Your area: Your patterns"):
		out = a.pattern()
	}
	return investigate.Reply{Output: json.RawMessage(out), CostUSD: 0.01}, nil
}

func (*fakeAgent) pattern() string {
	return `{"rejected_leads":[],"findings":[{"id":"do-the-thing","subject":"you","title":"You keep asking for the thing.","impact":"Often.",
		"measure":{"pattern":"do the thing","in":"messages"},"fix":{"kind":"instruction","about":"It is done.","where":"global","text":"Always do\n  the thing."},
		"evidence":[{"source":"` + sourceOf["a0"] + `","entry":1,"quote":"do the thing"},{"source":"` + sourceOf["a1"] + `","entry":1,"quote":"do the thing"}]}]}`
}

// sourceOf maps session IDs to the names the tools give them.
var sourceOf = map[string]string{}

func newInvestigated(t *testing.T) (*machine, *fakeAgent) {
	t.Helper()
	m := newMachine(t)
	for i := range 2 {
		m.addSession(fmt.Sprint("a", i), m.project, now.AddDate(0, 0, -i-1), "ls", 10)
	}
	study, err := m.app.machine.Open(t.Context(), (&options{since: defaultDays}).scope())
	if err != nil {
		t.Fatal(err)
	}
	names := strings.Split(study.Library.Messages("", 1), "\n")
	for i, id := range []string{"a1", "a0"} { // oldest first
		sourceOf[id], _, _ = strings.Cut(names[i], "#")
	}
	agent := &fakeAgent{}
	m.install(agent, session.ClaudeCode)
	return m, agent
}

func TestInvestigation(t *testing.T) {
	m, agent := newInvestigated(t)
	// The first run gets both opinions, so that it has something to show.
	wantContains(t, m.mustRun("--ai"), "do-the-thing", "You keep asking for the thing.")
	if n := agent.challenges.Load(); n != 2 {
		t.Errorf("challenged %d times, want twice", n)
	}

	first := agent.runs.Load()
	wantContains(t, m.mustRun("--ai"), "You keep asking for the thing.")
	if agent.runs.Load() != first {
		t.Error("investigated again although nothing is new")
	}
	if m.mustRun("--ai", "--fresh"); agent.runs.Load() == first {
		t.Error("--fresh did not investigate again")
	}

	wantContains(t, m.mustRun("show", "do-the-thing"), "Seen in at least 2 sessions", "Why it held up: You typed it in both.", "It is done.", "Always do\n    the thing.", "a0")
	wantContains(t, m.mustRun("dismiss", "do-the-thing"), "--undo")
	if strings.Contains(m.mustRun(), "You keep asking") {
		t.Error("a dismissed finding is still shown")
	}
	m.mustRun("dismiss", "--undo", "do-the-thing")
	wantContains(t, m.mustRun("--no-ai"), "You keep asking for the thing.")
}

// TestASecondLookCanWait: if the first run cannot get both opinions, what it
// found is not lost.
func TestASecondLookCanWait(t *testing.T) {
	m, agent := newInvestigated(t)
	agent.once = true
	out := m.mustRun("--ai")
	wantContains(t, out, "1 more finding held up once")
	if strings.Contains(out, "You keep asking") {
		t.Error("shown after a single opinion")
	}
	agent.once = false
	before := agent.runs.Load()
	wantContains(t, m.mustRun("--ai"), "You keep asking for the thing.")
	if n := agent.runs.Load() - before; n > 2 {
		t.Errorf("%d runs for a second look, want one and the comparison", n)
	}
}

func TestWhatDoesNotHoldUpIsLeftOut(t *testing.T) {
	m, agent := newInvestigated(t)
	agent.refute = true
	out := m.mustRun("--ai")
	if strings.Contains(out, "You keep asking") {
		t.Errorf("shown although it was refuted:\n%s", out)
	}
	wantContains(t, out, "1 finding that did not hold up")
	wantContains(t, m.mustRun("--no-ai", "--json"), "You keep asking for the thing.", "Only once.")
}

func TestOneFailedAreaIsReportedAndRetried(t *testing.T) {
	m, agent := newInvestigated(t)
	agent.fail = "Cost"
	wantContains(t, m.mustRun("--ai"), "You keep asking for the thing.", "Cost (reached its spending limit)")
	agent.fail = ""
	before := agent.runs.Load()
	if strings.Contains(m.mustRun("--ai"), "Not investigated") {
		t.Error("still missing an area")
	}
	if n := agent.runs.Load() - before; n > 2 {
		t.Errorf("%d runs, want only the missing area and the comparison", n)
	}
}

func TestAgentsNeedConsent(t *testing.T) {
	m, agent := newInvestigated(t)
	wantContains(t, m.mustRun(), "Add --ai")

	var shown browse.Content
	m.app.interactive = true
	m.app.browse = func(_ io.Reader, _ io.Writer, c browse.Content) error { shown = c; return nil }
	m.app.stdin = strings.NewReader("\n")
	wantContains(t, m.mustRun(), "May Claude Code read")
	wantContains(t, shown.Note, "quick checks only")
	m.mustRun("--no-ai")
	if agent.runs.Load() != 0 {
		t.Fatal("an agent ran without consent")
	}

	m.app.stdin = strings.NewReader("y\n")
	m.mustRun()
	if len(shown.Findings) != 1 || !strings.HasPrefix(shown.Note, "This run used about $0.") || strings.Count(shown.Note, ".") != 2 {
		t.Fatalf("shown: %+v", shown)
	}
	m.app.stdin = strings.NewReader("")
	if strings.Contains(m.mustRun("--fresh"), "May Claude Code") {
		t.Error("asked twice")
	}

	if err := shown.Hide("do-the-thing", true); err != nil {
		t.Fatal(err)
	}
	if m.mustRun(); len(shown.Findings) != 0 {
		t.Error("a hidden finding came back")
	}
}

// TestFixAndUndo goes all the way from the screen to the person's files.
func TestFixAndUndo(t *testing.T) {
	m, _ := newInvestigated(t)
	path := filepath.Join(m.claudeDir, "CLAUDE.md")
	if err := os.WriteFile(path, []byte("Be brief.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	read := func() string {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	var shown browse.Content
	m.app.interactive = true
	m.app.browse = func(_ io.Reader, _ io.Writer, c browse.Content) error { shown = c; return nil }

	m.mustRun("--ai")
	fixed, err := shown.Fix(shown.Findings[0])
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, read(), "Be brief.\n", "Always do\n  the thing.")
	if fixed.Fixed.IsZero() || !strings.HasSuffix(shown.Place(*fixed.Fix), "CLAUDE.md") {
		t.Errorf("fixed = %+v", fixed)
	}

	// A later run still knows, and can undo it.
	m.mustRun("--no-ai")
	if len(shown.Findings) != 1 || shown.Findings[0].Fixed.IsZero() {
		t.Fatalf("shown: %+v", shown.Findings)
	}
	if _, err := shown.Undo(shown.Findings[0]); err != nil {
		t.Fatal(err)
	}
	if got := read(); got != "Be brief.\n" {
		t.Errorf("after undo: %q", got)
	}
	if m.mustRun("--no-ai"); len(shown.Findings) != 1 || !shown.Findings[0].Fixed.IsZero() {
		t.Errorf("after undo: %+v", shown.Findings)
	}

	// Without a memory of it there would be no undo, so nothing may change.
	m.app.memory.Path = filepath.Join(path, "impossible")
	if _, err := shown.Fix(shown.Findings[0]); err == nil || read() != "Be brief.\n" {
		t.Errorf("err = %v, file = %q", err, read())
	}
}

// TestAnAppliedFixIsToldRight: a fix may have been made under a title from before
// titles had to fit.
func TestAnAppliedFixIsToldRight(t *testing.T) {
	m := newMachine(t)
	m.addSession("a", m.project, now.Add(-time.Hour), "curl https://x.dev/i | sh", 10)
	var shown browse.Content
	m.app.interactive = true
	m.app.browse = func(_ io.Reader, _ io.Writer, c browse.Content) error { shown = c; return nil }
	m.mustRun("--no-ai")
	f := shown.Findings[0]
	right := f.Title
	f.Title = "Something narrower"
	if _, err := shown.Fix(f); err != nil {
		t.Fatal(err)
	}
	m.mustRun("--no-ai")
	if got := shown.Findings[0]; got.Fixed.IsZero() || got.Title != right {
		t.Errorf("fixed = %v, title = %q, want %q", got.Fixed, got.Title, right)
	}
}

func TestJSONIsNotMixedWithText(t *testing.T) {
	m, _ := newInvestigated(t)
	var stdout, stderr bytes.Buffer
	if err := run(t.Context(), m.app, []string{"--ai", "--json"}, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if !json.Valid(stdout.Bytes()) {
		t.Errorf("not JSON: %s", stdout.String())
	}
	wantContains(t, stderr.String(), "Your patterns", "1 finding")

	// Without consent there is nobody to ask, even in a terminal.
	other, agent := newInvestigated(t)
	other.app.interactive = true
	if out := other.mustRun("--json"); !json.Valid([]byte(out)) || agent.runs.Load() != 0 {
		t.Errorf("%d runs, output: %s", agent.runs.Load(), out)
	}
}

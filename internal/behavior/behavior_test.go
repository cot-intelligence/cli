package behavior_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/cot-intelligence/cli/internal/behavior"
	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/session"
)

func prompt(text string) session.Event { return session.Event{Kind: session.Prompt, Text: text} }

func reply() session.Event { return session.Event{Kind: session.Reply, Text: "Done."} }

func call(op session.Op, target string, outcome session.Outcome, edited ...string) session.Event {
	var id uint64
	for _, b := range []byte(target) {
		id = id*31 + uint64(b)
	}
	return session.Event{Kind: session.Tool, Call: &session.Call{
		Tool: "Tool", Op: op, Target: target, Fingerprint: id, Outcome: outcome, OutputChars: 1, Edited: edited,
	}}
}

func ran(command string) session.Event { return call(session.OpRun, command, session.Succeeded) }

func failed(command string) session.Event { return call(session.OpRun, command, session.Failed) }

func edit(file string) session.Event { return call(session.OpEdit, file, session.Succeeded, file) }

// many repeats the same events in n separate sessions.
func many(n int, events ...session.Event) behavior.Input {
	var in behavior.Input
	for i := range n {
		in.Sessions = append(in.Sessions, &session.Session{ID: fmt.Sprint(i), Events: events})
	}
	return in
}

// find returns the finding with an ID, or an empty one.
func find(id string, in behavior.Input) finding.Finding {
	for _, f := range behavior.Analyze(in) {
		if f.ID == id {
			return f
		}
	}
	return finding.Finding{}
}

func details(id string, in behavior.Input) []string {
	var out []string
	for _, e := range find(id, in).Evidence {
		out = append(out, e.Detail)
	}
	return out
}

// seen returns what is reported about one session with these events. A habit
// takes several sessions, so it adds copies and looks at the first.
func seen(id string, events ...session.Event) []string {
	var out []string
	for _, e := range find(id, many(3, events...)).Evidence {
		if e.SessionID == "0" {
			out = append(out, e.Detail)
		}
	}
	return out
}

func TestAnalyze(t *testing.T) {
	long := ran("git log")
	long.Call.OutputChars = 50_000
	compaction := session.Event{Kind: session.Compaction, DroppedTokens: 1000}

	in := many(3, long, compaction)
	in.Sessions = append(in.Sessions, &session.Session{ID: "x", Events: []session.Event{long, ran("cat .env")}})
	var got []string
	for _, f := range behavior.Analyze(in) {
		got = append(got, fmt.Sprintf("%s:%d", f.ID, f.Sessions))
	}
	want := "secret-read:1 overlong-session:3 long-output:4"
	if strings.Join(got, " ") != want {
		t.Errorf("got %v, want security first, then what matters most: %s", got, want)
	}
	if got := behavior.Analyze(many(2, long, compaction)); len(got) != 0 {
		t.Errorf("reported a habit after two sessions: %v", got)
	}
}

func TestFindingsHideSecrets(t *testing.T) {
	const token = "ghp_abcdefghijklmnopqrstuvwxyz0123456789"
	long := ran("./" + token + " --verbose")
	long.Call.OutputChars = 50_000
	findings := behavior.Analyze(many(3, long, prompt("please deploy this with "+token)))
	if len(findings) != 2 {
		t.Fatalf("got %d findings, want long-output and repeated-request", len(findings))
	}
	for _, f := range findings {
		if strings.Contains(fmt.Sprintf("%+v", f), token) {
			t.Errorf("%s shows a secret: %+v", f.ID, f)
		}
	}
}

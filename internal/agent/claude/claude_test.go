package claude

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cot-intelligence/cli/internal/agent"
	"github.com/cot-intelligence/cli/internal/session"
)

func read(t *testing.T, path string, since time.Time) *session.Session {
	t.Helper()
	s, err := New("").Read(t.Context(), agent.Ref{Path: path}, since)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRead(t *testing.T) {
	s := read(t, "testdata/session.jsonl", time.Time{})

	if s.ID != "session" || s.Dir != "/work/app" || s.Subagent {
		t.Errorf("ID = %q, Dir = %q, Subagent = %v", s.ID, s.Dir, s.Subagent)
	}
	if s.Unreadable != 1 {
		t.Errorf("Unreadable = %d, want 1: the broken line, but not the unfinished last one", s.Unreadable)
	}
	if got := s.Start.Format("15:04:05") + "-" + s.End.Format("15:04:05"); got != "10:00:00-10:00:13" {
		t.Errorf("active %s", got)
	}

	want := []struct {
		kind session.Kind
		text string
	}{
		{session.Prompt, "Fix the login bug"},
		{session.Reply, "Looking."},
		{session.Tool, ""},
		{session.Tool, ""},
		{session.Prompt, "also update the docs"},
		{session.Tool, ""},
		{session.Compaction, ""},
		{session.Command, "review"},
		{session.Interrupt, "[Request interrupted by user]"},
	}
	if len(s.Events) != len(want) {
		t.Fatalf("got %d events, want %d: %+v", len(s.Events), len(want), s.Events)
	}
	for i, w := range want {
		if e := s.Events[i]; e.Kind != w.kind || e.Text != w.text {
			t.Errorf("event %d = kind %d %q, want kind %d %q", i, e.Kind, e.Text, w.kind, w.text)
		}
	}
	if s.Events[0].MidTurn || !s.Events[4].MidTurn {
		t.Error("only the queued prompt should be mid-turn")
	}
	if got := s.Events[6].DroppedTokens; got != 900 {
		t.Errorf("DroppedTokens = %d, want 900", got)
	}

	failed, blocked, edit := s.Events[2].Call, s.Events[3].Call, s.Events[5].Call
	if failed.Outcome != session.Failed || blocked.Outcome != session.Blocked || edit.Outcome != session.Succeeded {
		t.Errorf("outcomes = %d, %d, %d", failed.Outcome, blocked.Outcome, edit.Outcome)
	}
	if failed.Fingerprint != blocked.Fingerprint || failed.Fingerprint == edit.Fingerprint {
		t.Error("fingerprints should depend on the command, not its description")
	}
	if len(edit.Edited) != 1 || edit.Edited[0] != "/work/app/x.go" {
		t.Errorf("Edited = %v", edit.Edited)
	}
	if edit.OutputChars != 5 {
		t.Errorf("OutputChars = %d, want 5 characters, not bytes", edit.OutputChars)
	}
}

func TestReadCountsEachResponseOnce(t *testing.T) {
	line := func(uuid, block string, output int) string {
		return fmt.Sprintf(`{"type":"assistant","uuid":%q,"timestamp":"2026-01-01T10:00:00Z","message":{"id":"m1","model":"opus","content":[%s],"usage":{"input_tokens":5,"cache_read_input_tokens":90,"cache_creation_input_tokens":5,"output_tokens":%d}}}`+"\n", uuid, block, output)
	}
	path := filepath.Join(t.TempDir(), "s.jsonl")
	long := strings.Repeat("a", 5000) + "the end"
	data := line("a", `{"type":"text","text":"Looking."}`, 1) +
		line("b", `{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"ls"}}`, 40) +
		`{"type":"user","uuid":"c","timestamp":"2026-01-01T10:00:01Z","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"` + long + `"}]}}` + "\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}

	events := read(t, path, time.Time{}).Events
	if len(events) != 2 || events[0].Usage == nil || events[1].Usage != nil {
		t.Fatalf("want the cost on the first event only: %+v", events)
	}
	if got := *events[0].Usage; got != (session.Usage{Model: "opus", Input: 100, Output: 40}) {
		t.Errorf("usage = %+v", got)
	}
	call := events[1].Call
	if call.OutputChars != len(long) || len(call.Output) > 2100 || !strings.HasSuffix(call.Output, "the end") || !strings.Contains(call.Output, "left out") {
		t.Errorf("%d characters, kept %d: %.60s", call.OutputChars, len(call.Output), call.Output)
	}
}

func TestReadSkipsInactiveSessions(t *testing.T) {
	last := time.Date(2026, 1, 1, 10, 0, 13, 0, time.UTC)
	if s := read(t, "testdata/session.jsonl", last.Add(time.Second)); s != nil {
		t.Error("read a session that ended before the window")
	}
	if s := read(t, "testdata/session.jsonl", last); s == nil {
		t.Error("skipped a session that was active in the window")
	}
}

func TestReadWhenTheEndHoldsNoEvents(t *testing.T) {
	event := `{"type":"user","uuid":"u","timestamp":"2026-01-01T10:00:00Z","message":{"content":"hello"}}` + "\n"
	filler := strings.Repeat(`{"type":"custom-title"}`+"\n", tailSize/20)
	path := filepath.Join(t.TempDir(), "s.jsonl")
	if err := os.WriteFile(path, []byte(event+filler), 0o600); err != nil {
		t.Fatal(err)
	}
	if s := read(t, path, time.Now()); s == nil || len(s.Events) != 1 {
		t.Errorf("got %+v, want the whole file to be read", s)
	}
}

func TestSubagentSharesItsParentsID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "parent", "subagents", "agent-1.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	line := `{"type":"user","uuid":"u","isSidechain":true,"timestamp":"2026-01-01T10:00:00Z","message":{"content":"task from the parent"}}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	s := read(t, path, time.Time{})
	if s.ID != "parent" || !s.Subagent {
		t.Errorf("ID = %q, Subagent = %v", s.ID, s.Subagent)
	}
	if len(s.Events) != 0 {
		t.Error("the parent agent's instructions were read as a prompt from the person")
	}
}

func TestDiscoverWithoutClaude(t *testing.T) {
	refs, err := New(t.TempDir()).Discover(t.Context())
	if err != nil || len(refs) != 0 {
		t.Errorf("refs = %v, err = %v", refs, err)
	}
}

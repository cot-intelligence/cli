package opencode_test

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cot-intelligence/cli/internal/agent"
	"github.com/cot-intelligence/cli/internal/agent/opencode"
	"github.com/cot-intelligence/cli/internal/session"
)

const (
	current = `
CREATE TABLE session_v2 (id TEXT PRIMARY KEY, parent_id TEXT, fork_session_id TEXT, directory TEXT NOT NULL, time_created INTEGER NOT NULL, time_updated INTEGER NOT NULL, agent TEXT, model TEXT);
CREATE TABLE session_message (id TEXT PRIMARY KEY, session_id TEXT NOT NULL, type TEXT NOT NULL, seq INTEGER NOT NULL, data TEXT NOT NULL);
CREATE TABLE session_part (message_id TEXT NOT NULL, session_id TEXT NOT NULL, ordinal INTEGER NOT NULL, data TEXT NOT NULL);`
	old = `
CREATE TABLE session (id TEXT PRIMARY KEY, parent_id TEXT, directory TEXT NOT NULL, time_created INTEGER NOT NULL, time_updated INTEGER NOT NULL);
CREATE TABLE message (id TEXT PRIMARY KEY, session_id TEXT NOT NULL, time_created INTEGER NOT NULL, data TEXT NOT NULL);
CREATE TABLE part (id TEXT PRIMARY KEY, message_id TEXT NOT NULL, session_id TEXT NOT NULL, data TEXT NOT NULL);`
)

type store struct {
	t         *testing.T
	db        *sql.DB
	path, dir string
	seq       int
}

func newStore(t *testing.T, schema string) *store {
	t.Helper()
	dir := t.TempDir()
	s := &store{t: t, path: filepath.Join(dir, "my data", "opencode.db"), dir: dir}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", s.path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	s.db = db
	s.exec("PRAGMA journal_mode = WAL")
	s.exec(schema)
	return s
}

func (s *store) exec(query string, args ...any) {
	s.t.Helper()
	if _, err := s.db.ExecContext(s.t.Context(), query, args...); err != nil {
		s.t.Fatal(err)
	}
}

func (s *store) session(id string, parent, fork any, at int) {
	s.t.Helper()
	s.exec("INSERT INTO session_v2 VALUES (?, ?, ?, '/work/shop', ?, 90000, NULL, NULL)", id, parent, fork, at)
}

// message adds a message of version 2, whose time is in its data.
func (s *store) message(id, sessionID, kind string, at int, fields string, parts ...string) {
	s.t.Helper()
	s.seq++
	s.exec("INSERT INTO session_message VALUES (?, ?, ?, ?, ?)", id, sessionID, kind, s.seq, fmt.Sprintf(`{"time":{"created":%d},%s}`, at, fields))
	for i, p := range parts {
		s.exec("INSERT INTO session_part VALUES (?, ?, ?, ?)", id, sessionID, i, p)
	}
}

func (s *store) load() map[string]*session.Session {
	s.t.Helper()
	loaded, err := agent.Load(s.t.Context(), []agent.Source{opencode.New(s.path, filepath.Join(s.dir, "config"))}, time.Time{}, nil)
	if err != nil {
		s.t.Fatal(err)
	}
	if len(loaded.Problems) > 0 {
		s.t.Fatal(loaded.Problems)
	}
	found := map[string]*session.Session{}
	for _, one := range loaded.Sessions {
		_, id, _ := strings.Cut(one.Path, "#")
		found[id] = one
	}
	return found
}

func tool(name, input, state string) string {
	return fmt.Sprintf(`{"type":"tool","id":"c","name":%q,"state":{"input":%s,%s}}`, name, input, state)
}

// outline writes events as short lines, to compare them at a glance.
func outline(s *session.Session) []string {
	kinds := map[session.Kind]string{
		session.Prompt: "prompt", session.Command: "command", session.Reply: "reply",
		session.Interrupt: "interrupt", session.Compaction: "compaction",
	}
	outcomes := []string{"unfinished", "ok", "failed", "blocked"}
	var lines []string
	for _, e := range s.Events {
		line := kinds[e.Kind] + " " + e.Text
		if e.Call != nil {
			line = fmt.Sprintf("%s %s %s", e.Call.Tool, e.Call.Target, outcomes[e.Call.Outcome])
		}
		if e.MidTurn {
			line += " (mid-turn)"
		}
		lines = append(lines, strings.TrimSpace(line))
	}
	return lines
}

func wantEvents(t *testing.T, s *session.Session, want ...string) {
	t.Helper()
	if s == nil {
		t.Fatal("the session is missing")
	}
	if got := outline(s); !slices.Equal(got, want) {
		t.Errorf("got\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func TestSession(t *testing.T) {
	s := newStore(t, current)
	s.session("a", nil, nil, 1000)
	s.message("m1", "a", "user", 1000, `"text":"fix the test"`)
	s.message("m2", "a", "system", 1001, `"text":"rules for the agent"`)
	s.message("m3", "a", "assistant", 2000, `"finish":"tool-calls","model":{"id":"big"},"tokens":{"input":5,"output":7,"reasoning":1,"cache":{"read":100,"write":20}}`,
		`{"type":"reasoning","text":"hm"}`,
		`{"type":"text","text":"Let me look."}`,
		tool("shell", `{"command":"go test"}`, `"status":"completed","content":[{"type":"text","text":"boom"}],"metadata":{"exit":1}`),
		tool("shell", `{"command":"git push"}`, `"status":"error","error":{"type":"permission.rejected","message":"no"}`),
		tool("shell", `{}`, `"status":"error","error":{"type":"provider.transport","message":"Connection lost"}`),
		tool("read", `{"path":".env"}`, `"status":"completed","content":[{"type":"text","text":"A=1"}]`),
		tool("edit", `{"path":"/work/shop/a.go"}`, `"status":"completed","content":[],"metadata":{"files":[{"file":"/work/shop/a.go"}]}`),
		tool("skill", `{"id":"tidy"}`, `"status":"completed","content":[]`))
	s.message("m4", "a", "user", 3000, `"text":"also the docs"`)
	s.message("m5", "a", "assistant", 4000, `"finish":"error","error":{"type":"aborted","message":"x"}`, `{"type":"text","text":"Sure"}`)
	s.message("m6", "a", "idle", 4001, `"outcome":"interrupted"`)
	s.message("m7", "a", "compaction", 5000, `"reason":"auto","status":"completed","tokens":{"input":900,"output":100,"cache":{"read":200}}`)
	s.message("m8", "a", "user", 6000, `"text":"/review now"`)
	s.message("m9", "a", "user", 7000, `"text":"/etc/hosts is wrong"`)

	got := s.load()["a"]
	wantEvents(t, got, "prompt fix the test", "reply Let me look.", "shell go test failed", "shell git push blocked", "shell  unfinished",
		"read /work/shop/.env ok", "edit /work/shop/a.go ok", "skill tidy ok", "prompt also the docs (mid-turn)", "reply Sure", "interrupt",
		"compaction", "command review", "prompt /etc/hosts is wrong")
	if u := got.Events[1].Usage; u == nil || *u != (session.Usage{Model: "big", Input: 125, Output: 8}) {
		t.Errorf("usage: %+v", u)
	}
	if got.Events[2].Call.Output != "boom" || got.Events[11].DroppedTokens != 1000 {
		t.Error("the output or the size of the summary is wrong")
	}
	if !slices.Equal(got.Events[6].Call.Edited, []string{"/work/shop/a.go"}) {
		t.Errorf("edited: %v", got.Events[6].Call.Edited)
	}
	if got.Dir != "/work/shop" || got.Agent != session.OpenCode || !got.End.Equal(time.UnixMilli(7000)) {
		t.Errorf("session: %+v", got)
	}
}

// TestPartsInside is about the first versions of OpenCode 2.
func TestPartsInside(t *testing.T) {
	s := newStore(t, current)
	s.session("a", nil, nil, 1)
	s.message("m1", "a", "assistant", 5, `"content":[{"type":"text","text":"Hello"}]`)
	wantEvents(t, s.load()["a"], "reply Hello")
}

func TestForksAndSubagents(t *testing.T) {
	s := newStore(t, current)
	s.session("a", nil, nil, 1000)
	s.message("m1", "a", "user", 1000, `"text":"first"`)
	s.session("fork", nil, "a", 2000)
	s.message("m1-copy", "fork", "user", 1000, `"text":"first"`)
	s.message("m2", "fork", "user", 2500, `"text":"second"`)
	s.session("again", nil, "fork", 3000)
	s.message("m2-copy", "again", "user", 2500, `"text":"second"`)
	s.message("m3", "again", "user", 3500, `"text":"third"`)
	s.session("sub", "a", nil, 1500)
	s.message("m4", "sub", "user", 1500, `"text":"what the agent asks"`)
	s.message("m5", "sub", "assistant", 1600, `"finish":"stop"`, `{"type":"text","text":"Done"}`)

	got := s.load()
	wantEvents(t, got["fork"], "prompt second")
	wantEvents(t, got["again"], "prompt third")
	wantEvents(t, got["sub"], "reply Done")
	for id, one := range got {
		if one.Conversation() != "a" {
			t.Errorf("%s counts as the conversation %q", id, one.Conversation())
		}
	}
	if !got["sub"].Subagent {
		t.Error("the subagent is not marked")
	}
}

func TestOwnCommands(t *testing.T) {
	s := newStore(t, current)
	folder := filepath.Join(s.dir, "config", "commands")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"ship.md":  "---\ndescription: ship\n---\n\nCommit and push everything.\n",
		"greet.md": "Say hello to $1 (really).",
		"any.md":   "$ARGUMENTS",
	} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s.session("a", nil, nil, 1)
	for i, text := range []string{"Commit and push everything.", `Commit and push everything.\n\nto main`, "Say hello to Bob (really).", "Commit and push everything. Then stop"} {
		s.message(fmt.Sprint("m", i), "a", "user", 10+i, `"text":"`+text+`"`)
	}
	wantEvents(t, s.load()["a"], "command ship", "command ship", "command greet", "prompt Commit and push everything. Then stop")
}

func TestVersion1(t *testing.T) {
	s := newStore(t, old)
	s.exec("INSERT INTO session VALUES ('a', NULL, '/work/shop', 1, 90000), ('sub', 'a', '/work/shop', 1, 90000)")
	add := func(id, sessionID string, at int, data string, parts ...string) {
		s.exec("INSERT INTO message VALUES (?, ?, ?, ?)", id, sessionID, at, fmt.Sprintf(`{"time":{"created":%d},%s}`, at, data))
		for i, p := range parts {
			s.exec("INSERT INTO part VALUES (?, ?, ?, ?)", fmt.Sprint(id, "-", i), id, sessionID, p)
		}
	}
	bash := func(state string) string {
		return `{"type":"tool","tool":"bash","callID":"c","state":{` + state + `}}`
	}
	add("m1", "a", 10, `"role":"user"`, `{"type":"text","text":"fix it"}`, `{"type":"text","synthetic":true,"text":"file contents"}`)
	add("m2", "a", 20, `"role":"assistant","modelID":"big","tokens":{"input":3,"output":4}`,
		bash(`"status":"completed","input":{"command":"ls"},"output":"a","metadata":{"exit":0}`),
		bash(`"status":"error","input":{"command":"touch x"},"error":"The user rejected permission to use this specific tool call."`),
		`{"type":"tool","tool":"write","state":{"status":"completed","input":{"filePath":"/work/shop/b.go"},"output":""}}`)
	add("m3", "a", 30, `"role":"assistant","error":{"name":"MessageAbortedError","data":{}}`)
	add("m4", "sub", 25, `"role":"user"`, `{"type":"text","text":"what the agent asks"}`)
	add("m5", "sub", 26, `"role":"assistant"`, `{"type":"text","text":"Done"}`)

	got := s.load()
	wantEvents(t, got["a"], "prompt fix it", "bash ls ok", "bash touch x blocked", "write /work/shop/b.go ok", "interrupt")
	wantEvents(t, got["sub"], "reply Done")
	if outdated, err := opencode.New(s.path, "").Outdated(t.Context()); err != nil || !outdated {
		t.Errorf("version 1 is not recognized: %v %v", outdated, err)
	}
}

func TestModelsAndOwnSessions(t *testing.T) {
	s := newStore(t, current)
	for i, one := range [][2]string{{"build", "a/old"}, {"build", "b/x/new"}, {"build", "a/old"}, {session.Investigator, "c/mine"}} {
		id := fmt.Sprint("s", i)
		provider, model, _ := strings.Cut(one[1], "/")
		s.exec("INSERT INTO session_v2 VALUES (?, NULL, NULL, '/w', 1, ?, ?, ?)", id, 100+i%3, one[0], fmt.Sprintf(`{"id":%q,"providerID":%q}`, model, provider))
		s.message("m"+id, id, "user", 5, `"text":"hi"`)
	}
	source := opencode.New(s.path, "")
	if got, err := source.Models(t.Context()); err != nil || !slices.Equal(got, []string{"a/old", "b/x/new"}) {
		t.Errorf("got %v, %v", got, err)
	}
	if got := s.load(); len(got) != 3 || got["s3"] != nil {
		t.Errorf("cot reads its own investigation: %d sessions", len(got))
	}
}

func TestNotInstalled(t *testing.T) {
	source := opencode.New(filepath.Join(t.TempDir(), "opencode.db"), "")
	if refs, err := source.Discover(t.Context()); err != nil || len(refs) > 0 {
		t.Errorf("got %v, %v", refs, err)
	}
	if _, err := os.Stat(source.Root()); err == nil {
		t.Error("looking for a database made one")
	}
}

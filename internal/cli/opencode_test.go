package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cot-intelligence/cli/internal/browse"
	"github.com/cot-intelligence/cli/internal/investigate"
	"github.com/cot-intelligence/cli/internal/session"
)

// addOpenCode saves sessions in which OpenCode ran one command.
func (m *machine) addOpenCode(command string, at time.Time, ids ...string) {
	m.t.Helper()
	db, err := sql.Open("sqlite", m.openDB)
	if err != nil {
		m.t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	exec := func(query string, args ...any) {
		if _, err := db.ExecContext(m.t.Context(), query, args...); err != nil {
			m.t.Fatal(err)
		}
	}
	exec(`CREATE TABLE session_v2 (id TEXT, parent_id TEXT, fork_session_id TEXT, directory TEXT, time_created INTEGER, time_updated INTEGER, agent TEXT, model TEXT);
CREATE TABLE session_message (id TEXT, session_id TEXT, type TEXT, seq INTEGER, data TEXT)`)
	input, err := json.Marshal(map[string]string{"command": command})
	if err != nil {
		m.t.Fatal(err)
	}
	ms := at.UnixMilli()
	for _, id := range ids {
		exec(`INSERT INTO session_v2 VALUES (?, NULL, NULL, ?, ?, ?, 'build', '{"id":"big","providerID":"acme"}')`, id, m.project, ms, ms)
		exec("INSERT INTO session_message VALUES (?, ?, 'user', 1, ?)", id+"-1", id, fmt.Sprintf(`{"time":{"created":%d},"text":"private words"}`, ms))
		exec("INSERT INTO session_message VALUES (?, ?, 'assistant', 2, ?)", id+"-2", id,
			fmt.Sprintf(`{"time":{"created":%d},"content":[{"type":"tool","name":"shell","state":{"status":"completed","input":%s}}]}`, ms, input))
	}
}

func TestOpenCodeFindingIsFixedThere(t *testing.T) {
	m := newMachine(t)
	m.addOpenCode("git push --force", now.AddDate(0, 0, -1), "o")
	wantContains(t, m.mustRun("doctor"), "1 session in")
	wantContains(t, m.mustRun("show", "risky-command"), "opencode/opencode.json", "for OpenCode, written as 4 rules")

	m.app.interactive = true
	m.app.browse = func(_ io.Reader, _ io.Writer, c browse.Content) error {
		if len(c.Findings) == 0 {
			t.Fatal("nothing was found")
		}
		fixed, err := c.Fix(c.Findings[0])
		if err != nil {
			t.Fatal(err)
		}
		config := filepath.Join(m.openDir, "opencode.json")
		data, err := os.ReadFile(config)
		if err != nil || !strings.Contains(string(data), "git *push* --force") {
			t.Errorf("got %s, %v", data, err)
		}
		if _, err := os.Stat(m.claudeDir); err == nil {
			t.Error("the setup of Claude Code was changed for a habit in OpenCode")
		}
		if _, err := c.Undo(fixed); err != nil {
			t.Error(err)
		}
		if _, err := os.Stat(config); err == nil {
			t.Error("undo left a file")
		}
		return nil
	}
	m.mustRun("--no-ai")
}

// TestFixReachesTheOtherAgent: what was fixed for one agent is open again once
// the other does it too.
func TestFixReachesTheOtherAgent(t *testing.T) {
	m := newMachine(t)
	m.addSession("c", m.project, now.AddDate(0, 0, -2), "git push --force", 10)
	m.app.interactive = true
	var agents [][]string
	m.app.browse = func(_ io.Reader, _ io.Writer, c browse.Content) error {
		f := c.Findings[0]
		if !f.Fixed.IsZero() {
			agents = append(agents, nil)
			return nil
		}
		agents = append(agents, f.Fix.Agents)
		_, err := c.Fix(f)
		return err
	}
	m.mustRun("--no-ai")
	m.addOpenCode("git push --force", now.AddDate(0, 0, -1), "o")
	m.mustRun("--no-ai")
	m.mustRun("--no-ai")
	if got, want := fmt.Sprint(agents), fmt.Sprint([][]string{{session.ClaudeCode}, {session.OpenCode}, nil}); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// watcher remembers what an investigating agent was told.
type watcher struct {
	mu   sync.Mutex
	told []string
}

func (w *watcher) Run(_ context.Context, task investigate.Task) (investigate.Reply, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.told = append(w.told, task.Prompt)
	return investigate.Reply{}, fmt.Errorf("not today")
}

// TestBrokenHarness: one whose sessions cannot be read does not stop the others.
func TestBrokenHarness(t *testing.T) {
	m := newMachine(t)
	m.addSession("c", m.project, now.AddDate(0, 0, -2), "git push --force", 10)
	if err := os.WriteFile(m.openDB, []byte(strings.Repeat("not a database ", 100)), 0o600); err != nil {
		t.Fatal(err)
	}
	wantContains(t, m.mustRun("--no-ai"), "1 session,", "risky-command", "could not be read")
	wantContains(t, m.mustRun("doctor"), "opencode.db", "find OpenCode sessions")
}

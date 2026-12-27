package change_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/cot-intelligence/cli/internal/change"
	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/session"
)

func both(fix finding.Fix) finding.Fix {
	return *fix.With([]string{session.ClaudeCode, session.OpenCode})
}

func open(fix finding.Fix) finding.Fix { return *fix.With([]string{session.OpenCode}) }

func claudeDir(s change.Setup) string { return s[0].(change.ClaudeCode).ConfigDir }

func openDir(s change.Setup) string { return s[1].(change.OpenCode).ConfigDir }

func newSetup(t *testing.T) change.Setup {
	t.Helper()
	dir := t.TempDir()
	return change.Setup{
		change.ClaudeCode{ConfigDir: filepath.Join(dir, "claude"), Program: "/bin/cot"},
		change.OpenCode{ConfigDir: filepath.Join(dir, "opencode"), ClaudeDir: filepath.Join(dir, "claude")},
	}
}

var (
	askPush  = finding.Fix{Kind: finding.Setting, About: "It asks.", Ask: []string{"Bash(git *push* --force)"}}
	denyEnv  = finding.Fix{Kind: finding.Setting, About: "It cannot.", Deny: []string{"Read(**/.env)"}}
	beBrief  = finding.Fix{Kind: finding.Instruction, About: "It is brief.", Text: "Be brief."}
	shortOut = finding.Fix{Kind: finding.Guard, About: "Less.", Name: "short-output"}
	noScript = finding.Fix{Kind: finding.Guard, About: "It asks.", Name: "remote-script"}
)

const openConfig = `{
  "model": "a/b",
  "permissions": [
    {
      "action": "shell",
      "resource": "ls <x> && *",
      "effect": "allow"
    }
  ]
}
`

func TestOpenCodeFixAndUndo(t *testing.T) {
	for _, tt := range []struct {
		name string
		fix  finding.Fix
		file string
		old  string
		want string
	}{
		{"rules", denyEnv, "opencode.json", openConfig, `"resource": "cat *.env"`},
		{"ask", askPush, "opencode.json", openConfig, `"effect": "ask"`},
		{"plain jsonc", askPush, "opencode.jsonc", openConfig, `"effect": "ask"`},
		{"new file", askPush, "opencode.json", "", `git *push* --force`},
		{"limit", shortOut, "opencode.json", openConfig, `"max_bytes": 10000`},
		{"hook", noScript, "AGENTS.md", "Mine.\n", "straight from the internet, such as"},
		{"instruction", beBrief, "AGENTS.md", "", "Be brief."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newSetup(t)
			path := filepath.Join(openDir(s), tt.file)
			before := "(none)"
			if tt.old != "" {
				put(t, path, tt.old)
				before = tt.old
			}
			r, err := s.Apply("x", open(tt.fix))
			if err != nil {
				t.Fatal(err)
			}
			if got := get(t, path); !strings.Contains(got, tt.want) || !strings.Contains(got, strings.TrimSpace(strings.Split(tt.old, "\n")[0])) {
				t.Errorf("got %s", got)
			}
			if got := get(t, filepath.Join(claudeDir(s), "settings.json")); got != "(none)" {
				t.Errorf("the setup of Claude Code changed too: %s", got)
			}
			if _, err := s.Apply("x", open(tt.fix)); err == nil {
				t.Error("the same fix was made twice")
			}
			if err := change.Undo(r); err != nil {
				t.Fatal(err)
			}
			if got := get(t, path); got != before {
				t.Errorf("after undo: got %s, want %s", got, before)
			}
		})
	}
}

func TestBothAgents(t *testing.T) {
	s := newSetup(t)
	claude, opencode := filepath.Join(claudeDir(s), "settings.json"), filepath.Join(openDir(s), "opencode.json")
	r, err := s.Apply("x", both(askPush))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(get(t, claude), "Bash(git *push* --force)") || !strings.Contains(get(t, opencode), "git *push* --force") {
		t.Error("one of them is missing")
	}
	if err := change.Undo(r); err != nil {
		t.Fatal(err)
	}
	if get(t, claude) != "(none)" || get(t, opencode) != "(none)" {
		t.Error("something is left")
	}

	// If one cannot be changed, neither is.
	put(t, opencode, "{ // mine\n}")
	if _, err := s.Apply("x", both(askPush)); err == nil || get(t, claude) != "(none)" {
		t.Errorf("half of the fix was made: %v", err)
	}
}

// TestNeverLoosens: the last rule that matches wins in OpenCode, so a rule that
// asks can undo one that denies.
func TestNeverLoosens(t *testing.T) {
	const (
		deny     = `{"action":"shell","resource":"git push*","effect":"deny"}`
		allow    = `{"action":"shell","resource":"*","effect":"allow"}`
		ask      = `{"action":"shell","resource":"git *push* --force","effect":"ask"}`
		harmless = `{"action":"read","resource":"*.env","effect":"deny"}`
	)
	for _, tt := range []struct{ name, config, other, want string }{
		{"before what is denied", `{"permissions":[` + allow + `,` + deny + `]}`, "", `{"permissions":[` + allow + `,` + ask + `,` + deny + `]}`},
		{"after what is not", `{"permissions":[` + harmless + `]}`, "", `{"permissions":[` + harmless + `,` + ask + `]}`},
		{"no right place", `{"permissions":[` + deny + `,` + allow + `]}`, "", ""},
		{"old form", `{"permission":{"bash":{"git push*":"deny"}}}`, "", ""},
		{"another file", `{}`, `{"permissions":[` + deny + `]} // mine`, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newSetup(t)
			path := filepath.Join(openDir(s), "opencode.json")
			put(t, path, tt.config)
			if tt.other != "" {
				put(t, path+"c", tt.other)
			}
			_, err := s.Apply("x", open(askPush))
			got := get(t, path)
			if tt.want == "" && (err == nil || got != tt.config) {
				t.Errorf("it was changed to %s", got)
			}
			if tt.want != "" && (err != nil || got != tt.want) {
				t.Errorf("%v\ngot  %s\nwant %s", err, got, tt.want)
			}
		})
	}
}

// TestInstructionFile: a new AGENTS.md would keep OpenCode from reading CLAUDE.md.
func TestInstructionFile(t *testing.T) {
	for _, tt := range []struct {
		name  string
		files []string
		fix   func(finding.Fix) finding.Fix
		want  string
	}{
		{"nothing yet", nil, open, "AGENTS.md"},
		{"only CLAUDE.md", []string{"CLAUDE.md"}, open, "CLAUDE.md"},
		{"its own", []string{"CLAUDE.md", "AGENTS.md"}, open, "AGENTS.md"},
		{"both, nothing yet", nil, both, "CLAUDE.md"},
		{"both, each its own", []string{"CLAUDE.md", "AGENTS.md"}, both, "CLAUDE.md AGENTS.md"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, dir := newSetup(t), t.TempDir()
			for _, f := range tt.files {
				put(t, filepath.Join(dir, f), "Mine.\n")
			}
			fix := tt.fix(beBrief)
			fix.Dir = dir
			var got []string
			for _, p := range s.Paths(fix) {
				got = append(got, filepath.Base(p))
			}
			if strings.Join(got, " ") != tt.want {
				t.Errorf("got %v, want %s", got, tt.want)
			}
		})
	}
}

func TestOutdatedOpenCode(t *testing.T) {
	s := newSetup(t)
	old := s[1].(change.OpenCode)
	old.Outdated = func() (bool, error) { return true, nil }
	s[1] = old
	if _, err := s.Apply("x", open(askPush)); err == nil || !strings.Contains(err.Error(), "version 1") {
		t.Errorf("got %v", err)
	}
	if _, err := s.Apply("x", open(beBrief)); err != nil {
		t.Errorf("an instruction works in any version: %v", err)
	}
}

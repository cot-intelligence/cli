package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDocs(t *testing.T) {
	home := t.TempDir()
	for name, text := range map[string]string{
		".claude/CLAUDE.md":              "Be brief.\n@TOOLS.md\n@../../etc/passwd.md",
		".claude/TOOLS.md":               "Use rg.",
		".claude/settings.json":          `{"model":"opus","theme":1,"permissions":{"deny":["Read(.env)"]},"env":{"API_KEY":"hunter2"},"hooks":{"Stop":[{"hooks":[{"command":"say done"}]}]}}`,
		".claude/skills/ship/SKILL.md":   "---\nname: ship\ndescription: Commits and pushes\n---\n",
		".claude/commands/git/tidy.md":   "---\ndescription: Tidies\n---\n",
		".claude.json":                   `{"mcpServers":{"db":{"env":{"PASSWORD":"hunter2"}}}}`,
		"a/shop/AGENTS.md":               "Run the tests.",
		"b/shop/CLAUDE.md":               "Never push.",
		"b/shop/.claude/settings.json":   `not json`,
		"b/shop/.claude/skills/x/README": "not a skill",
	} {
		path := filepath.Join(home, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c := Claude{ConfigDir: filepath.Join(home, ".claude"), StateFile: filepath.Join(home, ".claude.json")}

	got := map[string]string{}
	for _, d := range c.Docs([]string{home, filepath.Join(home, "a/shop"), filepath.Join(home, "b/shop")}) {
		got[d.Name] = d.Text
	}
	want := map[string]string{
		"global/CLAUDE.md":   "Be brief.\n@TOOLS.md\n@../../etc/passwd.md",
		"global/TOOLS.md":    "Use rg.",
		"global/settings":    "model: opus\ndeny: Read(.env)\nhook Stop: say done\nenvironment variables: API_KEY",
		"global/skills":      "ship: Commits and pushes",
		"global/commands":    "git/tidy: Tidies",
		"global/mcp-servers": "db",
		"shop/AGENTS.md":     "Run the tests.",
		"shop-2/CLAUDE.md":   "Never push.",
	}
	for name, text := range want {
		if got[name] != text {
			t.Errorf("%s = %q, want %q", name, got[name], text)
		}
	}
	if len(got) != len(want) {
		t.Errorf("got %d docs, want %d: %v", len(got), len(want), got)
	}
	for name, text := range got {
		if strings.Contains(text, "hunter2") {
			t.Errorf("%s shows a secret", name)
		}
	}
}

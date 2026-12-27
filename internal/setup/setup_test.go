package setup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClaudeSkills(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"plain":  "---\nname: plain\ndescription: Does it: well.\n---\nbody\nname: wrong\n",
		"folded": "---\ndescription: >-\n  two\n  lines\nname: \"other-name\"\n---\n",
		"bare":   "no header\n",
	} {
		if err := os.MkdirAll(filepath.Join(dir, "skills", name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "skills", name, "SKILL.md"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "skills", "not-a-skill"), 0o700); err != nil {
		t.Fatal(err)
	}

	skills, err := ClaudeSkills(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, s := range skills {
		got[s.Name] = s.Description
	}
	want := map[string]string{"plain": "Does it: well.", "other-name": "two lines", "bare": ""}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for name, description := range want {
		if got[name] != description {
			t.Errorf("%s: got %q, want %q", name, got[name], description)
		}
	}
}

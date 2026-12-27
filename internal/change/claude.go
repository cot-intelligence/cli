package change

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/session"
)

// ClaudeCode is the setup of Claude Code.
type ClaudeCode struct {
	// ConfigDir is usually ~/.claude.
	ConfigDir string
	// Program is the full path of cot, which a guard needs.
	Program string
}

// Name implements Target.
func (ClaudeCode) Name() string { return session.ClaudeCode }

func (c ClaudeCode) add(_, text string, fix finding.Fix) (Settings, string, error) {
	return addSettings(text, fix, c.Program)
}

func (c ClaudeCode) place(fix finding.Fix, _ []string) (string, finding.Fix) {
	dir, settings := c.ConfigDir, "settings.json"
	if fix.Dir != "" {
		// Settings and commands are the person's own way of working, so they do
		// not go into the settings that a team shares.
		dir, settings = filepath.Join(fix.Dir, ".claude"), "settings.local.json"
	}
	switch fix.Kind {
	case finding.Instruction:
		if fix.Dir != "" {
			return projectInstructions(fix.Dir), fix
		}
		return filepath.Join(dir, "CLAUDE.md"), fix
	case finding.Command:
		return filepath.Join(dir, "commands", fix.Name+".md"), fix
	case finding.Skill:
		return filepath.Join(dir, "skills", fix.Name, "SKILL.md"), fix
	case finding.Setting, finding.CleanUp, finding.Guard:
		return filepath.Join(dir, settings), fix
	}
	return "", fix
}

// projectInstructions finds the file where a project keeps its instructions.
// Many keep them in AGENTS.md, and only point to it from CLAUDE.md.
func projectInstructions(dir string) string {
	own, shared := filepath.Join(dir, "CLAUDE.md"), filepath.Join(dir, "AGENTS.md")
	data, err := os.ReadFile(own)
	if err != nil || !isFile(shared) {
		return own
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if strings.TrimSpace(line) == "@AGENTS.md" {
			return shared
		}
	}
	return own
}

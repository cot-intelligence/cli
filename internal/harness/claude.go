package harness

import (
	"context"
	"os"
	"path/filepath"

	reader "github.com/cot-intelligence/cli/internal/agent/claude"
	"github.com/cot-intelligence/cli/internal/change"
	"github.com/cot-intelligence/cli/internal/investigate"
	"github.com/cot-intelligence/cli/internal/investigate/claude"
	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/setup"
)

// claudePlaces returns the config directory of Claude Code, and the file in
// which it lists MCP servers.
func claudePlaces(home string) (configDir, stateFile string) {
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return dir, filepath.Join(dir, ".claude.json")
	}
	return filepath.Join(home, ".claude"), filepath.Join(home, ".claude.json")
}

func claudeCode(home string) Harness { return ClaudeCode(claudePlaces(home)) }

// ClaudeCode is the harness with a config directory, usually ~/.claude.
func ClaudeCode(configDir, stateFile string) Harness {
	return Harness{
		ID: "claude", Name: session.ClaudeCode, Program: "claude", AtOnce: 4,
		Source:   reader.New(configDir),
		Docs:     setup.Claude{ConfigDir: configDir, StateFile: stateFile}.Docs,
		Skills:   func() ([]setup.Skill, error) { return setup.ClaudeSkills(configDir) },
		Target:   func(program string) change.Target { return change.ClaudeCode{ConfigDir: configDir, Program: program} },
		Models:   func(context.Context) []string { return []string{"sonnet", "haiku", "opus"} },
		Provider: func(string) string { return "Anthropic" },
		Runner: func(program string, job Job) (investigate.Runner, error) {
			return claude.Runner{
				Program: program, Model: job.Model, BudgetUSD: job.BudgetUSD,
				Server: job.Server, Command: job.Command, Tools: job.Tools,
			}, nil
		},
	}
}

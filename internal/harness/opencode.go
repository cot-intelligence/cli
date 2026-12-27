package harness

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	reader "github.com/cot-intelligence/cli/internal/agent/opencode"
	"github.com/cot-intelligence/cli/internal/change"
	"github.com/cot-intelligence/cli/internal/investigate"
	"github.com/cot-intelligence/cli/internal/investigate/opencode"
	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/setup"
)

// openCodePlaces returns the config directory and the database of OpenCode,
// which uses the same places on every system.
func openCodePlaces(home string) (configDir, database string) {
	config := cmp.Or(os.Getenv("XDG_CONFIG_HOME"), filepath.Join(home, ".config"))
	data := filepath.Join(cmp.Or(os.Getenv("XDG_DATA_HOME"), filepath.Join(home, ".local", "share")), "opencode")
	database = cmp.Or(os.Getenv("OPENCODE_DB"), "opencode.db")
	if !filepath.IsAbs(database) {
		database = filepath.Join(data, database)
	}
	return filepath.Join(config, "opencode"), database
}

func openCode(home string) Harness {
	configDir, database := openCodePlaces(home)
	claudeDir, _ := claudePlaces(home)
	return OpenCode(configDir, database, claudeDir)
}

// OpenCode is the harness with a config directory, usually ~/.config/opencode,
// and a database. It also reads some of what is in the config directory of
// Claude Code.
func OpenCode(configDir, database, claudeDir string) Harness {
	source := reader.New(database, configDir)
	return Harness{
		// Its plans can be small. One area after another, what is done is done.
		ID: "opencode", Name: session.OpenCode, Program: "opencode", AtOnce: 1,
		Source: source,
		Docs:   func(projects []string) []setup.Doc { return setup.OpenCodeDocs(configDir, projects) },
		Target: func(string) change.Target {
			return change.OpenCode{ConfigDir: configDir, ClaudeDir: claudeDir, Outdated: func() (bool, error) { return source.Outdated(context.Background()) }}
		},
		Models: func(ctx context.Context) []string {
			used, _ := source.Models(ctx)
			return lastingFirst(used)
		},
		Provider: func(model string) string {
			provider, _, _ := strings.Cut(model, "/")
			return "the provider " + provider
		},
		ModelHint: "These are the models you used last in OpenCode. On its Go plan, glm-5.3 lasts much longer than glm-5.4.",
		Runner: func(program string, job Job) (investigate.Runner, error) {
			if !strings.Contains(job.Model, "/") {
				return nil, fmt.Errorf("OpenCode needs a model written as provider/model, not %q", job.Model)
			}
			return opencode.Runner{
				Program: program, Model: job.Model, BudgetUSD: job.BudgetUSD, ConfigDir: configDir,
				Server: job.Server, Command: job.Command, Tools: job.Tools,
			}, nil
		},
	}
}

// goPlan is how models of OpenCode's own small plan start.
const goPlan = "opencode-go/"

// lastingFirst suggests the model that was used last. On the Go plan it is the
// one that lasts, since an investigation reads a lot.
func lastingFirst(models []string) []string {
	const lasting = goPlan + "glm-5.3"
	if len(models) == 0 || !strings.HasPrefix(models[0], goPlan) || !slices.Contains(models, lasting) {
		return models
	}
	return append([]string{lasting}, slices.DeleteFunc(slices.Clone(models), func(m string) bool { return m == lasting })...)
}

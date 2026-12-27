package behavior

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/shell"
	"github.com/cot-intelligence/cli/internal/text"
)

// uncheckedOneIn is how common unchecked turns must be: one in this many. Now
// and then there is a good reason, such as a script only the person can run.
const uncheckedOneIn = 5

var uncheckedEdits = detector{
	id:      "unchecked-edits",
	subject: finding.Agent,
	weight:  3,
	title:   "The agent changes code and stops without checking that it works.",
	fix: &finding.Fix{
		Kind:  finding.Instruction,
		About: "The agent checks its work before it says it is done.",
		Text:  "After you change code, run the checks that cover it, such as tests, build or linter, before you say it is done. If you could not check something, say so.",
	},
	detect: func(in Input) result {
		var found []finding.Evidence
		turns := 0
		causes := tally{}
		for _, s := range in.Sessions {
			if s.Subagent {
				// The agent that started it is responsible for checking.
				continue
			}
			for _, turn := range splitTurns(s.Events) {
				edited, checked := inspectTurn(turn)
				if len(edited) == 0 || turn[len(turn)-1].Kind != session.Reply {
					// Nothing changed, or the turn was cut short.
					continue
				}
				turns++
				if !checked {
					causes[path.Base(s.Dir)]++
					found = append(found, evidence(s, turn[len(turn)-1].Time, "changed "+listFiles(edited)))
				}
			}
		}
		if len(found)*uncheckedOneIn < turns {
			return result{}
		}
		return result{
			evidence: found,
			impact:   fmt.Sprintf("%d of the %s that changed code ended with nothing run afterwards.", len(found), text.Count(turns, "turn")),
			causes:   causes.breakdown("turn"),
		}
	},
}

// splitTurns groups events by the prompt they answer.
func splitTurns(events []session.Event) [][]session.Event {
	var turns [][]session.Event
	start := 0
	for i, e := range events {
		if (e.Kind == session.Prompt || e.Kind == session.Command) && !e.MidTurn && i > start {
			turns = append(turns, events[start:i])
			start = i
		}
	}
	if start < len(events) {
		turns = append(turns, events[start:])
	}
	return turns
}

// inspectTurn returns the code files a turn changed, and whether anything was
// run to check them after the last change.
func inspectTurn(turn []session.Event) (edited []string, checked bool) {
	for _, e := range turn {
		if e.Kind != session.Tool {
			continue
		}
		for _, file := range e.Call.Edited {
			if isProjectCode(file) {
				if !slices.Contains(edited, file) {
					edited = append(edited, file)
				}
				checked = false
			}
		}
		// A single command can both change files and test them.
		if e.Call.Ran() && isCheck(e.Call) {
			checked = true
		}
	}
	return edited, checked
}

var codeExtensions = strings.Fields(`.go .py .js .jsx .ts .tsx .mjs .cjs .vue .svelte .astro .rs .java .kt .swift
	.c .h .cc .cpp .hpp .m .cs .rb .php .scala .ex .exs .dart .lua .sh .sql .css .scss .html`)

func isProjectCode(file string) bool {
	for _, temp := range []string{"/tmp/", "/private/tmp/", "/var/folders/", "/private/var/folders/"} {
		if strings.HasPrefix(file, temp) {
			return false
		}
	}
	return slices.Contains(codeExtensions, strings.ToLower(path.Ext(file)))
}

func isCheck(c *session.Call) bool {
	switch c.Op {
	case session.OpRun:
	case session.OpRead:
		// Opening an image is usually looking at a screenshot of the result.
		return slices.Contains([]string{".png", ".jpg", ".jpeg", ".gif", ".webp"}, strings.ToLower(path.Ext(c.Target)))
	default:
		// So is using a browser, a simulator or a terminal outside the agent's shell.
		name := strings.ToLower(c.Tool)
		return slices.ContainsFunc([]string{"browser", "chrome", "playwright", "simulator", "preview", "terminal", "screenshot"},
			func(s string) bool { return strings.Contains(name, s) })
	}
	return slices.ContainsFunc(shell.Parse(c.Target), func(cmd *shell.Command) bool { return runsCode(cmd) })
}

var (
	checkers = strings.Fields(`pytest jest vitest mocha tsc eslint biome prettier ruff mypy pyright golangci-lint
		rspec rubocop phpunit phpstan playwright cypress tox nox shellcheck swiftlint xcodebuild ctest cmake ninja
		gradle gradlew mvn make just bazel cargo swift dotnet python python3 node deno bun ruby php java`)
	runners    = strings.Fields(`npx bunx pnpx uvx`)
	managers   = strings.Fields(`npm pnpm yarn uv poetry pipenv mix flutter dart docker`)
	checkWords = strings.Fields(`test lint check build typecheck type-check verify validate run exec start dev compile`)
)

// runsCode reports whether a command tests, builds, lints or runs something.
// It leans towards yes: wrongly saying the agent did not check its work is
// worse than missing a time when it did not.
func runsCode(c *shell.Command) bool {
	program := c.Program()
	operands := c.Operands()
	switch {
	case slices.Contains(checkers, program), slices.Contains(runners, program), shell.IsShell(program):
		return len(c.Args) > 1 || program == "make" || program == "just" || program == "pytest"
	case program == "go":
		return len(operands) > 0 && slices.Contains([]string{"test", "build", "vet", "run"}, operands[0])
	case slices.Contains(managers, program):
		return slices.ContainsFunc(operands, func(a string) bool {
			return slices.ContainsFunc(checkWords, func(w string) bool { return strings.Contains(a, w) })
		})
	case program == "curl":
		return slices.ContainsFunc(operands, func(a string) bool {
			return shell.IsLocalURL(a) || strings.HasPrefix(a, "localhost") || strings.HasPrefix(a, "127.0.0.1")
		})
	}
	// A program from the project itself, such as ./bin/app.
	return strings.HasPrefix(c.Args[0], "./") || strings.HasPrefix(c.Args[0], "../") || strings.Contains(c.Args[0], "/bin/") && !strings.HasPrefix(c.Args[0], "/")
}

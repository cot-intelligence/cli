package claude

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/cot-intelligence/cli/internal/investigate"
)

// fakeClaude is a program that prints fixed messages and records how it was called.
func fakeClaude(t *testing.T, exit string, lines ...string) (runner Runner, record string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script")
	}
	dir := t.TempDir()
	record = filepath.Join(dir, "record")
	script := "#!/bin/sh\n{ printf '%s\\n' \"$@\"; cat; pwd; } > " + record + "\ncat <<'END'\n" + strings.Join(lines, "\n") + "\nEND\nexit " + exit + "\n"
	program := filepath.Join(dir, "claude")
	if err := os.WriteFile(program, []byte(script), 0o700); err != nil { //nolint:gosec // it has to run
		t.Fatal(err)
	}
	return Runner{Program: program, Model: "m", Server: "cot", Command: []string{"cot", "tools"}, Tools: []string{"read"}, BudgetUSD: 1}, record
}

const (
	started = `{"type":"system","subtype":"init","tools":["StructuredOutput","mcp__cot__read"],"mcp_servers":[{"name":"cot","status":"connected"}]}`
	done    = `{"type":"result","subtype":"success","total_cost_usd":0.25,"usage":{"input_tokens":10,"output_tokens":5,"cache_read_input_tokens":80,"cache_creation_input_tokens":5},"structured_output":{"ok":true}}`
)

func TestRunner(t *testing.T) {
	r, record := fakeClaude(t, "0", started, `{"type":"assistant"}`, done)
	reply, err := r.Run(t.Context(), investigate.Task{System: "sys", Prompt: "the prompt", Schema: []byte(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	if string(reply.Output) != `{"ok":true}` || reply.CostUSD != 0.25 || reply.Tokens != 100 {
		t.Errorf("reply = %s, %v", reply.Output, reply.CostUSD)
	}
	data, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"--tools\n\n", "--strict-mcp-config\n", "--restricted\n", "--no-session-persistence\n", "--allowedTools\nmcp__cot__read\n", "the prompt"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("claude was called without %q:\n%s", want, data)
		}
	}
}

func TestSaysWhatTheAgentDoes(t *testing.T) {
	call := func(name, input string) string {
		return `{"type":"assistant","message":{"content":[{"type":"text","text":"hm"},{"type":"tool_use","name":"` + name + `","input":` + input + `}]}}`
	}
	r, _ := fakeClaude(t, "0", started, call("mcp__cot__read", `{"source":"s1"}`), call("mcp__cot__search", `{"pattern":"commit"}`), call("mcp__cot__new", `{}`), call("StructuredOutput", `{}`), done)
	var said []string
	if _, err := r.Run(t.Context(), investigate.Task{Schema: []byte(`{}`), Doing: func(s string) { said = append(said, s) }}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(said, ", "); got != "reading a session, searching for commit, writing up" {
		t.Errorf("got %q", got)
	}
}

func TestRunnerFailures(t *testing.T) {
	for _, tt := range []struct{ name, exit, first, last, want string }{
		{"unexpected tool", "0", strings.Replace(started, "[\"Str", "[\"Bash\",\"Str", 1), done, "must not have: Bash"},
		{"signed out", "1", started, `{"type":"result","subtype":"success","is_error":true,"result":"Not logged in"}`, "Not logged in"},
		{"over budget", "1", started, `{"type":"result","subtype":"error_max_budget_usd","is_error":true}`, "spending limit"},
		{"no list of tools", "0", "", done, "which tools"},
		{"no answer", "0", started, "", "no answer"},
		{"crash", "3", started, "", "stopped"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, _ := fakeClaude(t, tt.exit, tt.first, tt.last)
			reply, err := r.Run(t.Context(), investigate.Task{Schema: []byte(`{}`)})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want it to mention %q", err, tt.want)
			}
			if reply.Output != nil {
				t.Error("returned an answer anyway")
			}
		})
	}
}

func TestPlanUsedUp(t *testing.T) {
	r, _ := fakeClaude(t, "1", started, `{"type":"result","subtype":"success","is_error":true,"total_cost_usd":0.4,"result":"You've hit your session limit · resets 3am"}`)
	reply, err := r.Run(t.Context(), investigate.Task{Schema: []byte(`{}`)})
	if !errors.Is(err, investigate.ErrPlanLimit) || !strings.Contains(err.Error(), "resets 3am") || reply.CostUSD != 0.4 {
		t.Errorf("%v, %+v", err, reply)
	}
}

func TestLimitOfTheRun(t *testing.T) {
	r, record := fakeClaude(t, "0", started, done)
	if _, err := r.Run(t.Context(), investigate.Task{Schema: []byte(`{}`), LimitUSD: 0.3}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(record); !strings.Contains(string(data), "--max-budget-usd\n0.30\n") {
		t.Errorf("called with:\n%s", data)
	}
}

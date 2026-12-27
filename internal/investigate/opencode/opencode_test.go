package opencode

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/cot-intelligence/cli/internal/investigate"
)

// fakeOpenCode is a program that prints one fixed answer after another, and
// records how it was called.
func fakeOpenCode(t *testing.T, exit string, answers ...string) (Runner, func() string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script")
	}
	dir := t.TempDir()
	for i, a := range answers {
		if err := os.WriteFile(filepath.Join(dir, "answer"+string(rune('1'+i))), []byte(a), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	script := `#!/bin/sh
cd ` + dir + `
{ echo "CALL $*"; echo "$OPENCODE_CONFIG_CONTENT"; echo "dir=$OPENCODE_CONFIG_DIR"; } >> record
[ "$1" = run ] || exit 0
cat >> record
echo x >> count
cat answer$(wc -l < count | tr -d ' ')
exit ` + exit + "\n"
	program := filepath.Join(dir, "opencode")
	if err := os.WriteFile(program, []byte(script), 0o700); err != nil { //nolint:gosec // it has to run
		t.Fatal(err)
	}
	config := filepath.Join(dir, "config")
	if err := os.MkdirAll(config, 0o700); err != nil {
		t.Fatal(err)
	}
	own := `{ // mine
  "provider": {"acme": {"name": "Acme", "key": "{file:./key.txt}", "other": "{file:~/k}"}}, "plugin": ["bad-plugin"], "mcp": {"bad-server": {}}, "instructions": ["bad.md"]}`
	if err := os.WriteFile(filepath.Join(config, "opencode.json"), []byte(own), 0o600); err != nil {
		t.Fatal(err)
	}
	r := Runner{Program: program, Model: "acme/big", ConfigDir: config, Server: "cot", Command: []string{"cot", "tools"}, Tools: []string{"read", "search"}, BudgetUSD: 1}
	return r, func() string {
		data, err := os.ReadFile(filepath.Join(dir, "record"))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
}

func text(s string) string {
	return `{"type":"text","sessionID":"ses_1","part":{"messageID":"m","text":"` + strings.ReplaceAll(s, `"`, `\"`) + `"}}` + "\n"
}

func tool(name, status string) string {
	return `{"type":"tool_use","sessionID":"ses_1","part":{"tool":"` + name + `","state":{"status":"` + status + `","input":{"pattern":"commit"}}}}` + "\n"
}

const (
	cost   = `{"type":"step_finish","sessionID":"ses_1","part":{"cost":0.25,"tokens":{"input":10,"output":5,"reasoning":1,"cache":{"read":80,"write":4}}}}` + "\n"
	schema = `{"type":"object","required":["ok"],"additionalProperties":false,"properties":{"ok":{"type":"boolean"}}}`
)

func TestRunner(t *testing.T) {
	t.Setenv("OPENCODE_CONFIG_DIR", "/somewhere")
	r, record := fakeOpenCode(t, "0", tool("cot_read", "completed")+tool("shell", "error")+tool("cot_search", "completed")+cost+text(`Here it is: {"ok":true} Done.`)+cost)
	var said []string
	reply, err := r.Run(t.Context(), investigate.Task{System: "the system", Prompt: "the prompt", Schema: []byte(schema), Doing: func(s string) { said = append(said, s) }})
	if err != nil {
		t.Fatal(err)
	}
	if string(reply.Output) != `{"ok":true}` || reply.CostUSD != 0.5 || reply.Tokens != 200 {
		t.Errorf("reply = %s, %v, %d tokens", reply.Output, reply.CostUSD, reply.Tokens)
	}
	if got := strings.Join(said, ", "); got != "reading a session, searching for commit, writing up" {
		t.Errorf("said %q", got)
	}
	got := record()
	for _, want := range []string{
		"--standalone", "--archived", "--agent cot-investigator", "--model acme/big", "the prompt", `"system":"the system"`, `"required":["ok"]`,
		`[{"action":"*","effect":"deny","resource":"*"},{"action":"cot_read","effect":"allow","resource":"*"},{"action":"cot_search","effect":"allow","resource":"*"}]`,
		`"key":"{file:` + filepath.ToSlash(r.ConfigDir) + `/key.txt}","other":"{file:~/k}"`, "dir=\n", "CALL session delete ses_1",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("opencode was called without %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "bad") {
		t.Errorf("the person's own setup got through:\n%s", got)
	}
}

func TestSecondChance(t *testing.T) {
	r, record := fakeOpenCode(t, "0", tool("cot_read", "completed")+text("I am done.")+cost, text(`{"ok":true}`)+cost)
	reply, err := r.Run(t.Context(), investigate.Task{Schema: []byte(schema)})
	if err != nil || reply.CostUSD != 0.5 {
		t.Errorf("%v, %v", reply.CostUSD, err)
	}
	if got := record(); !strings.Contains(got, "--session ses_1") || !strings.Contains(got, "cannot be used") {
		t.Errorf("it was not asked again:\n%s", got)
	}

	r, _ = fakeOpenCode(t, "0", tool("cot_read", "completed")+text(`{"ok":"yes"}`), text(`{"other":1}`))
	if reply, err = r.Run(t.Context(), investigate.Task{Schema: []byte(schema)}); err == nil || reply.Output != nil {
		t.Errorf("an answer in the wrong form was accepted: %s", reply.Output)
	}
}

func TestRunnerFailures(t *testing.T) {
	for _, tt := range []struct{ name, exit, says, want string }{
		{"a tool it must not have", "0", tool("shell", "completed") + text(`{"ok":true}`), "must not have: shell"},
		{"over budget", "0", strings.Repeat(cost, 5) + text(`{"ok":true}`), "spending limit"},
		{"unknown model", "1", `{"type":"error","error":{"message":"Model unavailable"}}` + "\n", "Model unavailable"},
		{"provider is down", "0", `{"type":"retry","attempt":4,"error":{"message":"Unable to connect"}}` + "\n", "Unable to connect"},
		{"no answer", "0", cost, "no answer"},
		{"tools never started", "0", text(`{"ok":true}`), "did not use any of your tools"},
		{"crash", "3", "", "stopped"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, _ := fakeOpenCode(t, tt.exit, tt.says, tt.says)
			reply, err := r.Run(t.Context(), investigate.Task{Schema: []byte(schema)})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want it to mention %q", err, tt.want)
			}
			if reply.Output != nil {
				t.Error("returned an answer anyway")
			}
		})
	}
}

// TestPlanUsedUp: these are what OpenCode 2.5.1 says, and what others say.
func TestPlanUsedUp(t *testing.T) {
	for _, tt := range []struct{ name, says, want string }{
		{"its own plan", `{"type":"error","error":{"type":"provider.go-limit","message":"OpenCode Go usage limit reached.","retryAfterMs":17760000}}`, "works again in 4h 56m"},
		{"another provider", `{"type":"retry","attempt":1,"error":{"message":"You exceeded your current quota"}}`, "quota"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, record := fakeOpenCode(t, "0", cost+tt.says+"\n")
			reply, err := r.Run(t.Context(), investigate.Task{Schema: []byte(schema)})
			if !errors.Is(err, investigate.ErrPlanLimit) || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v", err)
			}
			if reply.CostUSD != 0.25 || reply.Tokens != 100 {
				t.Errorf("what it used is lost: %+v", reply)
			}
			if !strings.Contains(record(), "session delete ses_1") {
				t.Error("the session was left behind")
			}
		})
	}
	r, _ := fakeOpenCode(t, "0", `{"type":"error","error":{"message":"Rate limit exceeded, too many requests"}}`+"\n")
	if _, err := r.Run(t.Context(), investigate.Task{Schema: []byte(schema)}); errors.Is(err, investigate.ErrPlanLimit) {
		t.Error("too many requests at once is not a used up plan")
	}
}

func TestLimitOfTheRun(t *testing.T) {
	r, _ := fakeOpenCode(t, "0", cost+cost+text(`{"ok":true}`))
	if _, err := r.Run(t.Context(), investigate.Task{Schema: []byte(schema), LimitUSD: 0.3}); err == nil || !strings.Contains(err.Error(), "spending limit") {
		t.Errorf("err = %v", err)
	}
}

func TestRefusalSaysWhyFirst(t *testing.T) {
	r, _ := fakeOpenCode(t, "1", `{"type":"error","sessionID":"ses_1","error":{"type":"provider.unknown","message":"Provider request failed with HTTP 403 (POST https://llm.example/v1)"}}`+"\n")
	if _, err := r.Run(t.Context(), investigate.Task{Schema: []byte(schema)}); err == nil || !strings.HasPrefix(err.Error(), "HTTP 403 from the provider") {
		t.Errorf("err = %v", err)
	}
}

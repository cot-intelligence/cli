// Package opencode runs investigations with the person's own OpenCode.
//
// OpenCode has no option that limits an agent to some tools, so it gets a setup
// of its own: an agent that is denied everything but cot's tools, and none of
// the person's plugins, servers, skills and instructions. All of this was tried
// with OpenCode 2.5.1.
package opencode

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/tidwall/gjson"
	"github.com/tidwall/jsonc"

	"github.com/cot-intelligence/cli/internal/investigate"
	"github.com/cot-intelligence/cli/internal/session"
)

// Runner implements investigate.Runner.
type Runner struct {
	// Program is the opencode executable.
	Program string
	// Model is written as provider/model.
	Model string
	// ConfigDir is where the person keeps their config, usually
	// ~/.config/opencode. Only the providers in it are used.
	ConfigDir string
	// Server is the name of the MCP server with cot's tools, Command how to
	// start it, and Tools what it offers.
	Server  string
	Command []string
	Tools   []string
	// BudgetUSD stops a run that costs more, as far as OpenCode knows the price.
	BudgetUSD float64
}

const (
	// maxRun is far more than an investigation takes.
	maxRun = 15 * time.Minute
	// maxSteps limits models without a known price.
	maxSteps = 80
	// maxRetries is when a provider that cannot be reached is given up on.
	maxRetries = 4
	// goLimit is the type of error when OpenCode's own plan is used up.
	goLimit = "provider.go-limit"
	// cleanUp is how long it may take to delete the session.
	cleanUp = 20 * time.Second
)

// Run implements investigate.Runner.
func (r Runner) Run(ctx context.Context, task investigate.Task) (investigate.Reply, error) {
	ctx, cancel := context.WithTimeout(ctx, maxRun)
	defer cancel()

	var schema jsonschema.Schema
	if err := json.Unmarshal(task.Schema, &schema); err != nil {
		return investigate.Reply{}, fmt.Errorf("read schema: %w", err)
	}
	form, err := schema.Resolve(nil)
	if err != nil {
		return investigate.Reply{}, fmt.Errorf("read schema: %w", err)
	}
	// An empty directory, so that no project's setup is picked up either.
	dir, err := os.MkdirTemp("", "cot-")
	if err != nil {
		return investigate.Reply{}, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	config, err := r.config(task.System)
	if err != nil {
		return investigate.Reply{}, err
	}
	t := &talk{Runner: r, limit: task.Limit(r.BudgetUSD), dir: dir, env: environment(dir, config), doing: task.Doing}
	defer t.forget(ctx)

	prompt := task.Prompt + "\n\nWhen you are done, answer with one JSON object and nothing else: no introduction and no code fence. It must follow this schema:\n" + string(task.Schema)
	for again := false; ; again = true {
		text, err := t.say(ctx, prompt)
		if err != nil {
			return t.reply(nil), err
		}
		answer, err := parse(text, form)
		if !t.looked {
			// OpenCode does not say when the tools did not start in time, and a
			// model answers all the same.
			err = errors.New("you did not use any of your tools to look at the sessions")
		}
		if err == nil {
			return t.reply(answer), nil
		}
		if again {
			return t.reply(nil), fmt.Errorf("%s gave no usable answer: %w", r.Model, err)
		}
		// Nothing makes a model follow the schema, so it gets a second chance.
		prompt = "This answer cannot be used: " + err.Error() + ".\nPut that right, then answer again with only the JSON object that follows the schema."
	}
}

// parse finds the JSON object in an answer and holds it against the schema.
func parse(text string, form *jsonschema.Resolved) (json.RawMessage, error) {
	from, to := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if from < 0 || to < from {
		return nil, errors.New("it holds no JSON object")
	}
	raw := json.RawMessage(text[from : to+1])
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, err
	}
	if err := form.Validate(value); err != nil {
		return nil, err
	}
	return raw, nil
}

type object = map[string]any

// config is all that OpenCode gets to see of a setup.
func (r Runner) config(system string) (string, error) {
	rules := []object{{"action": "*", "resource": "*", "effect": "deny"}}
	for _, tool := range r.allowed() {
		rules = append(rules, object{"action": tool, "resource": "*", "effect": "allow"})
	}
	config := object{
		"agents": object{session.Investigator: object{
			"mode": "primary", "system": system, "steps": maxSteps, "permissions": rules,
		}},
		"mcp": object{"servers": object{r.Server: object{
			"type": "local", "command": r.Command,
			// Otherwise the tools are behind another one that runs code.
			"codemode": false,
			// cot itself has to find the person's setup, not this one.
			"environment": object{"XDG_CONFIG_HOME": os.Getenv("XDG_CONFIG_HOME")},
		}}},
		"autoupdate": false,
		"share":      "disabled",
	}
	for _, name := range []string{"opencode.json", "opencode.jsonc"} {
		data, err := os.ReadFile(filepath.Join(r.ConfigDir, name))
		if err != nil {
			continue
		}
		own := jsonc.ToJSON(data)
		for _, key := range []string{"provider", "providers", "disabled_providers", "enabled_providers"} {
			if value := gjson.GetBytes(own, key); value.Exists() {
				config[key] = json.RawMessage(r.absolute(value.Raw))
			}
		}
	}
	data, err := json.Marshal(config)
	return string(data), err
}

var included = regexp.MustCompile(`\{file:([^}]+)\}`)

// absolute has the files that a config includes, such as one with a key, found
// from anywhere. They are relative to the config.
func (r Runner) absolute(config string) string {
	return included.ReplaceAllStringFunc(config, func(s string) string {
		path := included.FindStringSubmatch(s)[1]
		if filepath.IsAbs(path) || strings.HasPrefix(path, "/") || strings.HasPrefix(path, "~") {
			return s
		}
		return "{file:" + filepath.ToSlash(filepath.Join(r.ConfigDir, path)) + "}"
	})
}

func (r Runner) allowed() []string {
	names := make([]string, 0, len(r.Tools))
	for _, tool := range r.Tools {
		names = append(names, r.Server+"_"+tool)
	}
	return names
}

// environment points OpenCode to the config, and away from any other. It
// passes on no key that is not there already.
func environment(dir, config string) []string {
	env := slices.DeleteFunc(os.Environ(), func(v string) bool {
		return strings.HasPrefix(v, "OPENCODE_CONFIG") || strings.HasPrefix(v, "OPENCODE_CLI_CONFIG") || strings.HasPrefix(v, "OPENCODE_PERMISSION")
	})
	return append(
		env,
		"XDG_CONFIG_HOME="+filepath.Join(dir, "config"),
		"OPENCODE_CONFIG_CONTENT="+config,
		"OPENCODE_DISABLE_PROJECT_CONFIG=1", "OPENCODE_DISABLE_CLAUDE_CODE=1", "OPENCODE_DISABLE_AUTOUPDATE=1",
	)
}

// talk is one conversation with the agent.
type talk struct {
	Runner
	dir     string
	env     []string
	doing   func(string)
	session string
	limit   float64
	cost    float64
	tokens  int64
	// looked is set once one of cot's tools has answered.
	looked bool
}

func (t *talk) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, t.Program, args...) //nolint:gosec // the person's own opencode
	cmd.Dir, cmd.Env = t.dir, t.env
	return cmd
}

// say sends a message and returns the last thing that the agent answers.
func (t *talk) say(ctx context.Context, prompt string) (string, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	args := []string{"run", "--standalone", "--format", "json", "--agent", session.Investigator, "--model", t.Model}
	if t.session == "" {
		args = append(args, "--archived", "--title", "cot investigation")
	} else {
		args = append(args, "--session", t.session)
	}
	cmd := t.command(ctx, args...)
	cmd.Stdin = strings.NewReader(prompt)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("start OpenCode: %w", err)
	}
	text, readErr := t.read(stdout)
	if readErr != nil {
		cancel()
	}
	waitErr := cmd.Wait()
	switch {
	case readErr != nil:
		return "", readErr
	case waitErr != nil:
		return "", fmt.Errorf("OpenCode stopped: %w: %s", waitErr, strings.TrimSpace(stderr.String()))
	case text == "":
		return "", errors.New("OpenCode gave no answer")
	}
	return text, nil
}

// forget deletes the conversation, which quotes the person's sessions. If that
// fails, it stays archived, and cot never reads it.
func (t *talk) forget(ctx context.Context) {
	if t.session == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanUp)
	defer cancel()
	_ = t.command(ctx, "session", "delete", t.session, "--standalone").Run()
}

func (t *talk) reply(answer json.RawMessage) investigate.Reply {
	return investigate.Reply{Output: answer, CostUSD: t.cost, Tokens: t.tokens}
}

type tokens struct {
	Input     int64 `json:"input"`
	Output    int64 `json:"output"`
	Reasoning int64 `json:"reasoning"`
	Cache     struct {
		Read  int64 `json:"read"`
		Write int64 `json:"write"`
	} `json:"cache"`
}

func (t tokens) total() int64 {
	return t.Input + t.Output + t.Reasoning + t.Cache.Read + t.Cache.Write
}

type failure struct {
	Type    string `json:"type"`
	Message string `json:"message"`
	// RetryAfterMs is when a used up plan works again.
	RetryAfterMs int64 `json:"retryAfterMs"`
}

var httpStatus = regexp.MustCompile(`HTTP [45]\d\d`)

func (f failure) asError() error {
	if f.Type != goLimit && !investigate.IsPlanLimit(f.Message) {
		// What matters comes first, since there is little room to show it.
		if status := httpStatus.FindString(f.Message); status != "" {
			return fmt.Errorf("%s from the provider: %s", status, f.Message)
		}
		return fmt.Errorf("OpenCode: %s", f.Message)
	}
	if f.RetryAfterMs > 0 {
		wait := (time.Duration(f.RetryAfterMs) * time.Millisecond).Round(time.Minute)
		return fmt.Errorf("%w, and works again in %dh %dm", investigate.ErrPlanLimit, int(wait.Hours()), int(wait.Minutes())%60)
	}
	return fmt.Errorf("%w (%s)", investigate.ErrPlanLimit, f.Message)
}

type event struct {
	Type      string  `json:"type"`
	SessionID string  `json:"sessionID"`
	Attempt   int     `json:"attempt"`
	Error     failure `json:"error"`
	Part      struct {
		MessageID string  `json:"messageID"`
		Text      string  `json:"text"`
		Tool      string  `json:"tool"`
		Cost      float64 `json:"cost"`
		Tokens    tokens  `json:"tokens"`
		State     struct {
			Status string `json:"status"`
			Input  struct {
				Pattern string `json:"pattern"`
			} `json:"input"`
		} `json:"state"`
	} `json:"part"`
}

// read follows what the agent does. It fails if a tool ran that the agent
// should not have, since a later version could change what the config does.
func (t *talk) read(stdout io.Reader) (string, error) {
	var text, message string
	reader := bufio.NewReader(stdout)
	for {
		line, err := reader.ReadBytes('\n')
		var e event
		if json.Unmarshal(line, &e) == nil {
			if t.session == "" {
				t.session = e.SessionID
			}
			switch e.Type {
			case "tool_use":
				if !slices.Contains(t.allowed(), e.Part.Tool) {
					if e.Part.State.Status == "error" {
						continue // it asked for one that it does not have
					}
					return "", fmt.Errorf("stopped, because OpenCode gave the agent a tool it must not have: %s", e.Part.Tool)
				}
				t.looked = t.looked || e.Part.State.Status == "completed"
				t.tell(investigate.Activity(strings.TrimPrefix(e.Part.Tool, t.Server+"_"), e.Part.State.Input.Pattern))
			case "text":
				if e.Part.MessageID != message {
					text, message = "", e.Part.MessageID
				}
				text += e.Part.Text
				t.tell("writing up")
			case "step_finish":
				t.tokens += e.Part.Tokens.total()
				if t.cost += e.Part.Cost; t.cost > t.limit {
					return "", errors.New("reached its spending limit")
				}
			case "retry":
				if err := e.Error.asError(); e.Attempt >= maxRetries || errors.Is(err, investigate.ErrPlanLimit) {
					return "", err
				}
				t.tell("trying again")
			case "error":
				return "", e.Error.asError()
			}
		}
		if errors.Is(err, io.EOF) {
			return text, nil
		}
		if err != nil {
			return "", err
		}
	}
}

func (t *talk) tell(what string) {
	if t.doing != nil && what != "" {
		t.doing(what)
	}
}

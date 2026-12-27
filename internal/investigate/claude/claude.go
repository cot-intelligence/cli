// Package claude runs investigations with the person's own Claude Code.
package claude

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
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cot-intelligence/cli/internal/investigate"
)

// Runner implements investigate.Runner.
type Runner struct {
	// Program is the claude executable.
	Program string
	Model   string
	// Server is the name of the MCP server with cot's tools, Command how to
	// start it, and Tools what it offers.
	Server  string
	Command []string
	Tools   []string
	// BudgetUSD stops a run that costs more. The request that crosses it is
	// still paid for.
	BudgetUSD float64
}

// maxRun is far more than an investigation takes.
const maxRun = 15 * time.Minute

// answerTool is how Claude Code returns an answer that follows a schema.
const answerTool = "StructuredOutput"

// Run implements investigate.Runner.
func (r Runner) Run(ctx context.Context, task investigate.Task) (investigate.Reply, error) {
	ctx, cancel := context.WithTimeout(ctx, maxRun)
	defer cancel()

	// An empty directory, so that no project's instructions are picked up.
	dir, err := os.MkdirTemp("", "cot-")
	if err != nil {
		return investigate.Reply{}, err
	}
	defer func() { _ = os.RemoveAll(dir) }()

	config, err := json.Marshal(map[string]any{"mcpServers": map[string]any{
		r.Server: map[string]any{"command": r.Command[0], "args": r.Command[1:]},
	}})
	if err != nil {
		return investigate.Reply{}, err
	}
	cmd := exec.CommandContext(ctx, r.Program, r.args(string(config), task)...) //nolint:gosec // the person's own claude
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(task.Prompt)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return investigate.Reply{}, err
	}
	if err := cmd.Start(); err != nil {
		return investigate.Reply{}, fmt.Errorf("start Claude Code: %w", err)
	}

	reply, readErr := r.read(stdout, task.Doing)
	if readErr != nil {
		cancel()
	}
	waitErr := cmd.Wait()
	switch {
	case readErr != nil:
		return reply, readErr
	case waitErr != nil:
		return reply, fmt.Errorf("claude Code stopped: %w: %s", waitErr, strings.TrimSpace(stderr.String()))
	case reply.Output == nil:
		return reply, errors.New("claude Code gave no answer")
	}
	return reply, nil
}

func (r Runner) allowed() []string {
	names := make([]string, 0, len(r.Tools))
	for _, tool := range r.Tools {
		names = append(names, "mcp__"+r.Server+"__"+tool)
	}
	return names
}

// args limits the agent to cot's tools. It gets no built-in tools, ignores
// the person's settings, hooks and servers, and leaves no session behind.
func (r Runner) args(config string, task investigate.Task) []string {
	return []string{
		"--print", "--output-format", "stream-json", "--verbose",
		"--model", r.Model, "--max-budget-usd", strconv.FormatFloat(task.Limit(r.BudgetUSD), 'f', 2, 64),
		"--tools", "", "--allowedTools", strings.Join(r.allowed(), ","),
		"--strict-mcp-config", "--mcp-config", config,
		"--restricted", "--setting-sources", "", "--disable-slash-commands", "--no-chrome",
		"--permission-mode", "dontAsk", "--permission-prompts", "none",
		"--no-session-persistence",
		"--system-prompt", task.System, "--json-schema", string(task.Schema),
	}
}

type message struct {
	Type    string          `json:"type"`
	Subtype string          `json:"subtype"`
	Tools   []string        `json:"tools"`
	IsError bool            `json:"is_error"`
	Result  string          `json:"result"`
	Output  json.RawMessage `json:"structured_output"`
	CostUSD float64         `json:"total_cost_usd"`
	Usage   struct {
		Input      int64 `json:"input_tokens"`
		Output     int64 `json:"output_tokens"`
		CacheRead  int64 `json:"cache_read_input_tokens"`
		CacheWrite int64 `json:"cache_creation_input_tokens"`
	} `json:"usage"`
	Message struct {
		Content []content `json:"content"`
	} `json:"message"`
	MCPServers []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	} `json:"mcp_servers"`
}

// read follows the agent's messages. It fails if the agent has any tool it
// should not have, since a later version could change what the options do.
func (r Runner) read(stdout io.Reader, doing func(string)) (investigate.Reply, error) {
	var reply investigate.Reply
	started := false
	reader := bufio.NewReader(stdout)
	for {
		line, err := reader.ReadBytes('\n')
		var m message
		if json.Unmarshal(line, &m) == nil {
			switch {
			case m.Type == "system" && m.Subtype == "init":
				started = true
				if err := r.checkTools(m); err != nil {
					return reply, err
				}
			case m.Type == "assistant" && doing != nil:
				for _, c := range m.Message.Content {
					if what := r.activity(c); what != "" {
						doing(what)
					}
				}
			case m.Type == "result":
				reply.CostUSD = m.CostUSD
				reply.Tokens = m.Usage.Input + m.Usage.Output + m.Usage.CacheRead + m.Usage.CacheWrite
				switch {
				case m.Subtype == "error_max_budget_usd":
					return reply, errors.New("reached its spending limit")
				case m.IsError && investigate.IsPlanLimit(m.Result):
					return reply, fmt.Errorf("%w (%s)", investigate.ErrPlanLimit, m.Result)
				case m.IsError:
					return reply, fmt.Errorf("claude Code: %s", firstOf(m.Result, m.Subtype))
				case !started:
					return reply, errors.New("claude Code did not say which tools it has")
				}
				reply.Output = m.Output
			}
		}
		if errors.Is(err, io.EOF) {
			return reply, nil
		}
		if err != nil {
			return reply, err
		}
	}
}

type content struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Input struct {
		Pattern string `json:"pattern"`
	} `json:"input"`
}

// activity says in a few words what a tool call is for.
func (r Runner) activity(c content) string {
	if c.Type != "tool_use" {
		return ""
	}
	if c.Name == answerTool {
		return "writing up"
	}
	return investigate.Activity(strings.TrimPrefix(c.Name, "mcp__"+r.Server+"__"), c.Input.Pattern)
}

func (r Runner) checkTools(m message) error {
	allowed := append(r.allowed(), answerTool)
	for _, tool := range m.Tools {
		if !slices.Contains(allowed, tool) {
			return fmt.Errorf("stopped, because Claude Code gave the agent a tool it must not have: %s", tool)
		}
	}
	for _, server := range m.MCPServers {
		if server.Name == r.Server && server.Status == "failed" {
			return errors.New("cot's tools did not start")
		}
	}
	return nil
}

func firstOf(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

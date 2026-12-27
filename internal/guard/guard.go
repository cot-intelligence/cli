// Package guard holds the protections that come with cot. A person adds one to
// Claude Code's settings, where it works whether or not the agent remembers an
// instruction.
//
// An agent can suggest a guard by its name, but never write one: what a guard
// does is only decided here.
package guard

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/cot-intelligence/cli/internal/redact"
	"github.com/cot-intelligence/cli/internal/shell"
)

// Guard is one protection. It is either a hook, which Claude Code calls when
// something happens, or a limit that Claude Code has itself.
type Guard struct {
	Name string
	// About says in one sentence what is different with it.
	About string
	// When and Does describe it to someone who is about to add it.
	When, Does string
	// Event and Matcher say when Claude Code calls the hook.
	Event, Matcher string
	// OutputLimit is how many characters of a command's output the agent gets.
	// The rest goes to a file that it can search.
	OutputLimit int
	// Instruction says the same to an agent that cannot run the hook.
	Instruction string

	answer func(input) *output
}

// All lists the guards.
var All = []Guard{
	{
		Name: "remote-script", Event: preToolUse, Matcher: "Bash",
		About:       "The agent has to ask you before it runs a script straight from the internet.",
		When:        "before each shell command",
		Does:        "cot looks for a download that goes straight into a shell",
		Instruction: "Before you run a script straight from the internet, such as a download that goes into a shell, stop and ask me. Offer to save it first and to explain what it does.",
		answer:      remoteScript,
	},
	{
		Name: "secret-in-command", Event: preToolUse, Matcher: "Bash",
		About:       "The agent has to ask you before it runs a command with a key or token in it.",
		When:        "before each shell command",
		Does:        "cot looks for a key or token typed into it",
		Instruction: "Never type a key, token or password into a command. Read it from an environment variable or a file instead, and ask me if there is none.",
		answer:      secretInCommand,
	},
	{
		Name: "long-session", Event: sessionStart, Matcher: "compact",
		About:       "Once a conversation no longer fits, the agent suggests a new session for a new task.",
		When:        "when a conversation is cut down",
		Does:        "cot reminds the agent to suggest a new session for a new task",
		Instruction: "If this conversation was cut down to a summary, and my next request has nothing to do with the task before it, say in one line that a new session would work better, and offer a short handover note. Then go on as I wish.",
		answer:      longSession,
	},
	{
		Name: "short-output", OutputLimit: 10_000,
		About: "The agent gets the start of a long output, and the rest as a file to search.",
		When:  "output over 10,000 characters",
		Does:  "goes to a file, and the agent sees the start",
	},
}

// Find returns the guard with a name, or nil.
func Find(name string) *Guard {
	for i := range All {
		if All[i].Name == name {
			return &All[i]
		}
	}
	return nil
}

const (
	preToolUse   = "PreToolUse"
	sessionStart = "SessionStart"
)

type input struct {
	Source    string `json:"source"`
	ToolInput struct {
		Command string `json:"command"`
	} `json:"tool_input"`
}

type output struct {
	Event    string `json:"hookEventName"`
	Decision string `json:"permissionDecision,omitempty"`
	Reason   string `json:"permissionDecisionReason,omitempty"`
	Context  string `json:"additionalContext,omitempty"`
}

// Answer reads what Claude Code tells a hook, and writes what the guard has to
// say. It writes nothing if all is well, or if it does not understand the
// input: a guard must never be the reason that work stops.
func Answer(name string, in io.Reader, out io.Writer) error {
	g := Find(name)
	if g == nil {
		return fmt.Errorf("there is no guard called %q", name)
	}
	var told input
	if g.answer == nil || json.NewDecoder(in).Decode(&told) != nil {
		return nil
	}
	said := g.answer(told)
	if said == nil {
		return nil
	}
	said.Event = g.Event
	return json.NewEncoder(out).Encode(map[string]*output{"hookSpecificOutput": said})
}

func remoteScript(in input) *output {
	for _, c := range shell.Parse(in.ToolInput.Command) {
		if c.RunsDownload() {
			return askFirst("This runs a script straight from the internet, and nobody has read it. To see it first, say no and ask the agent to save it and explain what it does.")
		}
	}
	return nil
}

func secretInCommand(in input) *output {
	if !redact.HasToken(shell.WithoutHeredocs(in.ToolInput.Command)) {
		return nil
	}
	return askFirst("This command has what looks like a real key or token in it. Say no, and ask the agent to read it from a variable or file instead.")
}

func longSession(in input) *output {
	if in.Source != "compact" {
		return nil
	}
	return &output{Context: "This conversation was just cut down to a summary, so details may be lost. If the person's next request has nothing to do with the current task, say in one line that a new session would work better, and offer a short handover note to paste there. Then go on as they wish. Do not start a session yourself."}
}

func askFirst(why string) *output { return &output{Decision: "ask", Reason: "cot: " + why} }

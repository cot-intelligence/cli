// Package session holds the agent-neutral record of what happened in a session.
// Readers in internal/agent produce it; everything else only consumes it.
package session

import (
	"fmt"
	"hash/fnv"
	"time"
	"unicode/utf8"
)

// The agents whose sessions cot reads.
const (
	ClaudeCode = "Claude Code"
	OpenCode   = "OpenCode"
)

// RunsHooks reports whether an agent can run a command of cot at certain
// moments. One that cannot gets an instruction instead.
func RunsHooks(agent string) bool { return agent == ClaudeCode }

// Investigator is the name under which cot itself runs OpenCode. Its sessions
// are not the person's, so they are never read.
const Investigator = "cot-investigator"

// Session is one conversation, or one subagent's part of it.
type Session struct {
	// ID identifies the conversation. A subagent shares its parent's ID.
	ID string
	// Origin is the ID of the session that this one was forked from, if any. The
	// two are one conversation, so what they share is not a habit.
	Origin string
	// Agent is one of the agents above.
	Agent    string
	Path     string
	Subagent bool
	// Dir is the working directory most of the session ran in.
	Dir    string
	Start  time.Time
	End    time.Time
	Events []Event
	// Unreadable counts lines that should have held an event but did not parse.
	Unreadable int
}

// Kind says what an Event is.
type Kind int

// The kinds of Event.
const (
	// Prompt is a message the person wrote.
	Prompt Kind = iota + 1
	// Command is a slash command the person ran. Text is its name, without the slash.
	Command
	// Reply is text the agent wrote.
	Reply
	// Tool is a tool call together with its result.
	Tool
	// Interrupt is the person stopping the agent.
	Interrupt
	// Compaction is the agent summarizing the conversation because it outgrew the context.
	Compaction
)

// Event is one thing that happened, in order.
type Event struct {
	// ID is unique across sessions, except where a forked session copies its parent.
	ID   string
	Time time.Time
	Kind Kind
	Text string
	// MidTurn marks a prompt sent while the agent was still working.
	MidTurn bool
	// Call is set when Kind is Tool.
	Call *Call
	// DroppedTokens is set when Kind is Compaction.
	DroppedTokens int
	// Usage is set on the first event of each model response.
	Usage *Usage
}

// Usage is what one model response cost.
type Usage struct {
	Model string
	// Input includes what was read from and written to the cache.
	Input, Output int
}

// Op groups the tools of different agents by what they do.
type Op int

// The operations a tool can perform.
const (
	OpOther Op = iota
	OpRun
	OpRead
	OpEdit
	OpSkill
)

// Outcome says how a tool call ended.
type Outcome int

// The outcomes of a tool call.
const (
	// Unfinished means no result was recorded.
	Unfinished Outcome = iota
	Succeeded
	Failed
	// Blocked means the person or a permission check stopped the call, so it never ran.
	Blocked
)

// Call is a tool call and what came of it.
type Call struct {
	Tool string
	Op   Op
	// Target is the shell command, file path or skill name, depending on Op.
	Target string
	// Fingerprint is equal for calls with the same tool and meaningful input.
	Fingerprint uint64
	Outcome     Outcome
	// OutputChars is the size of the result the agent read.
	OutputChars int
	// Output is the result, or its start and end when it is long.
	Output string
	// Edited lists files the call changed, including those changed by a shell command.
	Edited []string
}

// Ran reports whether the call was actually carried out.
func (c *Call) Ran() bool {
	return c.Outcome == Succeeded || c.Outcome == Failed
}

// Long results are mostly noise. The start says what it is, and the end how it
// went.
const (
	excerptStart = 1200
	excerptEnd   = 800
)

// SetOutput records a result: its size, and as much of it as is worth keeping.
func (c *Call) SetOutput(output string) {
	c.Output, c.OutputChars = output, utf8.RuneCountInString(output)
	if c.OutputChars <= excerptStart+excerptEnd {
		return
	}
	runes := []rune(output)
	c.Output = string(runes[:excerptStart]) +
		fmt.Sprintf("\n[%d characters left out]\n", c.OutputChars-excerptStart-excerptEnd) +
		string(runes[c.OutputChars-excerptEnd:])
}

// Fingerprint is the same for the same tool and input.
func Fingerprint(tool string, input []byte) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(tool))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write(input)
	return h.Sum64()
}

// Conversation is the same for a session, its subagents and its forks. Count
// this to say how often something happened, never sessions.
func (s *Session) Conversation() string {
	if s.Origin != "" {
		return s.Origin
	}
	return s.ID
}

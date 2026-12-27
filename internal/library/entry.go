package library

import (
	"fmt"
	"strings"
	"sync"

	"github.com/cot-intelligence/cli/internal/redact"
	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/text"
)

// Where says which kind of entry to look in.
type Where string

// The kinds of entry.
const (
	Anywhere   Where = ""
	InMessages Where = "messages"
	InReplies  Where = "replies"
	InTools    Where = "tools"
	InSetup    Where = "setup"
	inOther    Where = "other"
)

// How much of an entry an outline shows. The person's own words matter most.
const (
	outlineMessage = 2000
	outlineReply   = 600
	outlineCall    = 240
	outlineError   = 300
)

type entry struct {
	where Where
	// label says who acted. raw is the main text, and result what a tool gave back.
	label, raw, result string
	limit              int
	failed             bool
	// clean caches the redacted text, which is slow to make.
	clean, cleanResult string
	once               sync.Once
}

func newEntry(e *session.Event) *entry {
	switch e.Kind {
	case session.Prompt:
		label := "ME: "
		if e.MidTurn {
			label = "ME (while the agent worked): "
		}
		return &entry{where: InMessages, label: label, raw: e.Text, limit: outlineMessage}
	case session.Command:
		return &entry{where: InMessages, label: "ME ran ", raw: "/" + e.Text, limit: outlineMessage}
	case session.Interrupt:
		return &entry{where: InMessages, label: "ME: ", raw: "[stopped the agent]", limit: outlineMessage}
	case session.Reply:
		return &entry{where: InReplies, label: "AGENT: ", raw: e.Text, limit: outlineReply}
	case session.Compaction:
		return &entry{where: inOther, raw: fmt.Sprintf("[conversation cut down to a summary, about %s dropped]", text.Count(e.DroppedTokens, "token")), limit: outlineCall}
	case session.Tool:
		c := e.Call
		label := fmt.Sprintf("TOOL %s (%s, %s): ", c.Tool, outcome(c.Outcome), text.Count(c.OutputChars, "character"))
		return &entry{where: InTools, label: label, raw: c.Target, result: c.Output, limit: outlineCall, failed: c.Outcome == session.Failed}
	}
	return &entry{where: inOther}
}

func outcome(o session.Outcome) string {
	switch o {
	case session.Succeeded:
		return "ok"
	case session.Failed:
		return "FAILED"
	case session.Blocked:
		return "BLOCKED"
	}
	return "no result"
}

func (e *entry) redact() {
	e.once.Do(func() {
		e.clean, e.cleanResult = redact.Text(e.raw), redact.Text(e.result)
	})
}

func (e *entry) outline() string {
	e.redact()
	if e.where == InSetup {
		return cut(e.clean, outlineMessage)
	}
	s := e.label + cut(oneLine(e.clean), e.limit)
	if e.failed {
		s += " => " + cut(oneLine(e.cleanResult), outlineError)
	}
	return s
}

func (e *entry) full() string {
	e.redact()
	s := e.label + e.clean
	if e.cleanResult != "" {
		s += "\nRESULT: " + e.cleanResult
	}
	return s
}

// holds reports whether a quote, already squashed, is in the entry. Agents
// often quote the label along with the text.
func (e *entry) holds(quote string) bool {
	return strings.Contains(squash(e.full()), quote) || strings.Contains(squash(e.outline()), quote)
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

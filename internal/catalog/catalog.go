// Package catalog lists the community tools and skills that cot may suggest.
// A model working from memory can invent packages, so it may only pick from here.
package catalog

import "slices"

// Entry is one tool or skill.
type Entry struct {
	Name   string
	Source string
	// Helps says which problem it is for.
	Helps string
}

const (
	pocock = "https://github.com/mattpocock/skills"
	osmani = "https://github.com/addyosmani/agent-skills"
)

// Entries is a starter list. Each was checked against its repository on
// 2026-12-25; none has had a security review.
var Entries = []Entry{
	{"rtk", "https://github.com/rtk-ai/rtk", "Long command output fills the context. It shortens output before the agent reads it."},
	{"ponytail", "https://github.com/DietrichGebert/ponytail", "The agent writes more code than needed."},
	{"grill-me", pocock, "Requirements arrive late. The agent questions you before it starts."},
	{"to-tickets", pocock, "Large tasks start without a plan. It breaks work into steps."},
	{"diagnosing-bugs", pocock, "The agent repeats a failing fix. It looks for the cause first."},
	{"tdd", pocock, "The agent says it is done without checking. Tests come first."},
	{"handoff", pocock, "Long sessions lose track. It carries the context into a new session."},
	{"git-guardrails-claude-code", pocock, "Risky git commands. Hooks block them."},
	{"interview-me", osmani, "Requirements arrive late. The agent questions you before it starts."},
	{"planning-and-task-breakdown", osmani, "Large tasks start without a plan."},
	{"debugging-and-error-recovery", osmani, "The agent repeats a failing fix."},
	{"test-driven-development", osmani, "The agent says it is done without checking."},
	{"context-engineering", osmani, "Long sessions lose track."},
}

// Find returns the entry with a name.
func Find(name string) (Entry, bool) {
	i := slices.IndexFunc(Entries, func(e Entry) bool { return e.Name == name })
	if i < 0 {
		return Entry{}, false
	}
	return Entries[i], true
}

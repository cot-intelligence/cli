// Package area says what cot looks for. Each area is only a description: what
// to count, what to investigate, and which kinds of fix may follow. Everything
// else works the same for all of them, so a new idea is a new entry here.
package area

import (
	"slices"

	"github.com/cot-intelligence/cli/internal/finding"
)

// Area is one thing cot can help with.
type Area struct {
	ID   string
	Name string
	// Checks are the IDs of the local checks that give leads for this area.
	Checks []string
	// Brief tells the investigating agent what to look for. Every question in
	// it must be answered, if only with "nothing found".
	Brief string
	// Fixes are the kinds that fit, from strong to weak.
	Fixes []finding.FixKind
}

// All lists the areas, in the order they are shown.
var All = []Area{
	{
		ID: "patterns", Name: "Your patterns",
		Checks: []string{"go-aheads", "repeated-request"},
		Brief: `What does the person keep typing, and how could they stop having to?
Read all of their messages first; that is your main material.
- Which requests come back in different words, such as "commit it", "push" and "ship it"? Group them by meaning.
- Where do they keep saying "continue", "yes" or "go ahead"? Look at what the agent did just before: did it stop too early, ask needlessly, or was the task too large for one go?
- Which correction or preference do they repeat, such as tone, format or a tool to use?
- Which details do they always add afterwards that could have been in the first message?
A good fix is a command that says it for them. If a preference only concerns one kind of work, such as design or writing, it is a skill.`,
		Fixes: []finding.FixKind{finding.Command, finding.Skill, finding.Instruction},
	},
	{
		ID: "agent", Name: "The agent's behavior",
		Checks: []string{"repeated-failure", "unchecked-edits"},
		Brief: `Where does the agent let the person down in the same way more than once?
- Does it say something is done or works when it did not check, and the person then finds a problem?
- Does it repeat a failing step without looking for the cause?
- Does it do more than asked, or something other than asked?
- Does it start changing things before it understands them?
Look at what the person writes right after the agent finishes: that is where disappointment shows.
Not running something is fine when the agent said so and had a reason.`,
		Fixes: []finding.FixKind{finding.Guard, finding.Setting, finding.Skill, finding.Instruction},
	},
	{
		ID: "instructions", Name: "Instructions",
		Brief: `How well do the instruction files (CLAUDE.md, AGENTS.md and what they import) work?
Read those setup files first, then compare them with the sessions.
- Which rule is ignored in practice? Quote the rule and a session that breaks it.
- What does the person explain again and again that no file says?
- What does the agent look up at the start of many sessions, such as how to run or build a project?
- Which rules contradict each other, are out of date, or are too vague to follow?`,
		Fixes: []finding.FixKind{finding.Guard, finding.Setting, finding.Skill, finding.Instruction},
	},
	{
		ID: "workflows", Name: "Workflows",
		Brief: `Which work of several steps does the person or the agent do by hand each time?
- Look for the same sequence of commands or requests in several sessions, such as build, install, restart and check.
- Which steps get forgotten and then asked for?
- Where was a script written, used once and lost, then written again?
A good fix is a command that does all the steps with the real commands from the sessions.`,
		Fixes: []finding.FixKind{finding.Command, finding.Skill},
	},
	{
		ID: "skills", Name: "Skills and tools",
		Checks: []string{"unused-skills"},
		Brief: `Do the installed skills, plugins and MCP servers fit how the person works?
- Which installed one would have helped in a real session but was not used?
- Which ones overlap, so the agent has to guess?
- Which problem in the sessions would a tool from the reviewed list solve? Suggest nothing that is not on that list.
- Where would only one part of a skill help? Then draft a short skill with just that part, using the project's real commands.
Do not list unused skills one by one; a local check already counts them.`,
		Fixes: []finding.FixKind{finding.Skill, finding.Tool, finding.Instruction},
	},
	{
		ID: "cost", Name: "Cost",
		Checks: []string{"long-output", "overlong-session"},
		Brief: `What makes sessions cost more, or lose more context, than they need to?
- Are the strongest models used for simple work? The overview names the models.
- Which commands print far more than the agent uses?
- Which sessions mix unrelated tasks until the conversation has to be cut down, and what got lost?
- Is the same material read again and again?
Never estimate money or time saved.`,
		Fixes: []finding.FixKind{finding.Guard, finding.Tool, finding.Instruction},
	},
	{
		ID: "security", Name: "Security",
		Checks: []string{"secret-read", "secret-typed", "risky-command", "remote-script"},
		Brief: `What could expose a secret, destroy work or run untrusted code?
- Are secrets typed into messages, printed by commands or written into files? They appear as [hidden].
- Which risky commands ran without the person asking for them?
- Which permission settings are wider than the sessions show is needed?
- Does the agent act on instructions that came from a web page or file?
Prefer a guard, or a permission rule that blocks the action or asks first: an instruction is only a request. Block what is never right, and ask first for what the person sometimes wants.`,
		Fixes: []finding.FixKind{finding.Guard, finding.Setting, finding.Instruction},
	},
	{
		ID: "other", Name: "Anything else",
		Brief: `Find what nobody thought to ask about.
Other agents already cover repeated requests, the agent's mistakes, instruction files, workflows, skills, cost and security, so look past those.
Read a few whole sessions, chosen for variety, and ask: what would an experienced colleague point out if they had watched over this person's shoulder?
Report only what would surprise the person and that they can act on.`,
		Fixes: []finding.FixKind{finding.Guard, finding.Setting, finding.Command, finding.Skill, finding.Instruction},
	},
}

// OfCheck returns the ID of the area that a local check belongs to.
func OfCheck(check string) string {
	for _, a := range All {
		if slices.Contains(a.Checks, check) {
			return a.ID
		}
	}
	return ""
}

// Name returns the name of the area with an ID.
func Name(id string) string {
	for _, a := range All {
		if a.ID == id {
			return a.Name
		}
	}
	return id
}

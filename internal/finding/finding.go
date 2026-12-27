// Package finding is what cot reports, whether a local check or an
// investigating agent found it.
package finding

import (
	"slices"
	"time"

	"github.com/cot-intelligence/cli/internal/session"
)

// Subject says whose behavior a finding is about.
type Subject string

// The subjects of a finding.
const (
	You   Subject = "you"
	Agent Subject = "agent"
)

// Finding is something worth changing. Parts of it quote sessions, with secrets
// already hidden, so it is safe to show.
type Finding struct {
	// ID is a short name that stays the same between runs.
	ID string `json:"id"`
	// Area is the ID of the area it belongs to.
	Area     string  `json:"area"`
	Subject  Subject `json:"subject"`
	Security bool    `json:"security"`
	// Title says what happens, and Impact what it leads to.
	Title    string     `json:"title"`
	Impact   string     `json:"impact"`
	Sessions int        `json:"sessions"`
	Count    int        `json:"count"`
	Causes   Breakdown  `json:"causes"`
	Evidence []Evidence `json:"evidence"`
	// Counted is set when a local check counted every case. Otherwise Sessions is
	// only as many as an agent gave examples of.
	Counted bool `json:"counted"`
	// Investigated is set when an agent looked into it.
	Investigated bool `json:"investigated"`
	// Challenge is what came of trying to prove it wrong. It is nil if nobody did.
	Challenge *Challenge `json:"challenge,omitempty"`
	// Fix is a change that is ready to use.
	Fix *Fix `json:"fix,omitempty"`
	// Measure finds this behavior again, to see whether it changes.
	Measure *Measure `json:"measure,omitempty"`
	Trend   *Trend   `json:"trend,omitempty"`
	// Fixed is set once cot has made the fix, and SeenSince counts how often it
	// was seen after that.
	Fixed     time.Time `json:"fixed,omitzero"`
	SeenSince int       `json:"seen_since,omitempty"`
}

// Challenge says why a finding held up, or what speaks against it.
type Challenge struct {
	Reason string `json:"reason"`
	// Doubt is set if it was not confirmed, but is too serious to leave out.
	Doubt bool `json:"doubt,omitempty"`
	// Passed is in how many runs in a row it held up, as far as that matters.
	Passed int `json:"passed,omitempty"`
	// Failed is how many opinions in a row were against it since.
	Failed int `json:"failed,omitempty"`
}

// EnoughOpinions is how many runs have to agree.
const EnoughOpinions = 2

// Passes returns Passed. One that was saved before these were counted held up once.
func (c Challenge) Passes() int { return max(1, c.Passed) }

// Established reports whether enough runs agreed that it holds.
func (c *Challenge) Established() bool {
	return c != nil && !c.Doubt && c.Passes() >= EnoughOpinions
}

// Evidence is one place something was seen.
type Evidence struct {
	SessionID string `json:"session_id,omitempty"`
	Path      string `json:"path,omitempty"`
	Dir       string `json:"dir,omitempty"`
	// Agent is the one that was used, or whose setup it is, if that is known.
	Agent  string    `json:"agent,omitempty"`
	Time   time.Time `json:"time,omitzero"`
	Detail string    `json:"detail"`
}

// Share is one cause's part of a finding, such as a command or a project.
type Share struct {
	Label string `json:"label"`
	Value int    `json:"value"`
}

// Breakdown says what a finding is made of, largest first.
type Breakdown struct {
	// Unit is what the values count, in the singular, such as "token".
	Unit   string  `json:"unit"`
	Shares []Share `json:"shares"`
}

// FixKind is a way to change a behavior.
type FixKind string

// The kinds of fix. cot makes all of them itself, except for the last two.
const (
	Instruction FixKind = "instruction" // a rule in CLAUDE.md or AGENTS.md
	Command     FixKind = "command"     // a slash command
	Skill       FixKind = "skill"       // a new or tailored skill
	Setting     FixKind = "setting"     // permission rules that block or ask
	Guard       FixKind = "guard"       // a protection that comes with cot
	CleanUp     FixKind = "clean-up"    // skills to keep out of the way
	Alias       FixKind = "alias"       // a line for the shell, which only cot itself comes up with
	Tool        FixKind = "tool"        // a reviewed community tool
	Manual      FixKind = "manual"      // something only the person can do
)

// Fix is a change that is ready to be made.
type Fix struct {
	Kind FixKind `json:"kind"`
	// Agents are those it is for. Read them with For.
	Agents []string `json:"agents,omitempty"`
	// About says in one sentence what is different afterwards.
	About string `json:"about"`
	// Dir is the project it belongs in. It is empty for all projects.
	Dir string `json:"dir,omitempty"`
	// Name is the name of a command, skill, guard or tool.
	Name string `json:"name,omitempty"`
	// Text is what an instruction, command or skill says.
	Text string `json:"text,omitempty"`
	// Deny and Ask are permission rules: never, and only after a yes.
	Deny []string `json:"deny,omitempty"`
	Ask  []string `json:"ask,omitempty"`
	// Hide are skills that should only load when their name is typed.
	Hide []string `json:"hide,omitempty"`
	// URL is where a tool comes from.
	URL string `json:"url,omitempty"`
}

// Measure describes how to find a behavior by searching.
type Measure struct {
	// Pattern is a regular expression that ignores case.
	Pattern string `json:"pattern"`
	// In is the kind of entry to search, as in library.Where.
	In string `json:"in"`
}

// Trend compares how common a finding is with an earlier run.
type Trend struct {
	Since time.Time `json:"since"`
	// Before and Now are the percentage of sessions it was seen in.
	Before int `json:"before"`
	Now    int `json:"now"`
}

// Find returns the finding with an ID, or nil.
func Find(findings []Finding, id string) *Finding {
	i := slices.IndexFunc(findings, func(f Finding) bool { return f.ID == id })
	if i < 0 {
		return nil
	}
	return &findings[i]
}

// Stronger returns the fix that does more, given an agent's own and the one of
// the local check it is about. An instruction is only a request, so it never
// takes the place of something that Claude Code enforces. A clean-up is a list
// that only the local check keeps up to date.
func Stronger(own, local *Fix) *Fix {
	if own == nil || own.Kind == CleanUp || local != nil && own.Kind == Instruction && (local.Kind == Guard || local.Kind == Setting) {
		return local
	}
	return own
}

// Same reports whether two fixes change the same.
func (f *Fix) Same(other *Fix) bool {
	return f != nil && f == other || f.Covers(other) && other.Covers(f)
}

// With returns the fix for the agents that something was seen in. It does not
// change the original, which can be shared.
func (f *Fix) With(agents []string) *Fix {
	if f == nil {
		return nil
	}
	own := *f
	own.Agents = agents
	return &own
}

// Agents returns the agents in which something was seen, without repeats.
func Agents(evidence []Evidence) []string {
	var agents []string
	for _, e := range evidence {
		if e.Agent != "" && !slices.Contains(agents, e.Agent) {
			agents = append(agents, e.Agent)
		}
	}
	slices.Sort(agents)
	return agents
}

// Missing returns those of the agents that the fix is not for.
func (f *Fix) Missing(agents []string) []string {
	return slices.DeleteFunc(slices.Clone(agents), func(a string) bool { return slices.Contains(f.For(), a) })
}

// For returns the agents that a fix is for. Those saved before cot knew more
// than one were all for the first it knew, and so are skills to clean up.
func (f *Fix) For() []string {
	if len(f.Agents) == 0 || f.Kind == CleanUp {
		return []string{session.ClaudeCode}
	}
	return f.Agents
}

// Covers reports whether a fix does everything that another would, so that the
// other is not needed any more. In doubt it does not.
func (f *Fix) Covers(other *Fix) bool {
	if f == nil || other == nil || f.Kind != other.Kind || f.Dir != "" && f.Dir != other.Dir || len(f.Missing(other.Agents)) > 0 {
		return false
	}
	switch f.Kind {
	case Guard:
		return f.Name == other.Name
	case Setting:
		// What is never allowed does not need a question first.
		strict := slices.Concat(f.Deny, f.Ask)
		return !slices.ContainsFunc(other.Deny, func(r string) bool { return !slices.Contains(f.Deny, r) }) &&
			!slices.ContainsFunc(other.Ask, func(r string) bool { return !slices.Contains(strict, r) })
	}
	return f.Text != "" && f.Text == other.Text
}

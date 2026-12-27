package cli

import (
	"cmp"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/spf13/pflag"

	"github.com/cot-intelligence/cli/internal/analysis"
	"github.com/cot-intelligence/cli/internal/session"
)

// options holds the flags every command shares.
type options struct {
	since days
	// usual is how far back the person chose to look, or 0.
	usual   days
	project string
	global  bool
	json    bool

	ai, noAI, fresh bool
	model           string
	// investigator is the coding agent that investigates.
	investigator string
	budget       float64
	// runBudget is the limit for all agents together.
	runBudget float64
	// sessions is whose sessions to look at.
	sessions agentName
	// usualSessions is what the person chose for that.
	usualSessions agentName
}

// registerInvestigation adds the options for how agents investigate.
func (o *options) registerInvestigation(flags *pflag.FlagSet) {
	flags.BoolVar(&o.noAI, "no-ai", false, "do not start agents; show local checks and saved results")
	flags.BoolVar(&o.ai, "ai", false, "let agents investigate without asking, also from a script")
	flags.BoolVar(&o.fresh, "fresh", false, "investigate every area again")
	flags.StringVar(&o.model, "model", defaultModel, "model that investigates; for OpenCode written as provider/model")
	flags.Float64Var(&o.budget, "budget", defaultBudget, "spending limit for each agent, in dollars at API prices")
	flags.Float64Var(&o.runBudget, "run-budget", defaultRunBudget, "spending limit for the whole run, in dollars at API prices")
}

func (o *options) register(flags *pflag.FlagSet) {
	o.since = defaultDays
	flags.Var(&o.since, "since", "how far back to look, such as 7d or 4w")
	flags.StringVar(&o.project, "project", "", "look at the project in this directory")
	flags.BoolVar(&o.global, "global", false, "look at every project")
	flags.Var(&o.sessions, "sessions", "whose sessions to look at: claude, opencode or all")
	flags.BoolVar(&o.json, "json", false, "print JSON")
}

func (o *options) scope() analysis.Scope {
	return analysis.Scope{Project: o.project, Global: o.global, Days: int(o.since), Agent: string(o.sessions)}
}

// pace says how much of a plan an investigation may use, and how fast.
func (o *options) pace() analysis.Pace {
	pace := analysis.Pace{AtOnce: 4, AgentUSD: o.budget, RunUSD: o.runBudget}
	if o.investigator == session.OpenCode {
		// Its plans can be small. One after another, what is done is done.
		pace.AtOnce = 1
	}
	return pace
}

// flags returns the options that decide which sessions are looked at, as they
// would be typed.
func (o *options) flags() string {
	var b strings.Builder
	if o.global {
		b.WriteString(" --global")
	}
	if o.project != "" {
		b.WriteString(" --project " + shellQuote(o.project))
	}
	if o.since != cmp.Or(o.usual, defaultDays) {
		b.WriteString(" --since " + o.since.String())
	}
	if o.sessions != o.usualSessions {
		b.WriteString(" --sessions " + o.sessions.String())
	}
	return b.String()
}

var needsQuotes = regexp.MustCompile(`[^\w./~-]`)

func shellQuote(s string) string {
	if !needsQuotes.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

const defaultDays = 30

// days is a flag value counted in whole days.
type days int

func (d *days) String() string { return strconv.Itoa(int(*d)) + "d" }

func (*days) Type() string { return "days" }

func (d *days) Set(s string) error {
	unit := 1
	number := strings.TrimSuffix(s, "d")
	if weeks, ok := strings.CutSuffix(s, "w"); ok {
		unit, number = 7, weeks
	}
	n, err := strconv.Atoi(number)
	// The upper limit keeps the date arithmetic far from overflowing.
	if err != nil || n < 1 || n > 36500 {
		return errors.New("use a number of days or weeks, such as 7d or 4w")
	}
	*d = days(n * unit)
	return nil
}

// agentName is a flag value that names a coding agent, or is empty for all.
type agentName string

func (a *agentName) String() string {
	switch *a {
	case session.ClaudeCode:
		return "claude"
	case session.OpenCode:
		return "opencode"
	}
	return "all"
}

func (*agentName) Type() string { return "agent" }

func (a *agentName) Set(s string) error {
	switch s {
	case "claude":
		*a = session.ClaudeCode
	case "opencode":
		*a = session.OpenCode
	case "all":
		*a = ""
	default:
		return errors.New("use claude, opencode or all")
	}
	return nil
}

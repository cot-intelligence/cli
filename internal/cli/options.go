package cli

import (
	"cmp"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/spf13/pflag"

	"github.com/cot-intelligence/cli/internal/analysis"
	"github.com/cot-intelligence/cli/internal/harness"
)

// options holds the flags every command shares.
type options struct {
	since days
	// usual is how far back the person chose to look, or 0.
	usual   days
	project string
	global  bool
	// sessions is whose sessions to look at.
	sessions sessionsOf
	json     bool

	ai, noAI, fresh bool
	// harness is the ID of the coding agent that investigates, and model what it
	// uses. Empty is what the person chose, or the first that is installed.
	harness, model string
	budget         float64
	// runBudget is the limit for all agents together.
	runBudget float64
}

// registerInvestigation adds the options for how agents investigate.
func (o *options) registerInvestigation(flags *pflag.FlagSet) {
	flags.BoolVar(&o.noAI, "no-ai", false, "do not start agents; show local checks and saved results")
	flags.BoolVar(&o.ai, "ai", false, "let agents investigate without asking, also from a script")
	flags.BoolVar(&o.fresh, "fresh", false, "investigate every area again")
	flags.StringVar(&o.harness, "harness", "", "coding agent that investigates: "+strings.Join(harnessIDs(), " or "))
	flags.StringVar(&o.model, "model", "", "model that it uses, as that agent writes it")
	flags.Float64Var(&o.budget, "budget", defaultBudget, "spending limit for each agent, in dollars at API prices")
	flags.Float64Var(&o.runBudget, "run-budget", defaultRunBudget, "spending limit for the whole run, in dollars at API prices")
}

func (o *options) register(flags *pflag.FlagSet) {
	o.since = defaultDays
	flags.Var(&o.since, "since", "how far back to look, such as 7d or 4w")
	flags.StringVar(&o.project, "project", "", "look at the project in this directory")
	flags.BoolVar(&o.global, "global", false, "look at every project")
	flags.Var(&o.sessions, "sessions", "whose sessions to look at: "+strings.Join(harnessIDs(), ", ")+" or all")
	flags.BoolVar(&o.json, "json", false, "print JSON")
}

func (o *options) scope() analysis.Scope {
	return analysis.Scope{Project: o.project, Global: o.global, Days: int(o.since), Agent: string(o.sessions)}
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
	if o.sessions != "" {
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

// sessionsOf is a flag value with the name of a coding agent, or "" for all. A
// person types its ID.
type sessionsOf string

func (o *sessionsOf) String() string {
	for _, h := range harness.All("") {
		if h.Name == string(*o) {
			return h.ID
		}
	}
	return "all"
}

func (*sessionsOf) Type() string { return "agent" }

func (o *sessionsOf) Set(s string) error {
	if s == "all" {
		*o = ""
		return nil
	}
	for _, h := range harness.All("") {
		if h.ID == s {
			*o = sessionsOf(h.Name)
			return nil
		}
	}
	return errors.New("use " + strings.Join(harnessIDs(), ", ") + " or all")
}

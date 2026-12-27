package cli

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/pflag"

	"github.com/cot-intelligence/cli/internal/browse"
	"github.com/cot-intelligence/cli/internal/memory"
	"github.com/cot-intelligence/cli/internal/session"
)

const (
	on, off   = "on", "off"
	showAgain = "show again"
	// everyAgent stands for the sessions of every coding agent.
	everyAgent = "all"

	defaultModel  = "sonnet"
	defaultBudget = 1

	// defaultRunBudget is the limit for all agents of a run together.
	defaultRunBudget = 10
)

var (
	dayChoices       = []int{7, 14, 30, 90}
	modelChoices     = []string{"haiku", defaultModel, "opus"}
	budgetChoices    = []float64{0.5, defaultBudget, 2, 5}
	runBudgetChoices = []float64{1, 2, 5, defaultRunBudget, 25}
)

// follow uses the person's settings for what no flag decides.
func (o *options) follow(s memory.Settings, flags *pflag.FlagSet) {
	o.investigator = cmp.Or(s.Investigator, session.ClaudeCode)
	o.usualSessions = agentName(s.Sessions)
	if !flags.Changed("sessions") {
		o.sessions = o.usualSessions
	}
	if s.Days > 0 {
		o.usual = days(s.Days)
		if !flags.Changed("since") {
			o.since = o.usual
		}
	}
	if model := modelOf(s); model != "" && !flags.Changed("model") {
		o.model = model
	}
	if s.BudgetUSD > 0 && !flags.Changed("budget") {
		o.budget = s.BudgetUSD
	}
	if s.RunBudgetUSD > 0 && !flags.Changed("run-budget") {
		o.runBudget = s.RunBudgetUSD
	}
}

// modelOf returns the model that was chosen for the agent that investigates.
func modelOf(s memory.Settings) string {
	if s.Investigator == session.OpenCode {
		return s.OpenCodeModel
	}
	return s.Model
}

func dayText(n int) string { return fmt.Sprintf("%d days", n) }

func dollars(d float64) string {
	return "$" + strings.TrimSuffix(strconv.FormatFloat(d, 'f', 2, 64), ".00")
}

func onOff(b bool) string {
	if b {
		return on
	}
	return off
}

func texts[T any](list []T, text func(T) string) []string {
	var all []string
	for _, v := range list {
		all = append(all, text(v))
	}
	return all
}

// settings lists what the person can change on the screen.
func (a *app) settings(m *memory.Memory) []browse.Setting {
	s := m.Settings
	models := a.machine.OpenCodeModels(context.Background())
	openCode := s.Investigator == session.OpenCode
	list := []browse.Setting{a.investigatorSetting(m, models)}
	_, err := os.Stat(a.machine.OpenCodeDB)
	both := a.machine.OpenCodeDB != "" && err == nil
	if both || s.Sessions != "" {
		about := "Whose sessions the quick checks and the agent look at. Each choice has results of its own, so a change starts a new investigation."
		if openCode {
			about += " Parts of the sessions you choose go to the provider of " + s.OpenCodeModel + "."
		}
		list = append(list, browse.Setting{
			ID: "sessions", Name: "Sessions to study", Value: cmp.Or(s.Sessions, everyAgent), Values: []string{everyAgent, session.ClaudeCode, session.OpenCode},
			About: about,
		})
	}
	if !openCode && s.Sessions != session.ClaudeCode && (m.OpenCode != nil || both) {
		allowed := ""
		if m.OpenCode != nil {
			allowed = onOff(*m.OpenCode)
		}
		list = append(list, browse.Setting{
			ID: "opencode", Name: "It may read OpenCode sessions", Value: allowed, Values: []string{on, off},
			About: "On: parts of your OpenCode sessions go to Anthropic too, also if you used another provider or a model of your own. Off: only cot's quick checks look at them.",
		})
	}
	period := cmp.Or(s.Days, defaultDays)
	budget := cmp.Or(s.BudgetUSD, defaultBudget)
	model, choices := cmp.Or(s.Model, defaultModel), modelChoices
	aboutModel := "A stronger model notices more, and uses more of your plan."
	aboutBudget := "An agent stops at about this much usage, at API prices. Most use far less."
	aboutRun := "All agents of a run together stop at about this much usage, at API prices. What is finished until then is kept, and the next start goes on with the rest."
	if openCode {
		model, choices = s.OpenCodeModel, models
		if !slices.Contains(choices, model) {
			choices = append([]string{model}, choices...)
		}
		aboutModel = "The models you used last in OpenCode. Parts of " + shared(s.Sessions) + " go to the provider named before the slash. Small models may fail to answer in the right form."
		if slices.ContainsFunc(choices, func(m string) bool { return strings.HasPrefix(m, goPlan) }) {
			aboutModel += " On the OpenCode Go plan, glm-5.3 lasts much longer than glm-5.4."
		}
		aboutBudget = "An agent stops at about this much usage, if OpenCode knows the price of the model. Otherwise it stops after 15 minutes."
		aboutRun += " It only works if OpenCode knows the price. A small plan can run out before that, also for your other work."
	}
	list = append(
		list,
		browse.Setting{
			ID: "days", Name: "Look back", Value: dayText(period), Values: texts(dayChoices, dayText),
			About: "How old a session can be. Each period has results of its own, so a change starts a new investigation.",
		},
		browse.Setting{
			ID: "model", Name: "Model that investigates", Value: model, Values: choices,
			About: aboutModel,
		},
		browse.Setting{
			ID: "budget", Name: "Limit for each agent", Value: dollars(budget), Values: texts(budgetChoices, dollars),
			About: aboutBudget,
		},
		browse.Setting{
			ID: "run-budget", Name: "Limit for a whole run", Value: dollars(cmp.Or(s.RunBudgetUSD, defaultRunBudget)),
			Values: texts(runBudgetChoices, dollars), About: aboutRun,
		},
	)
	if n := len(m.Dismissed); n > 0 {
		list = append(list, browse.Setting{
			ID: "hidden", Name: "Findings you hid", Value: fmt.Sprintf("%d hidden", n), Values: []string{showAgain},
			About: "Shows all of them again.",
		})
	} else {
		list = append(list, browse.Setting{
			ID: "hidden", Name: "Findings you hid", Value: "none", Values: []string{"none"},
			About: "Press x on a finding to hide it. You can bring it back here.",
		})
	}
	return list
}

// investigatorSetting offers the coding agents that are there. What they send
// and to whom is said before anyone can choose.
func (a *app) investigatorSetting(m *memory.Memory, models []string) browse.Setting {
	one := browse.Setting{ID: "investigator", Name: "Investigate using"}
	switch {
	case m.Settings.NoAI:
		one.Value = off
	case m.Settings.Investigator != "":
		one.Value = m.Settings.Investigator
	case m.Agreed:
		one.Value = session.ClaudeCode
	}
	var about []string
	if a.installed(session.ClaudeCode) || one.Value == session.ClaudeCode {
		one.Values = append(one.Values, session.ClaudeCode)
		about = append(about, "Claude Code: parts of your sessions go to Anthropic.")
	}
	if model := cmp.Or(m.Settings.OpenCodeModel, suggested(models)); model != "" && a.installed(session.OpenCode) || one.Value == session.OpenCode {
		one.Values = append(one.Values, session.OpenCode)
		about = append(about, "OpenCode: parts of "+shared(m.Settings.Sessions)+" go to the provider of "+model+".")
	}
	if len(one.Values) > 0 {
		about = append(about, "It can only read, uses your own account, and gets secrets hidden as far as cot recognizes them.")
	} else {
		about = append(about, "Install Claude Code, or use OpenCode 2 once, to choose it here.")
	}
	one.Values = append(one.Values, off)
	one.About = strings.Join(append(about, "Off: quick checks only, which send nothing."), " ")
	return one
}

// shared names the sessions that an agent of OpenCode gets to see.
func shared(sessions string) string {
	if sessions != "" {
		return "your " + sessions + " sessions"
	}
	return "all your sessions, also those of Claude Code,"
}

// goPlan is how models of OpenCode's own small plan start.
const goPlan = "opencode-go/"

// suggested picks a model of those that the person used, the latest first. On
// the Go plan it is the one that lasts, since an investigation reads a lot.
func suggested(models []string) string {
	const lasting = goPlan + "glm-5.3"
	switch {
	case len(models) == 0:
		return ""
	case strings.HasPrefix(models[0], goPlan) && slices.Contains(models, lasting):
		return lasting
	}
	return models[0]
}

// investigateWith records the choice of an agent, which is a yes to what it reads.
func (a *app) investigateWith(m *memory.Memory, agent string) {
	m.Settings.NoAI, m.Settings.Investigator = false, agent
	if agent == session.ClaudeCode {
		m.Agreed = true
	} else if m.Settings.OpenCodeModel == "" {
		m.Settings.OpenCodeModel = suggested(a.machine.OpenCodeModels(context.Background()))
	}
}

// set changes a setting and saves it. If that fails, nothing has changed.
func (a *app) set(m *memory.Memory, id, value string) (string, error) {
	old := *m
	switch id {
	case "investigator":
		if value == off {
			m.Settings.NoAI = true
		} else {
			a.investigateWith(m, value)
		}
	case "opencode":
		allowed := value == on
		m.OpenCode = &allowed
	case "sessions":
		if m.Settings.Sessions = value; value == everyAgent {
			m.Settings.Sessions = ""
		}
	case "days":
		if i := slices.Index(texts(dayChoices, dayText), value); i >= 0 {
			m.Settings.Days = dayChoices[i]
		}
	case "model":
		if m.Settings.Investigator == session.OpenCode {
			m.Settings.OpenCodeModel = value
		} else {
			m.Settings.Model = value
		}
	case "budget":
		if i := slices.Index(texts(budgetChoices, dollars), value); i >= 0 {
			m.Settings.BudgetUSD = budgetChoices[i]
		}
	case "run-budget":
		if i := slices.Index(texts(runBudgetChoices, dollars), value); i >= 0 {
			m.Settings.RunBudgetUSD = runBudgetChoices[i]
		}
	case "hidden":
		if value != showAgain {
			return "Nothing is hidden.", nil
		}
		m.Dismissed = map[string]time.Time{}
	}
	if err := a.memory.Save(m); err != nil {
		*m = old
		return "", err
	}
	return "Saved. It counts from the next time you start cot.", nil
}

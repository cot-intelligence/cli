package cli

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/pflag"

	"github.com/cot-intelligence/cli/internal/browse"
	"github.com/cot-intelligence/cli/internal/memory"
)

const (
	on, off   = "on", "off"
	showAgain = "show again"

	defaultBudget = 1

	// defaultRunBudget is the limit for all agents of a run together.
	defaultRunBudget = 10
)

var (
	dayChoices       = []int{7, 14, 30, 90}
	budgetChoices    = []float64{0.5, defaultBudget, 2, 5}
	runBudgetChoices = []float64{1, 2, 5, defaultRunBudget, 25}
)

// follow uses the person's settings for what no flag decides.
func (o *options) follow(s memory.Settings, flags *pflag.FlagSet) {
	if s.Days > 0 {
		o.usual = days(s.Days)
		if !flags.Changed("since") {
			o.since = o.usual
		}
	}
	if s.BudgetUSD > 0 && !flags.Changed("budget") {
		o.budget = s.BudgetUSD
	}
	if s.RunBudgetUSD > 0 && !flags.Changed("run-budget") {
		o.runBudget = s.RunBudgetUSD
	}
}

func dayText(n int) string { return fmt.Sprintf("%d days", n) }

func dollars(d float64) string {
	return "$" + strings.TrimSuffix(strconv.FormatFloat(d, 'f', 2, 64), ".00")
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
	ctx := context.Background()
	list := []browse.Setting{a.harnessSetting(m, a.ready(ctx, s))}
	if with, note, err := a.chosen(ctx, &options{}, s); note == "" && err == nil {
		models := with.Models(ctx)
		if !slices.Contains(models, with.model) {
			models = append([]string{with.model}, models...)
		}
		about := "Parts of your sessions go to whoever runs the model. A stronger one notices more, and uses more of your plan. A small one may fail to answer in the right form."
		list = append(list, browse.Setting{
			ID: "model", Name: "Model", Value: with.model, Values: models,
			About: strings.TrimSpace(about + " " + with.ModelHint),
		})
	}
	list = append(
		list,
		browse.Setting{
			ID: "days", Name: "Look back", Value: dayText(cmp.Or(s.Days, defaultDays)), Values: texts(dayChoices, dayText),
			About: "How old a session can be. Each period has results of its own, so a change starts a new investigation.",
		},
		browse.Setting{
			ID: "budget", Name: "Limit for each agent", Value: dollars(cmp.Or(s.BudgetUSD, defaultBudget)), Values: texts(budgetChoices, dollars),
			About: "An agent stops at about this much usage, at API prices. Most use far less.",
		},
		browse.Setting{
			ID: "run-budget", Name: "Limit for a whole run", Value: dollars(cmp.Or(s.RunBudgetUSD, defaultRunBudget)), Values: texts(runBudgetChoices, dollars),
			About: "All agents of a run together stop at about this much usage, if the harness knows the price of the model. A small plan can run out before that, also for your other work. What is finished is kept, and the next start goes on with the rest.",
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

// harnessSetting offers what can investigate. Who gets to see the sessions is
// said before anyone can choose.
func (a *app) harnessSetting(m *memory.Memory, ready []choice) browse.Setting {
	one := browse.Setting{ID: "harness", Name: "Analysis harness", Value: m.Settings.Harness}
	if m.Settings.NoAI {
		one.Value = off
	}
	var about []string
	for _, c := range ready {
		one.Values = append(one.Values, c.Name)
		about = append(about, "With "+c.Name+", parts of them go to "+c.receives()+".")
	}
	if len(ready) > 0 {
		about = append([]string{"The coding agent that studies your sessions, whichever agent they are from."}, about...)
		about = append(about, "It can only read, uses your own account, and gets secrets hidden as far as cot recognizes them.")
	} else {
		about = append(about, "Install and use "+strings.Join(a.harnessNames(), " or ")+" to choose it here.")
	}
	one.Values = append(one.Values, off)
	one.About = strings.Join(append(about, "Off: quick checks only, which send nothing."), " ")
	return one
}

// set changes a setting and saves it. If that fails, nothing has changed.
func (a *app) set(m *memory.Memory, id, value string) (string, error) {
	old := *m
	switch id {
	case "harness":
		m.Settings.NoAI = value == off
		for _, c := range a.ready(context.Background(), m.Settings) {
			if c.Name == value {
				m.Settings.Harness = value
				agree(m, c)
			}
		}
	case "model":
		if with, note, err := a.chosen(context.Background(), &options{}, m.Settings); note == "" && err == nil {
			m.Settings.Use(with.Name, value)
		}
	case "days":
		if i := slices.Index(texts(dayChoices, dayText), value); i >= 0 {
			m.Settings.Days = dayChoices[i]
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

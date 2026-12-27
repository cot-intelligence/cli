package cli

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/cot-intelligence/cli/internal/analysis"
	"github.com/cot-intelligence/cli/internal/area"
	"github.com/cot-intelligence/cli/internal/investigate"
	"github.com/cot-intelligence/cli/internal/memory"
	"github.com/cot-intelligence/cli/internal/text"
	"github.com/cot-intelligence/cli/internal/ui"
)

// analyze runs the whole analysis: local checks, then agents for the areas
// that are due, then the report.
func (a *app) analyze(cmd *cobra.Command, opts *options) error {
	ctx, out := cmd.Context(), cmd.OutOrStdout()
	m, err := a.memory.Load()
	if err != nil {
		return err
	}
	var material *analysis.Material
	first := a.asksFirst(cmd)
	if first {
		material, err = a.chooseStart(cmd, opts, m)
	} else {
		material, err = a.load(ctx, cmd.ErrOrStderr(), opts)
	}
	if err != nil || material == nil {
		return err
	}
	study, err := material.Study(opts.scope())
	if err != nil {
		return err
	}
	known := m.Scope(study.Report.Project, study.Report.Days, study.Report.Agent)

	agreed := len(m.Agreed)
	with, due, note, err := a.toInvestigate(cmd, opts, study, m, known)
	if err != nil {
		return err
	}
	if len(due) > 0 {
		progress := ui.NewProgress(cmd.ErrOrStderr())
		// The question that was just answered said all of it.
		progress.Continued = len(m.Agreed) > agreed
		about := text.Count(study.Report.Sessions, "session") + ", a few minutes"
		if len(due) < len(area.All) {
			about = fmt.Sprintf("%d of %d areas, the others are up to date", len(due), len(area.All))
		}
		if !slices.ContainsFunc(due, func(l analysis.Look) bool { return !l.Again }) {
			about = "A second look at what was found, a minute or two"
		}
		names := make([]string, len(due))
		for i, one := range due {
			names[i] = one.Name
		}
		runner, err := with.start(study.Report.Project, opts)
		if err != nil {
			return err
		}
		pace := analysis.Pace{AtOnce: with.AtOnce, AgentUSD: opts.budget, RunUSD: opts.runBudget}
		if !progress.Continued && !first {
			if err := announce(cmd.ErrOrStderr(), with, opts.atMost(len(due))); err != nil {
				return err
			}
		}
		progress.Start("Your "+with.Name+" is taking a look", about,
			names, "Choosing what matters most")
		doing := func(one area.Area, what string) { progress.Doing(one.Name, what) }
		done := func(done area.Area, r investigate.Result, err error) {
			switch {
			case analysis.Stopped(err):
				progress.Finish(done.Name, "not done: "+err.Error(), true)
			case err != nil:
				progress.Finish(done.Name, "failed: "+err.Error(), true)
			default:
				progress.Finish(done.Name, outcome(r), false)
				// Kept at once, whatever happens to the rest. Saving at the end
				// reports what is wrong.
				_ = a.memory.Save(m)
			}
		}
		err = study.Investigate(ctx, runner, m, known, due, pace, analysis.Watch{Doing: doing, Done: done})
		progress.Stop()
		// What was learned before an interruption is kept.
		if saveErr := a.memory.Save(m); err == nil {
			err = saveErr
		}
		if err != nil {
			return err
		}
	}
	study.Complete(m, known)
	if err := a.memory.Save(m); err != nil {
		return err
	}
	if opts.json {
		return writeJSON(out, study.Report)
	}
	if a.interactive && study.Report.Sessions > 0 {
		return a.openScreen(ctx, out, study.Report, m, note)
	}
	return writeReport(out, study.Report, opts.flags(), note)
}

// announce says who investigates, who gets to see the sessions, and what that
// can use up.
func announce(w io.Writer, with choice, limit float64) error {
	page := ui.NewScreen(w)
	page.Plain().Dim(fmt.Sprintf("Parts of your sessions go to %s. It stops at about %s of usage, if %s knows the price. A small plan can run out before that, also for your other work. Each area is kept once it is done, so you can stop with ctrl+c.", with.receives(), dollars(limit), with.Name))
	return page.Flush()
}

// outcome says in a few words how an area turned out.
func outcome(r investigate.Result) string {
	open := len(r.Open())
	words := text.Count(len(r.Findings), "finding")
	if open > 0 {
		words += fmt.Sprintf(", %d to recheck", open)
	}
	if n := len(r.Rejected); n > 0 {
		words += fmt.Sprintf(", %d left out", n)
	}
	return words
}

// toInvestigate decides which areas should be studied in this run, and with
// what. The note says why it is none, if that is not obvious.
func (a *app) toInvestigate(cmd *cobra.Command, opts *options, study *analysis.Study, m *memory.Memory, known *memory.Scope) (with choice, due []analysis.Look, note string, err error) {
	if opts.noAI || study.Report.Sessions == 0 {
		return with, nil, "", nil
	}
	if m.Settings.NoAI && !opts.ai {
		return with, nil, "No agent investigates, because you turned that off in the settings.", nil
	}
	with, note, err = a.chosen(cmd.Context(), opts, m.Settings)
	if err != nil {
		return with, nil, "", err
	}
	agreed := slices.Contains(m.Agreed, with.Name)
	if note == "" && !opts.ai && (!a.interactive || opts.json && !agreed) {
		return with, nil, "Add --ai to let your " + with.Name + " look for more.", nil
	}
	if due = study.Due(m, known, opts.fresh); len(due) == 0 || note != "" {
		return with, nil, note, nil
	}
	if agreed || opts.ai {
		return with, due, "", nil
	}
	yes, err := a.askToAgree(cmd, opts, with, len(due))
	if err != nil || !yes {
		return with, nil, "These are quick checks only. Start cot again to let " + with.Name + " look for more.", err
	}
	agree(m, with)
	return with, due, "", nil
}

// atMost is what a run over some areas can use up. Each takes up to three
// agents, and one more puts the findings in order.
func (o *options) atMost(areas int) float64 {
	return min(o.runBudget, o.budget*float64(3*areas+1))
}

func (a *app) askToAgree(cmd *cobra.Command, opts *options, with choice, areas int) (bool, error) {
	page := ui.NewScreen(cmd.OutOrStdout())
	page.Header("Get more out of your coding agent", "cot finds what to improve, and fixes it for you")
	c := page.Plain()
	c.Title("May " + with.Name + " read your past sessions to find what to improve?")
	c.Dim(fmt.Sprintf("That is all of them, from %s. Parts go to %s. It uses your own account there, and stops at about %s of usage, if %s knows the price. A small plan can run out before that, also for your other work. You can stop with ctrl+c, and what is done is kept. It can only read, and secrets are hidden as far as cot can recognize them. You are asked only once.",
		strings.Join(a.harnessNames(), " and "), with.receives(), dollars(opts.atMost(areas)), with.Name))
	if err := page.Flush(); err != nil {
		return false, err
	}
	return a.yes(cmd)
}

// yes waits for an answer. Anything but a yes is a no.
func (a *app) yes(cmd *cobra.Command) (bool, error) {
	if _, err := fmt.Fprint(cmd.OutOrStdout(), "  Yes or no? [y/N] "); err != nil {
		return false, err
	}
	var answer strings.Builder
	// One byte at a time, since what follows may answer the next question.
	for one := make([]byte, 1); ; {
		n, err := a.stdin.Read(one)
		if n == 1 && one[0] != '\n' {
			answer.Write(one)
		}
		if err != nil || n == 1 && one[0] == '\n' {
			break
		}
	}
	switch strings.ToLower(strings.TrimSpace(answer.String())) {
	case "y", "yes":
		return true, nil
	}
	return false, nil
}

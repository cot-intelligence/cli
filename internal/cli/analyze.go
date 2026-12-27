package cli

import (
	"bufio"
	"fmt"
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
	study, err := a.open(ctx, cmd.ErrOrStderr(), opts)
	if err != nil {
		return err
	}
	m, err := a.memory.Load()
	if err != nil {
		return err
	}
	known := m.Scope(study.Report.Project, study.Report.Days)

	due, note, err := a.toInvestigate(cmd, opts, study, m, known)
	if err != nil {
		return err
	}
	if len(due) > 0 {
		progress := ui.NewProgress(cmd.ErrOrStderr())
		names := make([]string, len(due))
		for i, one := range due {
			names[i] = one.Name
		}
		progress.Start("Your Claude Code is taking a look", fmt.Sprintf("%s, a few minutes. You can leave this open.", text.Count(study.Report.Sessions, "session")),
			names, "Choosing what matters most")
		doing := func(one area.Area, what string) { progress.Doing(one.Name, what) }
		done := func(done area.Area, r investigate.Result, err error) {
			if err != nil {
				progress.Finish(done.Name, "failed: "+err.Error(), true)
			} else {
				found := text.Count(len(r.Findings), "finding")
				if n := len(r.Rejected); n > 0 {
					found += fmt.Sprintf(", %d left out", n)
				}
				progress.Finish(done.Name, found, false)
			}
		}
		err := study.Investigate(ctx, a.runner(study.Report.Project, opts), m, known, due, analysis.Watch{Doing: doing, Done: done})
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

// toInvestigate decides which areas agents should study in this run. The note
// says why it is none, if that is not obvious.
func (a *app) toInvestigate(cmd *cobra.Command, opts *options, study *analysis.Study, m *memory.Memory, known *memory.Scope) (due []area.Area, note string, err error) {
	if opts.noAI || study.Report.Sessions == 0 {
		return nil, "", nil
	}
	if !opts.ai && (!a.interactive || opts.json && !m.Agreed) {
		return nil, "Add --ai to let your Claude Code look for more.", nil
	}
	if due = study.Due(known, opts.fresh); len(due) == 0 {
		return nil, "", nil
	}
	if a.runner(study.Report.Project, opts) == nil {
		return nil, "Install Claude Code to find more: the claude command was not found.", nil
	}
	if m.Agreed || opts.ai {
		return due, "", nil
	}
	agreed, err := a.askToAgree(cmd, opts, len(due))
	if err != nil || !agreed {
		return nil, "These are quick checks only. Start cot again to let Claude Code look for more.", err
	}
	m.Agreed = true
	return due, "", nil
}

func (a *app) askToAgree(cmd *cobra.Command, opts *options, areas int) (bool, error) {
	page := ui.NewScreen(cmd.OutOrStdout())
	page.Header("Get more out of your coding agent", "cot finds what to improve, and fixes it for you")
	c := page.Plain()
	c.Title("May Claude Code read your past sessions to find what to improve?")
	c.Dim(fmt.Sprintf("It uses your own Claude account and plan, and stops at about $%.0f of usage. It can only read, and secrets are hidden as far as cot can recognize them. You are asked only once.", opts.budget*float64(2*areas+1)))
	if err := page.Flush(); err != nil {
		return false, err
	}
	if _, err := fmt.Fprint(cmd.OutOrStdout(), "  Yes or no? [y/N] "); err != nil {
		return false, err
	}
	answer, _ := bufio.NewReader(a.stdin).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return true, nil
	}
	return false, nil
}

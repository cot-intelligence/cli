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
	"github.com/cot-intelligence/cli/internal/session"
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
	known := m.Scope(study.Report.Project, study.Report.Days, study.Report.Agent)

	due, note, err := a.toInvestigate(cmd, opts, study, m, known)
	if err != nil {
		return err
	}
	// look is what the agents get to see, and agentOpts how they are started.
	look, agentOpts := study, opts
	if len(due) > 0 && opts.investigator == session.ClaudeCode && study.UsesOpenCode() {
		allowed, err := a.mayReadOpenCode(cmd, opts, m)
		if err != nil {
			return err
		}
		switch {
		case allowed:
		case opts.sessions == session.OpenCode:
			due, note = nil, "These are quick checks only, since Claude Code may not read your OpenCode sessions. You can change that in the settings."
		default:
			theirs := *opts
			theirs.sessions = session.ClaudeCode
			agentOpts = &theirs
			if look, err = a.machine.Open(ctx, theirs.scope()); err != nil {
				return err
			}
			if due = look.Due(m, known, opts.fresh); look.Report.Sessions == 0 {
				due = nil
			}
			note = "Claude Code did not look at your OpenCode sessions. The quick checks did."
		}
	}
	if len(due) > 0 {
		progress := ui.NewProgress(cmd.ErrOrStderr())
		about := text.Count(look.Report.Sessions, "session") + ", a few minutes"
		if !slices.ContainsFunc(due, func(l analysis.Look) bool { return !l.Again }) {
			about = "A second look at what was found, a minute or two"
		}
		names := make([]string, len(due))
		for i, one := range due {
			names[i] = one.Name
		}
		pace := opts.pace()
		if err := warn(cmd.ErrOrStderr(), opts, pace); err != nil {
			return err
		}
		progress.Start("Your "+opts.investigator+" is taking a look", about,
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
		err := look.Investigate(ctx, a.runner(study.Report.Project, agentOpts), m, known, due, pace, analysis.Watch{Doing: doing, Done: done})
		progress.Stop()
		study.Report.Areas, study.Report.Stopped = look.Report.Areas, look.Report.Stopped
		study.Report.CostUSD, study.Report.Tokens = look.Report.CostUSD, look.Report.Tokens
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

// warn says what an investigation with OpenCode can do to a plan. Claude Code
// has its own limits, which leave room for other work.
func warn(w io.Writer, opts *options, pace analysis.Pace) error {
	if opts.investigator != session.OpenCode {
		return nil
	}
	page := ui.NewScreen(w)
	page.Plain().Dim(fmt.Sprintf("This uses %s and stops at about %s of usage, if OpenCode knows the price. A small plan can run out before that, also for your other work. One area is studied at a time and kept, so you can stop with ctrl+c.", opts.model, dollars(pace.RunUSD)))
	return page.Flush()
}

// outcome says in a few words how an area turned out.
func outcome(r investigate.Result) string {
	open := len(r.Open())
	words := text.Count(len(r.Findings), "finding")
	if open > 0 {
		words += fmt.Sprintf(", %d for a second look", open)
	}
	if n := len(r.Rejected); n > 0 {
		words += fmt.Sprintf(", %d left out", n)
	}
	return words
}

// toInvestigate decides which areas agents should study in this run. The note
// says why it is none, if that is not obvious.
func (a *app) toInvestigate(cmd *cobra.Command, opts *options, study *analysis.Study, m *memory.Memory, known *memory.Scope) (due []analysis.Look, note string, err error) {
	if opts.noAI || study.Report.Sessions == 0 {
		return nil, "", nil
	}
	if m.Settings.NoAI && !opts.ai {
		return nil, "No agent investigates, because you turned that off in the settings.", nil
	}
	agreed := m.Settings.Investigator != "" || m.Agreed
	if !agreed && !a.installed(session.ClaudeCode) && a.installed(session.OpenCode) {
		// Whoever has only OpenCode gets asked about that.
		if model := suggested(a.machine.OpenCodeModels(cmd.Context())); model != "" {
			opts.investigator = session.OpenCode
			if !cmd.Flags().Changed("model") {
				opts.model = model
			}
		}
	}
	if !opts.ai && (!a.interactive || opts.json && !agreed) {
		return nil, "Add --ai to let your " + opts.investigator + " look for more.", nil
	}
	if opts.investigator == session.OpenCode && !strings.Contains(opts.model, "/") {
		return nil, "", fmt.Errorf("OpenCode needs a model written as provider/model, not %q", opts.model)
	}
	if due = study.Due(m, known, opts.fresh); len(due) == 0 {
		return nil, "", nil
	}
	if a.runner(study.Report.Project, opts) == nil {
		return nil, "Install " + opts.investigator + " to find more, or choose another agent in the settings.", nil
	}
	// A script cannot be asked, so there it takes an earlier yes to OpenCode,
	// whose provider can be anyone.
	if agreed || opts.ai && opts.investigator == session.ClaudeCode {
		return due, "", nil
	}
	if !a.interactive || opts.json {
		return nil, "Start cot in a terminal once, to agree that OpenCode reads your sessions.", nil
	}
	yes, err := a.askToAgree(cmd, opts, len(due))
	if err != nil || !yes {
		return nil, "These are quick checks only. Start cot again to let " + opts.investigator + " look for more.", err
	}
	a.investigateWith(m, opts.investigator)
	return due, "", nil
}

func (a *app) askToAgree(cmd *cobra.Command, opts *options, areas int) (bool, error) {
	page := ui.NewScreen(cmd.OutOrStdout())
	page.Header("Get more out of your coding agent", "cot finds what to improve, and fixes it for you")
	c := page.Plain()
	c.Title("May " + opts.investigator + " read your past sessions to find what to improve?")
	where := "It uses your own Claude account and plan"
	if opts.investigator == session.OpenCode {
		where = "Parts of them go to the provider of " + opts.model + ". It uses your own account there, where a small plan can run out,"
	}
	c.Dim(fmt.Sprintf("%s and stops at about $%.0f of usage. It can only read, and secrets are hidden as far as cot can recognize them. You are asked only once.", where, min(opts.pace().RunUSD, opts.budget*float64(3*areas+1))))
	if err := page.Flush(); err != nil {
		return false, err
	}
	return a.yes(cmd)
}

// mayReadOpenCode reports whether Claude Code may read sessions of OpenCode.
// Those can be from another AI provider, or from a model on this machine, so a
// yes for the sessions of Claude Code is not enough.
func (a *app) mayReadOpenCode(cmd *cobra.Command, opts *options, m *memory.Memory) (bool, error) {
	if m.OpenCode != nil {
		return *m.OpenCode, nil
	}
	if !a.interactive || opts.json {
		return false, nil
	}
	page := ui.NewScreen(cmd.OutOrStdout())
	c := page.Plain()
	c.Title("May Claude Code read your OpenCode sessions too?")
	c.Dim("Parts of them go to Anthropic, also if you used another provider or a model of your own. If not, cot still runs its quick checks on them, which send nothing. You are asked only once.")
	if err := page.Flush(); err != nil {
		return false, err
	}
	allowed, err := a.yes(cmd)
	if err != nil {
		return false, err
	}
	m.OpenCode = &allowed
	return allowed, a.memory.Save(m)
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

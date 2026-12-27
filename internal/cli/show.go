package cli

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/cot-intelligence/cli/internal/behavior"
	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/ui"
)

const evidenceShown = 10

func newShowCmd(a *app, opts *options) *cobra.Command {
	var all bool
	cmd := &cobra.Command{
		Use:   "show <name>",
		Short: "Show where something was seen, and the change for it",
		Long: `Show where something was seen, and the change for it. Use a name that cot prints, such as
"cot show long-output". Values that look like secrets are hidden.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := args[0]
			study, _, err := a.known(cmd.Context(), cmd.ErrOrStderr(), opts)
			if err != nil {
				return err
			}
			r := study.Report
			found := finding.Find(r.Findings, id)
			if found == nil && !slices.Contains(behavior.IDs(), id) {
				return unknownFinding(id)
			}
			if opts.json {
				return writeJSON(cmd.OutOrStdout(), found)
			}
			page := ui.NewScreen(cmd.OutOrStdout())
			page.Header(scopeName(r), extent(r))
			if found == nil {
				page.Plain().Title(id + " was not seen often enough to report.")
			} else {
				a.writeDetails(page, *found, all)
			}
			return page.Flush()
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "show every place, not only the latest")
	return cmd
}

func (a *app) writeDetails(page *ui.Screen, f finding.Finding, all bool) {
	c := page.Plain()
	c.Title(f.Title)
	c.Dim(strings.TrimSpace(f.Seen() + " " + f.Impact))
	if f.Challenge != nil {
		label := "Why it held up: "
		if f.Challenge.Doubt {
			label = "Not certain: "
		}
		c.Text(label + f.Challenge.Reason)
	}
	page.Space()
	if f.Fix != nil {
		c.Heading(f.Fix.About)
		if place := a.place(*f.Fix); place != "" {
			c.Dim(place)
		}
		c.Block(strings.Join(f.Fix.Lines(), "\n"))
		page.Space()
	}

	places := slices.Clone(f.Evidence)
	slices.SortStableFunc(places, func(a, b finding.Evidence) int { return b.Time.Compare(a.Time) })
	if !all && len(places) > evidenceShown {
		places = places[:evidenceShown]
	}
	for _, p := range places {
		if p.SessionID == "" {
			c.Text(p.Detail)
			continue
		}
		c.Entry(p.Time.Local().Format("2006-01-02 15:04"), filepath.Base(p.Dir), p.Detail, p.SessionID)
	}
	if hidden := len(f.Evidence) - len(places); hidden > 0 {
		page.Space()
		c.Dim(fmt.Sprintf("%d more. Add --all to see them.", hidden))
	}
}

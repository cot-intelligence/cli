package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/cot-intelligence/cli/internal/analysis"
	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/text"
	"github.com/cot-intelligence/cli/internal/ui"
)

func newDoctorCmd(a *app, opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Show what cot can read, and what it cannot",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			d, err := a.machine.Diagnose(cmd.Context(), int(opts.since))
			if err != nil {
				return err
			}
			if opts.json {
				return writeJSON(cmd.OutOrStdout(), d)
			}
			return writeDiagnosis(cmd.OutOrStdout(), d)
		},
	}
}

func writeDiagnosis(w io.Writer, d *analysis.Diagnosis) error {
	page := ui.NewScreen(w)
	page.Header("Doctor", "")
	c := page.Plain()

	var rows [][2]string
	for _, a := range d.Agents {
		unit := "session file"
		if a.Name == session.OpenCode {
			unit = "session" // they are all in one file
		}
		rows = append(rows, [2]string{a.Name, text.Count(a.Files, unit) + " in " + a.Root})
	}
	rows = append(rows, [2]string{"Skills", fmt.Sprintf("%d installed", d.Skills)})
	if len(d.Unreadable) == 0 {
		rows = append(rows, [2]string{"Reading", "Every session file in this period could be read"})
	}
	c.Rows(rows)

	if len(d.Unreadable) > 0 {
		page.Space()
		problems := page.Section("PROBLEM", ui.Alert, "Some session files could not be read in full.")
		for _, u := range d.Unreadable {
			problems.Text(u.Path)
			problems.Dim(u.Reason)
		}
	}
	if len(d.Commands) > 1 {
		page.Space()
		c.Title("More than one cot is on your PATH. The first one runs:")
		for _, path := range d.Commands {
			c.Text(path)
		}
	}
	return page.Flush()
}

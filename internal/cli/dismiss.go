package cli

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/cot-intelligence/cli/internal/finding"
)

func newDismissCmd(a *app, opts *options) *cobra.Command {
	var undo bool
	cmd := &cobra.Command{
		Use:   "dismiss <name>",
		Short: "Stop showing a finding",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := args[0]
			study, m, err := a.known(cmd.Context(), cmd.ErrOrStderr(), opts)
			if err != nil {
				return err
			}
			var message string
			if undo {
				if _, ok := m.Dismissed[id]; !ok {
					return fmt.Errorf("%q is not dismissed", id)
				}
				delete(m.Dismissed, id)
				message = id + " will be shown again."
			} else {
				if finding.Find(study.Report.Findings, id) == nil {
					return unknownFinding(id)
				}
				m.Dismissed[id] = time.Now()
				message = id + " will not be shown again. Undo with: " + program() + " dismiss --undo " + id
			}
			if err := a.memory.Save(m); err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), message)
			return err
		},
	}
	cmd.Flags().BoolVar(&undo, "undo", false, "show it again")
	return cmd
}

func unknownFinding(id string) error {
	return fmt.Errorf("there is no finding %q here; run cot with the same flags to see the names", id)
}

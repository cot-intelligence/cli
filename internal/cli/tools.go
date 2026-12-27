package cli

import (
	"github.com/spf13/cobra"

	"github.com/cot-intelligence/cli/internal/library"
	"github.com/cot-intelligence/cli/internal/toolserver"
)

// newToolsCmd is what an investigating agent starts to read the material. It
// is not meant for people.
func newToolsCmd(a *app, opts *options) *cobra.Command {
	cmd := &cobra.Command{
		Use:    "tools",
		Short:  "Serve read-only tools to an investigating agent",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return toolserver.Serve(cmd.Context(), func() (*library.Library, error) {
				study, err := a.machine.Open(cmd.Context(), opts.scope())
				if err != nil {
					return nil, err
				}
				return study.Library, nil
			})
		},
	}
	return cmd
}

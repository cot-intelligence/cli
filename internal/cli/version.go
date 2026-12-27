package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/cot-intelligence/cli/internal/buildinfo"
)

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version of this binary",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), buildinfo.Name, buildinfo.String())
			return err
		},
	}
}

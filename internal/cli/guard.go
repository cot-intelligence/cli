package cli

import (
	"os"
	"os/exec"

	"github.com/spf13/cobra"

	"github.com/cot-intelligence/cli/internal/buildinfo"
	"github.com/cot-intelligence/cli/internal/guard"
)

// newGuardCmd is what Claude Code runs for a guard that a person added. It is
// not meant for people.
func newGuardCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:    "guard <name>",
		Short:  "Answer a hook of Claude Code",
		Hidden: true,
		Args:   cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return guard.Answer(args[0], a.stdin, cmd.OutOrStdout())
		},
	}
}

// installedAt is where Claude Code finds this program later on. The place on the
// PATH stays the same after an update, which the file it links to may not.
func installedAt() string {
	self, err := os.Executable()
	if err != nil {
		return ""
	}
	for _, name := range []string{buildinfo.Alias, buildinfo.Name} {
		if path, err := exec.LookPath(name); err == nil && sameFile(path, self) {
			return path
		}
	}
	return self
}

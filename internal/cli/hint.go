package cli

import (
	"github.com/spf13/cobra"

	tman "github.com/mad01/t-man"
	"github.com/mad01/t-man/internal/agentdoc"
)

// hintRunE wraps a command's RunE so any error it returns carries the
// pointer to `t-man doctor` exactly once, instead of every return site inside the
// command wrapping its own.
func hintRunE(run func(*cobra.Command, []string) error) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		return agentdoc.Hint(run(cmd, args), tman.Facts())
	}
}

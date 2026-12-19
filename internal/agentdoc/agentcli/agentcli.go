// Package agentcli builds the cobra `docs` command that prints the embedded
// operating doc. It lives beside agentdoc so agentdoc itself stays free of the
// cobra dependency.
package agentcli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/mad01/t-man/internal/agentdoc"
)

// DocsCommand returns the `docs` command: it renders doc (the embedded
// operating.md template) against f and prints it.
func DocsCommand(doc string, f agentdoc.Facts) *cobra.Command {
	return &cobra.Command{
		Use:   "docs",
		Short: fmt.Sprintf("Print the operating doc for agents and humans debugging %s", f.Bin),
		Long: fmt.Sprintf(`Print the embedded operating doc: how %s runs, where its state lives, the
known failure modes, and the first moves when something is off. Rendered from
the same defaults the binary runs with, so it cannot drift from the code.`, f.Bin),
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out, err := agentdoc.Render(doc, f)
			if err != nil {
				return err
			}
			fmt.Fprint(cmd.OutOrStdout(), out)
			return nil
		},
	}
}

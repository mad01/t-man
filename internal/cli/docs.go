package cli

import (
	tman "github.com/mad01/t-man"
	"github.com/mad01/t-man/internal/agentdoc/agentcli"
)

func init() {
	rootCmd.AddCommand(agentcli.DocsCommand(tman.OperatingDoc, tman.Facts()))
}

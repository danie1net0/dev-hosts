package cli

import (
	"github.com/spf13/cobra"
)

func newSitesListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the linked sites",
		Long:  `list shows every site linked with devhosts, with its local domain and the project directory it serves.`,
		Args:  cobra.NoArgs,
		Run: func(command *cobra.Command, arguments []string) {
			println("sites list called")
		},
	}
}

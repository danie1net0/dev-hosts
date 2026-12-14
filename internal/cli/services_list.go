package cli

import (
	"github.com/spf13/cobra"
)

func newServicesListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the installed services",
		Long:  `list shows every service installed with devhosts, with its port and current status.`,
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			console := newConsole(command.OutOrStdout(), command.ErrOrStderr())

			headers := []string{"NAME", "PORT", "STATUS"}
			rows := [][]string{
				{"MySQL", "3306", "active"},
				{"Minio", "9000", "active"},
				{"Mailpit", "8025", "disabled"},
			}

			console.Table(headers, rows)

			return nil
		},
	}
}

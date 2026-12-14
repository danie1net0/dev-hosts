package cli

import (
	"github.com/spf13/cobra"
)

func newServicesCommand(environment environment) *cobra.Command {
	command := &cobra.Command{
		Use:   "services",
		Short: "Manage the local services apps depend on",
		Long: `services manages the local services your apps depend on, such as
databases.

Each service runs on your machine as a system service, installed and
configured by devhosts. Use the subcommands to install a service and list
the installed ones.`,
		Args: cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			return command.Help()
		},
	}

	command.AddCommand(
		newServicesListCommand(),
		newServicesInstallCommand(systemInstallerProvider{
			httpClient: environment.httpClient,
		}),
	)

	return command
}

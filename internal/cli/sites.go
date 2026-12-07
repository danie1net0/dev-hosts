package cli

import (
	"path/filepath"

	"github.com/spf13/cobra"
)

func newSitesCommand(dependencies commandDependencies) *cobra.Command {
	command := &cobra.Command{
		Use:   "sites",
		Short: "Manage the apps published on local domains",
		Long: `sites manages the apps devhosts publishes on local .test domains.

Each site maps a local domain, such as myapp.test, to a project
directory served by FrankenPHP. Use the subcommands to link a project,
list the linked sites and remove the ones you no longer need.`,
		Args: cobra.NoArgs,
		RunE: func(command *cobra.Command, arguments []string) error {
			return command.Help()
		},
	}

	command.AddCommand(
		newSitesListCommand(dependencies),
		newSitesLinkCommand(dependencies),
		newSitesUnlinkCommand(dependencies),
	)

	return command
}

func siteName(arguments []string, currentDirectory string) string {
	if len(arguments) > 0 {
		return arguments[0]
	}

	return filepath.Base(currentDirectory)
}

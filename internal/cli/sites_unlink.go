package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"gitlab.com/danie1net0/dev-hosts/internal/site"
)

func newSitesUnlinkCommand(dependencies commandDependencies) *cobra.Command {
	return &cobra.Command{
		Use:   "unlink [name]",
		Short: "Remove a site from its local domain",
		Long: `unlink removes a linked site and reloads FrankenPHP so its local
domain stops being served right away.

The name is optional and defaults to the name of the current directory,
so running unlink inside ~/projects/myapp removes myapp.test. Pass a
name to remove another site:

  devhosts sites unlink shop

The name goes through the same rules used by link, so "My_App" removes
my-app.test. The project directory itself is never touched.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(command *cobra.Command, arguments []string) error {
			console := newConsole(command.OutOrStdout(), command.ErrOrStderr())

			currentDirectory, err := os.Getwd()
			if err != nil {
				return fmt.Errorf("unable to identify the current directory: %w", err)
			}

			name := siteName(arguments, currentDirectory)

			operatingSystem, err := dependencies.detect()
			if err != nil {
				return err
			}

			services, err := dependencies.newServices(operatingSystem)
			if err != nil {
				return err
			}

			console.Info("Unlinking site...")

			unlinkedSite, err := site.NewRegistry(dependencies.paths.sitesDirectory).Unlink(name, services.WebServer)
			if err != nil {
				return err
			}

			console.Success(fmt.Sprintf("Unlinked %s", unlinkedSite.URL()))

			return nil
		},
	}
}

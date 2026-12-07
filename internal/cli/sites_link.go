package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"gitlab.com/danie1net0/dev-hosts/internal/site"
)

func newSitesLinkCommand(dependencies commandDependencies) *cobra.Command {
	return &cobra.Command{
		Use:   "link [name]",
		Short: "Publish the current directory on a local domain",
		Long: `link publishes the current directory on name.test and reloads
FrankenPHP so the site is available right away.

The name is optional and defaults to the name of the current directory,
so running link inside ~/projects/myapp publishes it on myapp.test.
Pass a name to choose a different domain:

  devhosts sites link shop

Names are turned into valid domains: letters are lowercased and any
other character becomes a hyphen, so "My_App" is published on
my-app.test. When the directory has a public/index.php, as in Laravel
and Symfony projects, public is served instead of the project root.
Linking a name that already points to another directory fails.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(command *cobra.Command, arguments []string) error {
			console := newConsole(command.OutOrStdout(), command.ErrOrStderr())

			currentDirectory, err := os.Getwd()
			if err != nil {
				return fmt.Errorf("unable to identify the current directory: %w", err)
			}

			if len(arguments) == 0 {
				arguments = append(arguments, filepath.Base(currentDirectory))
			}

			operatingSystem, err := dependencies.detect()
			if err != nil {
				return err
			}

			services, err := dependencies.newServices(operatingSystem)
			if err != nil {
				return err
			}

			targetSite, err := site.NewSite(arguments[0], currentDirectory, dependencies.paths.sitesDirectory, site.HTTP, services.WebServer)
			if err != nil {
				return err
			}

			console.Info("Linking site...")

			if err := targetSite.Link(); err != nil {
				return err
			}

			console.Success(fmt.Sprintf("Linked %s -> %s", targetSite.URL(), targetSite.Path()))

			return nil
		},
	}
}

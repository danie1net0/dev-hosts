package cli

import (
	"github.com/spf13/cobra"
)

func newSitesUnlinkCommand(provider sitesProvider) *cobra.Command {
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

			currentDirectory, err := workingDirectory()
			if err != nil {
				return err
			}

			name := siteName(arguments, currentDirectory)

			webServer, err := provider.WebServer()
			if err != nil {
				return err
			}

			console.Info("Unlinking site...")

			unlinkedSite, err := provider.Registry().Unlink(name, webServer)
			if err != nil {
				return err
			}

			console.Success("Unlinked " + unlinkedSite.URL())

			return nil
		},
	}
}

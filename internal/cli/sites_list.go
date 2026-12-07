package cli

import (
	"github.com/spf13/cobra"
	"gitlab.com/danie1net0/dev-hosts/internal/site"
)

func newSitesListCommand(dependencies commandDependencies) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the linked sites",
		Long:  `list shows every site linked with devhosts, with its local domain and the project directory it serves.`,
		Args:  cobra.NoArgs,
		RunE: func(command *cobra.Command, arguments []string) error {
			console := newConsole(command.OutOrStdout(), command.ErrOrStderr())

			registry := site.NewRegistry(dependencies.paths.sitesDirectory)

			sites, err := registry.Sites()
			if err != nil {
				return err
			}

			if len(sites) == 0 {
				console.Info("No sites linked with devhosts")

				return nil
			}

			rows := make([][]string, len(sites))

			for index, linkedSite := range sites {
				useHTTPS := "no"

				if linkedSite.UseHTTPS() {
					useHTTPS = "yes"
				}

				rows[index] = []string{linkedSite.Name(), linkedSite.URL(), linkedSite.Path(), useHTTPS}
			}

			headers := []string{"NAME", "URL", "PATH", "HTTPS"}

			console.Table(headers, rows)

			return nil
		},
	}
}

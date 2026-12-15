package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/httpclient"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/system"
	"gitlab.com/danie1net0/dev-hosts/internal/setup"
	"gitlab.com/danie1net0/dev-hosts/internal/site"
	"gitlab.com/danie1net0/dev-hosts/internal/tool/frankenphp"
)

type sitesProvider interface {
	Registry() *site.Registry
	WebServer() (setup.WebServer, error)
	SitesDirectory() string
}
type defaultSitesProvider struct {
	httpClient *httpclient.Client
	paths      globalPaths
}

func (provider defaultSitesProvider) Registry() *site.Registry {
	return site.NewRegistry(provider.paths.sitesDirectory)
}

func (provider defaultSitesProvider) WebServer() (setup.WebServer, error) {
	operatingSystem, err := system.Detect()
	if err != nil {
		return nil, err
	}

	return frankenphp.New(operatingSystem, provider.httpClient, provider.paths.sitesDirectory)
}

func (provider defaultSitesProvider) SitesDirectory() string {
	return provider.paths.sitesDirectory
}

func newSitesProvider(environment environment) sitesProvider {
	return defaultSitesProvider{
		httpClient: environment.httpClient,
		paths:      environment.paths,
	}
}

func newSitesCommand(provider sitesProvider) *cobra.Command {
	command := &cobra.Command{
		Use:   "sites",
		Short: "Manage the apps published on local domains",
		Long: `sites manages the apps devhosts publishes on local .test domains.

Each site maps a local domain, such as myapp.test, to a project
directory served by FrankenPHP. Use the subcommands to link a project,
list the linked sites and remove the ones you no longer need.`,
		Args: cobra.NoArgs,
		RunE: func(command *cobra.Command, _ []string) error {
			return command.Help()
		},
	}

	command.AddCommand(
		newSitesListCommand(provider),
		newSitesLinkCommand(provider),
		newSitesUnlinkCommand(provider),
	)

	return command
}

func siteName(arguments []string, currentDirectory string) string {
	if len(arguments) > 0 {
		return arguments[0]
	}

	return filepath.Base(currentDirectory)
}

func workingDirectory() (string, error) {
	currentDirectory, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get current working directory: %w", err)
	}

	return currentDirectory, nil
}

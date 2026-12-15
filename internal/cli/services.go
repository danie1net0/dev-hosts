package cli

import (
	"fmt"

	"github.com/spf13/cobra"
	"gitlab.com/danie1net0/dev-hosts/internal/database/mysql"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/httpclient"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/system"
)

type serviceInstaller interface {
	Install() error
}

type serviceInstallerProvider interface {
	Installer(name string) (serviceInstaller, error)
}

type defaultServiceInstallerProvider struct {
	httpClient *httpclient.Client
}

func (provider defaultServiceInstallerProvider) Installer(name string) (serviceInstaller, error) {
	operatingSystem, err := system.Detect()
	if err != nil {
		return nil, err
	}

	switch name {
	case "mysql":
		return mysql.New(operatingSystem, provider.httpClient)
	default:
		return nil, fmt.Errorf("service %s is not available", name)
	}
}

func newServiceInstallerProvider(environment environment) serviceInstallerProvider {
	return defaultServiceInstallerProvider{
		httpClient: environment.httpClient,
	}
}

func newServicesCommand(provider serviceInstallerProvider) *cobra.Command {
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
		newServicesInstallCommand(provider),
	)

	return command
}

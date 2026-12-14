package cli

import (
	"fmt"

	"github.com/spf13/cobra"
	"gitlab.com/danie1net0/dev-hosts/internal/database/mysql"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/httpclient"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/system"
)

var availableServices = []string{"mysql"}

type serviceInstaller interface {
	Install() error
}

type installerProvider interface {
	Detect() (*system.OperatingSystem, error)
	Installer(operatingSystem *system.OperatingSystem, name string) (serviceInstaller, error)
}

type systemInstallerProvider struct {
	httpClient *httpclient.Client
}

func (systemInstallerProvider) Detect() (*system.OperatingSystem, error) {
	return system.Detect()
}

func (provider systemInstallerProvider) Installer(operatingSystem *system.OperatingSystem, name string) (serviceInstaller, error) {
	switch name {
	case "mysql":
		return mysql.New(operatingSystem, provider.httpClient)
	default:
		return nil, fmt.Errorf("service %s is not available", name)
	}
}

func newServicesInstallCommand(provider installerProvider) *cobra.Command {
	return &cobra.Command{
		Use:   "install <service>",
		Short: "Install and start a local service",
		Long: `install installs the given service with your system package manager,
enables it to start on boot and leaves it ready to accept connections.

Available services: mysql.

Running install again on a machine that already has the service only
completes the missing steps.`,
		Args:      cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
		ValidArgs: availableServices,
		RunE: func(command *cobra.Command, arguments []string) error {
			console := newConsole(command.OutOrStdout(), command.ErrOrStderr())

			serviceName := arguments[0]

			operatingSystem, err := provider.Detect()
			if err != nil {
				return err
			}

			installer, err := provider.Installer(operatingSystem, serviceName)
			if err != nil {
				return err
			}

			console.Info(fmt.Sprintf("Installing service %s...", serviceName))

			if err := installer.Install(); err != nil {
				return err
			}

			console.Success(fmt.Sprintf("Service %s installed successfully", serviceName))

			return nil
		},
	}
}

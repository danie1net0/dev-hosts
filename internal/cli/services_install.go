package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

var availableServices = []string{"mysql"}

func newServicesInstallCommand(provider serviceInstallerProvider) *cobra.Command {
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

			installer, err := provider.Installer(serviceName)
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

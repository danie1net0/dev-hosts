package cli

import (
	"fmt"

	"github.com/spf13/cobra"
	"gitlab.com/danie1net0/dev-hosts/internal/setup"
)

func newInstallCommand(dependencies commandDependencies) *cobra.Command {
	return &cobra.Command{
		Use:   "install",
		Short: "Install the tools devhosts needs to serve apps",
		Long: `install detects your operating system and installs the tools devhosts
needs to serve apps on local domains: dnsmasq, mkcert, frankenphp and systemd-resolved on Linux.

Packages are installed with your system package manager, brew on macOS
and apt on Debian-based distributions. On Linux you may be asked for your
sudo password. Packages that are already installed are skipped, so it is
safe to run install again.`,
		Args: cobra.NoArgs,
		RunE: func(command *cobra.Command, arguments []string) error {
			output := command.OutOrStdout()

			fmt.Fprintln(output, "Detecting operating system...")

			operatingSystem, err := dependencies.detect()
			if err != nil {
				return err
			}

			services, err := dependencies.newServices(operatingSystem)
			if err != nil {
				return err
			}

			return setup.NewInstall(operatingSystem, &textReporter{output: output}, services).Execute()
		},
	}
}

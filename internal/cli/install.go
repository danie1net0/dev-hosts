package cli

import (
	"fmt"

	"github.com/spf13/cobra"
	"gitlab.com/danie1net0/dev-hosts/internal/setup"
)

func newInstallCommand(dependencies commandDependencies) *cobra.Command {
	return &cobra.Command{
		Use:   "install",
		Short: "Install and configure the tools devhosts needs to serve apps",
		Long: `install detects your operating system, then installs and configures the
tools devhosts needs to serve apps on local domains: dnsmasq answers for
.test domains, systemd-resolved routes them to dnsmasq on Linux, and
FrankenPHP serves the apps with trusted HTTPS certificates.

Packages are installed with your system package manager, brew on macOS
and apt on Debian-based distributions. You may be asked for your sudo
password to change system DNS settings. Packages that are already
installed are skipped, so it is safe to run install again.`,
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

			return setup.NewInstall(&textReporter{output: output}, services).Execute()
		},
	}
}

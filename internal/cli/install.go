package cli

import (
	"fmt"

	"github.com/spf13/cobra"
	"gitlab.com/danie1net0/dev-hosts/internal/setup"
	"gitlab.com/danie1net0/dev-hosts/internal/system"
)

func newInstallCommand(detect func() (*system.OperatingSystem, error)) *cobra.Command {
	return &cobra.Command{
		Use:   "install",
		Short: "Install the tools devhosts needs to serve apps",
		Long: `install detects your operating system and installs the tools devhosts
needs to serve apps on local domains: dnsmasq and mkcert.

Packages are installed with your system package manager, brew on macOS
and apt on Debian-based distributions. On Linux you may be asked for your
sudo password. Packages that are already installed are skipped, so it is
safe to run install again.`,
		Args: cobra.NoArgs,
		RunE: func(command *cobra.Command, arguments []string) error {
			output := command.OutOrStdout()

			fmt.Fprintln(output, "Detecting operating system...")

			operatingSystem, err := detect()
			if err != nil {
				return err
			}

			fmt.Fprintln(output, "Installing required packages...")

			err = setup.NewInstall(operatingSystem).Execute()
			if err != nil {
				return fmt.Errorf("failed to install required packages: %w", err)
			}

			fmt.Fprintln(output, "Required packages are ready.")

			return nil
		},
	}
}

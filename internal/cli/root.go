package cli

import (
	"os"

	"github.com/spf13/cobra"
	"gitlab.com/danie1net0/dev-hosts/internal/system"
)

func newRootCommand(detect func() (*system.OperatingSystem, error)) *cobra.Command {
	rootCommand := &cobra.Command{
		Use:   "devhosts",
		Short: "Publish apps on local domains with HTTPS",
		Long: `devhosts publishes the apps you are developing on local domains,
such as myapp.test, straight from the terminal.

It installs and configures everything an app needs to be served locally:
DNS resolution for local domains with dnsmasq, trusted HTTPS certificates
with mkcert and a web server with FrankenPHP. No GUI and no manual setup:
one command publishes an app, another one removes it.`,
		SilenceUsage: true,
	}

	rootCommand.AddCommand(newInstallCommand(detect))

	return rootCommand
}

func Execute() {
	os.Exit(run(system.Detect, os.Args[1:]))
}

func run(detect func() (*system.OperatingSystem, error), arguments []string) int {
	command := newRootCommand(detect)
	command.SetArgs(arguments)

	err := command.Execute()
	if err != nil {
		return 1
	}

	return 0
}

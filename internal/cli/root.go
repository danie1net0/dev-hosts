package cli

import (
	"os"

	"github.com/spf13/cobra"
	"gitlab.com/danie1net0/dev-hosts/internal/frankenphp"
	"gitlab.com/danie1net0/dev-hosts/internal/packagemanager"
	"gitlab.com/danie1net0/dev-hosts/internal/setup"
	"gitlab.com/danie1net0/dev-hosts/internal/system"
)

type commandDependencies struct {
	detect       func() (*system.OperatingSystem, error)
	newWebServer func() (setup.WebServer, error)
}

func newRootCommand(dependencies commandDependencies) *cobra.Command {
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

	rootCommand.AddCommand(newInstallCommand(dependencies))

	return rootCommand
}

func Execute() {
	os.Exit(run(buildDependencies(), os.Args[1:]))
}

func run(dependencies commandDependencies, arguments []string) int {
	command := newRootCommand(dependencies)
	command.SetArgs(arguments)

	err := command.Execute()
	if err != nil {
		return 1
	}

	return 0
}

func buildDependencies() commandDependencies {
	return commandDependencies{
		detect: system.Detect,
		newWebServer: func() (setup.WebServer, error) {
			return frankenphp.NewFormula(packagemanager.NewBrew()), nil
		},
	}
}

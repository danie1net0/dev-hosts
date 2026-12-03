package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"gitlab.com/danie1net0/dev-hosts/internal/dnsmasq"
	"gitlab.com/danie1net0/dev-hosts/internal/frankenphp"
	"gitlab.com/danie1net0/dev-hosts/internal/packagemanager"
	"gitlab.com/danie1net0/dev-hosts/internal/setup"
	"gitlab.com/danie1net0/dev-hosts/internal/system"
)

type commandDependencies struct {
	detect      func() (*system.OperatingSystem, error)
	newServices func(operatingSystem *system.OperatingSystem) (setup.Services, error)
}

func newRootCommand(dependencies commandDependencies) *cobra.Command {
	rootCommand := &cobra.Command{
		Use:   "devhosts",
		Short: "Publish apps on local domains with HTTPS",
		Long: `devhosts publishes the apps you are developing on local domains,
such as myapp.test, straight from the terminal.

It installs and configures everything an app needs to be served locally:
DNS resolution for local domains with dnsmasq and a web server with
FrankenPHP, serving trusted HTTPS certificates from its own local
certificate authority. No GUI and no manual setup: one command publishes
an app, another one removes it.`,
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
		newServices: func(operatingSystem *system.OperatingSystem) (setup.Services, error) {
			if operatingSystem.Family == system.Darwin {
				return buildDarwinServices()
			}

			if operatingSystem.Family == system.Debian {
				return buildDebianServices()
			}

			return setup.Services{}, fmt.Errorf("services are not supported on %s", operatingSystem.Family)
		},
	}
}

func buildDarwinServices() (setup.Services, error) {
	brew := packagemanager.NewBrew()

	dnsmasqDarwin, err := dnsmasq.NewDarwin(brew)
	if err != nil {
		return setup.Services{}, err
	}

	frankenphpDarwin, err := frankenphp.NewDarwin(brew)
	if err != nil {
		return setup.Services{}, err
	}

	return setup.Services{
		WebServer: frankenphpDarwin,
		DNSMasq:   dnsmasqDarwin,
	}, nil
}

func buildDebianServices() (setup.Services, error) {
	apt := packagemanager.NewApt()
	systemd := system.NewSystemd()

	frankenphpDebian, err := frankenphp.NewDebian(apt, systemd)
	if err != nil {
		return setup.Services{}, err
	}

	return setup.Services{
		WebServer: frankenphpDebian,
		DNSMasq:   dnsmasq.NewDebian(apt, systemd),
	}, nil
}

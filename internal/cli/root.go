package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/httpclient"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/packagemanager"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/system"
	"gitlab.com/danie1net0/dev-hosts/internal/setup"
	"gitlab.com/danie1net0/dev-hosts/internal/tool/composer"
	"gitlab.com/danie1net0/dev-hosts/internal/tool/dnsmasq"
	"gitlab.com/danie1net0/dev-hosts/internal/tool/frankenphp"
)

const timeoutDownload = 30 * time.Second

type globalPaths struct {
	sitesDirectory string
	homeDirectory  string
}

type commandDependencies struct {
	detect      func() (*system.OperatingSystem, error)
	newServices func(operatingSystem *system.OperatingSystem) (setup.Services, error)
	paths       globalPaths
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
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	rootCommand.AddCommand(newInstallCommand(dependencies))
	rootCommand.AddCommand(newSitesCommand(dependencies))

	return rootCommand
}

func Execute() {
	console := newConsole(os.Stdout, os.Stderr)

	paths, err := buildPaths()
	if err != nil {
		console.Error(err)
		os.Exit(1)
	}

	dependencies := buildDependencies(paths, httpclient.New(timeoutDownload))

	os.Exit(run(dependencies, os.Args[1:], console))
}

func run(dependencies commandDependencies, arguments []string, console *console) int {
	command := newRootCommand(dependencies)
	command.SetArgs(arguments)
	command.SetOut(console.output)
	command.SetErr(console.errorOutput)

	err := command.Execute()
	if err != nil {
		console.Error(err)

		return 1
	}

	return 0
}

func buildDependencies(paths globalPaths, client *httpclient.Client) commandDependencies {
	return commandDependencies{
		detect: system.Detect,
		newServices: func(operatingSystem *system.OperatingSystem) (setup.Services, error) {
			if operatingSystem.Family == system.Darwin {
				return buildDarwinServices(paths, client)
			}

			if operatingSystem.Family == system.Debian {
				return buildDebianServices(paths, client)
			}

			return setup.Services{}, fmt.Errorf("services are not supported on %s", operatingSystem.Family)
		},
		paths: paths,
	}
}

func buildDarwinServices(paths globalPaths, client *httpclient.Client) (setup.Services, error) {
	brew := packagemanager.NewBrew()

	dnsmasqDarwin, err := dnsmasq.NewDarwin(brew)
	if err != nil {
		return setup.Services{}, err
	}

	frankenphpDarwin, err := frankenphp.NewDarwin(brew, paths.sitesDirectory)
	if err != nil {
		return setup.Services{}, err
	}

	return setup.Services{
		WebServer: frankenphpDarwin,
		DNSMasq:   dnsmasqDarwin,
		Composer:  composer.NewComposer(paths.homeDirectory, client),
	}, nil
}

func buildDebianServices(paths globalPaths, client *httpclient.Client) (setup.Services, error) {
	apt := packagemanager.NewApt(client)
	systemd := system.NewSystemd()

	return setup.Services{
		WebServer: frankenphp.NewDebian(apt, systemd, paths.sitesDirectory),
		DNSMasq:   dnsmasq.NewDebian(apt, systemd),
		Composer:  composer.NewComposer(paths.homeDirectory, client),
	}, nil
}

func buildPaths() (globalPaths, error) {
	homeDirectory, err := os.UserHomeDir()
	if err != nil {
		return globalPaths{}, fmt.Errorf("get user home directory: %w", err)
	}

	return globalPaths{
		sitesDirectory: filepath.Join(homeDirectory, ".config", "devhosts", "sites"),
		homeDirectory:  homeDirectory,
	}, nil
}

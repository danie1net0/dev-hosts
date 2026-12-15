package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/httpclient"
)

const timeoutDownload = 30 * time.Second

type globalPaths struct {
	sitesDirectory string
	homeDirectory  string
}

type environment struct {
	paths      globalPaths
	httpClient *httpclient.Client
}

func newRootCommand(environment environment) *cobra.Command {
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

	rootCommand.AddCommand(newInstallCommand(newApplicationInstallerProvider(environment)))
	rootCommand.AddCommand(newSitesCommand(newSitesProvider(environment)))
	rootCommand.AddCommand(newServicesCommand(newServiceInstallerProvider(environment)))

	return rootCommand
}

func Execute() {
	console := newConsole(os.Stdout, os.Stderr)

	paths, err := buildPaths()
	if err != nil {
		console.Error(err)
		os.Exit(1)
	}

	environment := environment{
		paths:      paths,
		httpClient: httpclient.New(timeoutDownload),
	}

	os.Exit(run(environment, os.Args[1:], console))
}

func run(environment environment, arguments []string, console *console) int {
	command := newRootCommand(environment)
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

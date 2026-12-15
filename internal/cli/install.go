package cli

import (
	"github.com/spf13/cobra"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/httpclient"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/system"
	"gitlab.com/danie1net0/dev-hosts/internal/setup"
	"gitlab.com/danie1net0/dev-hosts/internal/tool/composer"
	"gitlab.com/danie1net0/dev-hosts/internal/tool/dnsmasq"
	"gitlab.com/danie1net0/dev-hosts/internal/tool/frankenphp"
)

type applicationInstallerProvider interface {
	Services() (setup.Services, error)
}

type defaultApplicationInstallerProvider struct {
	httpClient *httpclient.Client
	paths      globalPaths
}

func (provider defaultApplicationInstallerProvider) Services() (setup.Services, error) {
	emptyServices := setup.Services{}

	operatingSystem, err := system.Detect()
	if err != nil {
		return emptyServices, err
	}

	webServer, err := frankenphp.New(operatingSystem, provider.httpClient, provider.paths.sitesDirectory)
	if err != nil {
		return emptyServices, err
	}

	dnsMasq, err := dnsmasq.New(operatingSystem, provider.httpClient)
	if err != nil {
		return emptyServices, err
	}

	return setup.Services{
		WebServer: webServer,
		DNSMasq:   dnsMasq,
		Composer:  composer.New(provider.paths.homeDirectory, provider.httpClient),
	}, nil
}

func newApplicationInstallerProvider(environment environment) applicationInstallerProvider {
	return defaultApplicationInstallerProvider{
		httpClient: environment.httpClient,
		paths:      environment.paths,
	}
}

func newInstallCommand(provider applicationInstallerProvider) *cobra.Command {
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
		RunE: func(command *cobra.Command, _ []string) error {
			console := newConsole(command.OutOrStdout(), command.ErrOrStderr())

			console.Info("Detecting operating system...")

			services, err := provider.Services()
			if err != nil {
				return err
			}

			return setup.NewInstall(console, services).Execute()
		},
	}
}

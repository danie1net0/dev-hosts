package setup

import (
	"fmt"

	"gitlab.com/danie1net0/dev-hosts/internal/system"
)

type WebServer interface {
	Install() error
}

type DNSMasq interface {
	Configure() error
}

type Services struct {
	WebServer WebServer
	DNSMasq   DNSMasq
}

type Install struct {
	operatingSystem *system.OperatingSystem
	reporter        Reporter
	services        Services
}

type step struct {
	description      string
	errorDescription string
	run              func() error
}

func NewInstall(operatingSystem *system.OperatingSystem, reporter Reporter, services Services) *Install {
	return &Install{
		operatingSystem: operatingSystem,
		reporter:        reporter,
		services:        services,
	}
}

func (install *Install) Execute() error {
	steps := []step{
		{
			description:      "Installing required packages",
			errorDescription: "install required packages",
			run:              install.installPackages,
		},
		{
			description:      "Installing FrankenPHP",
			errorDescription: "install frankenphp",
			run:              install.services.WebServer.Install,
		},
		{
			description:      "Setting up DNSMasq",
			errorDescription: "set up dnsmasq",
			run:              install.services.DNSMasq.Configure,
		},
	}

	for _, step := range steps {
		install.reporter.StepStarted(step.description)

		err := step.run()
		if err != nil {
			return fmt.Errorf("%s: %w", step.errorDescription, err)
		}

		install.reporter.StepFinished(step.description)
	}

	return nil
}

func (install *Install) installPackages() error {
	return install.operatingSystem.Install("dnsmasq", "mkcert")
}

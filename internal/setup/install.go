package setup

import (
	"fmt"
)

type WebServer interface {
	Install() error
	Configure() error
	Reload() error
}

type DNSMasq interface {
	Configure() error
}

type Composer interface {
	Install() error
}

type Services struct {
	WebServer WebServer
	DNSMasq   DNSMasq
	Composer  Composer
}

type Install struct {
	reporter Reporter
	services Services
}

type step struct {
	description      string
	errorDescription string
	run              func() error
}

func NewInstall(reporter Reporter, services Services) *Install {
	return &Install{
		reporter: reporter,
		services: services,
	}
}

func (install *Install) Execute() error {
	steps := []step{
		{
			description:      "Installing FrankenPHP",
			errorDescription: "install frankenphp",
			run:              install.services.WebServer.Install,
		},
		{
			description:      "Installing Composer",
			errorDescription: "install composer",
			run:              install.services.Composer.Install,
		},
		{
			description:      "Setting up DNSMasq",
			errorDescription: "set up dnsmasq",
			run:              install.services.DNSMasq.Configure,
		},
		{
			description:      "Setting up FrankenPHP and certificates",
			errorDescription: "set up frankenphp and certificates",
			run:              install.services.WebServer.Configure,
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

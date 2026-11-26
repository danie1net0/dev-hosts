package setup

import (
	"fmt"

	"gitlab.com/danie1net0/dev-hosts/internal/system"
)

type WebServer interface {
	Install() error
}

type Install struct {
	operatingSystem *system.OperatingSystem
	reporter        Reporter
	webServer       WebServer
}

type step struct {
	description      string
	errorDescription string
	run              func() error
}

func NewInstall(operatingSystem *system.OperatingSystem, reporter Reporter, webServer WebServer) *Install {
	return &Install{
		operatingSystem: operatingSystem,
		reporter:        reporter,
		webServer:       webServer,
	}
}

func (install *Install) Execute() error {
	steps := []step{
		{
			description:      "Installing required packages",
			errorDescription: "install required packages",
			run:              install.installPackages,
		},
	}

	if install.operatingSystem.Family == system.Darwin {
		steps = append(steps, step{
			description:      "Installing FrankenPHP",
			errorDescription: "install frankenphp",
			run:              install.webServer.Install,
		})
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

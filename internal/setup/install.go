package setup

import (
	"fmt"

	"gitlab.com/danie1net0/dev-hosts/internal/system"
)

type Install struct {
	operatingSystem *system.OperatingSystem
	reporter        Reporter
}

type step struct {
	description      string
	errorDescription string
	run              func() error
}

func NewInstall(operatingSystem *system.OperatingSystem, reporter Reporter) *Install {
	return &Install{
		operatingSystem: operatingSystem,
		reporter:        reporter,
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

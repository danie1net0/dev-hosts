package packagemanager

import (
	"fmt"
	"strings"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command"
)

type Brew struct{}

func NewBrew() *Brew {
	return &Brew{}
}

func (*Brew) Name() string {
	return "brew"
}

func (brew *Brew) Install(packages ...string) error {
	return command.Run(brew.Name(), append([]string{"install"}, packages...)...)
}

func (brew *Brew) InstallWithoutLink(packages ...string) error {
	return command.Run(brew.Name(), append([]string{"install", "--skip-link"}, packages...)...)
}

func (brew *Brew) Link(formula string) error {
	return command.Run(brew.Name(), "link", formula)
}

func (brew *Brew) IsInstalled(packageName string) bool {
	return command.RunSilently(brew.Name(), "list", packageName) == nil
}

func (brew *Brew) Trust(formulas ...string) error {
	return command.Run(brew.Name(), append([]string{"trust", "--formula"}, formulas...)...)
}

func (brew *Brew) Prefix() (string, error) {
	prefix, err := command.Output(brew.Name(), "--prefix")
	if err != nil {
		return "", fmt.Errorf("get brew prefix: %w", err)
	}

	return strings.TrimSpace(prefix), nil
}

func (brew *Brew) StopService(service string) error {
	return command.RunSilently(brew.Name(), "services", "stop", service)
}

func (brew *Brew) StartService(service string) error {
	return command.RunSilently(brew.Name(), "services", "start", service)
}

func (brew *Brew) RestartService(service string) error {
	return command.RunSilently(brew.Name(), "services", "restart", service)
}

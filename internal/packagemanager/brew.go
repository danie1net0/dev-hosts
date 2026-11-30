package packagemanager

import "gitlab.com/danie1net0/dev-hosts/internal/command"

type Brew struct{}

func NewBrew() *Brew {
	return &Brew{}
}

func (brew *Brew) Name() string {
	return "brew"
}

func (brew *Brew) Install(packages ...string) error {
	return command.Run(brew.Name(), append([]string{"install"}, packages...)...)
}

func (brew *Brew) InstallWithoutLink(packages ...string) error {
	return command.Run(brew.Name(), append([]string{"install", "--skip-link"}, packages...)...)
}

func (brew *Brew) IsInstalled(packageName string) bool {
	return command.RunSilently(brew.Name(), "list", packageName) == nil
}

func (brew *Brew) IsRootRequired() bool {
	return false
}

func (brew *Brew) Trust(formulas ...string) error {
	return command.Run(brew.Name(), append([]string{"trust", "--formula"}, formulas...)...)
}

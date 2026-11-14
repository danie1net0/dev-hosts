package packagemanagertest

import "gitlab.com/danie1net0/dev-hosts/internal/packagemanager"

var _ packagemanager.Manager = (*Fake)(nil)

type Fake struct {
	Installed    map[string]bool
	InstallError error
	Calls        [][]string
}

func (fake *Fake) Name() string {
	return "fake"
}

func (fake *Fake) Install(packages ...string) error {
	fake.Calls = append(fake.Calls, packages)

	return fake.InstallError
}

func (fake *Fake) IsInstalled(packageName string) bool {
	return fake.Installed[packageName]
}

func (fake *Fake) IsRootRequired() bool {
	return false
}

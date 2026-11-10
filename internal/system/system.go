package system

import "gitlab.com/danie1net0/dev-hosts/internal/packagemanager"

type OperatingSystem struct {
	Name           string
	PackageManager packagemanager.Manager
}

func NewOperatingSystem(name string, packageManager packagemanager.Manager) *OperatingSystem {
	return &OperatingSystem{
		Name:           name,
		PackageManager: packageManager,
	}
}

func (operatingSystem *OperatingSystem) Install(packages ...string) error {
	var missing []string

	for _, packageName := range packages {
		if operatingSystem.PackageManager.IsInstalled(packageName) {
			continue
		}

		missing = append(missing, packageName)
	}

	if len(missing) == 0 {
		return nil
	}

	return operatingSystem.PackageManager.Install(missing...)
}

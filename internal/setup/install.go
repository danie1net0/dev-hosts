package setup

import "gitlab.com/danie1net0/dev-hosts/internal/system"

type Install struct {
	operatingSystem *system.OperatingSystem
}

func NewInstall(operatingSystem *system.OperatingSystem) *Install {
	return &Install{operatingSystem: operatingSystem}
}

func (install *Install) Execute() error {
	return install.operatingSystem.Install("dnsmasq", "mkcert")
}

package system

import "gitlab.com/danie1net0/dev-hosts/internal/command"

type Systemd struct{}

func NewSystemd() *Systemd {
	return &Systemd{}
}

func (systemd *Systemd) StartService(service string) error {
	return command.RunAsRoot("systemctl", "start", service)
}

func (systemd *Systemd) StopService(service string) error {
	return command.RunAsRoot("systemctl", "stop", service)
}

func (systemd *Systemd) RestartService(service string) error {
	return command.RunAsRoot("systemctl", "restart", service)
}

func (systemd *Systemd) DaemonReload() error {
	return command.RunAsRoot("systemctl", "daemon-reload")
}

func (systemd *Systemd) UnmaskService(service string) error {
	return command.RunAsRoot("systemctl", "unmask", service)
}

func (systemd *Systemd) EnableService(service string) error {
	return command.RunAsRoot("systemctl", "enable", "--now", service)
}

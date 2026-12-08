package system

import "gitlab.com/danie1net0/dev-hosts/internal/platform/command"

type Systemd struct{}

func NewSystemd() *Systemd {
	return &Systemd{}
}

func (*Systemd) StartService(service string) error {
	return command.RunAsRoot("systemctl", "start", service)
}

func (*Systemd) StopService(service string) error {
	return command.RunAsRoot("systemctl", "stop", service)
}

func (*Systemd) RestartService(service string) error {
	return command.RunAsRoot("systemctl", "restart", service)
}

func (*Systemd) DaemonReload() error {
	return command.RunAsRoot("systemctl", "daemon-reload")
}

func (*Systemd) UnmaskService(service string) error {
	return command.RunAsRoot("systemctl", "unmask", service)
}

func (*Systemd) EnableService(service string) error {
	return command.RunAsRoot("systemctl", "enable", "--now", service)
}

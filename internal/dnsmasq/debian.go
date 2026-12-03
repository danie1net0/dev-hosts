package dnsmasq

import (
	"fmt"
	"net"
	"path/filepath"

	"gitlab.com/danie1net0/dev-hosts/internal/command"
)

type Apt interface {
	Install(packages ...string) error
	IsInstalled(packageName string) bool
}

type Systemd interface {
	RestartService(service string) error
	UnmaskService(service string) error
	EnableService(service string) error
}

type Debian struct {
	apt     Apt
	systemd Systemd
}

const (
	dnsmasqConfigPath  = "/etc/dnsmasq.d/devhosts.conf"
	resolvedConfigPath = "/etc/systemd/resolved.conf.d/devhosts.conf"
	resolvConfPath     = "/etc/resolv.conf"
)

func NewDebian(apt Apt, systemd Systemd) *Debian {
	return &Debian{
		apt:     apt,
		systemd: systemd,
	}
}

func (debian *Debian) Configure() error {
	steps := []func() error{
		debian.installDnsmasq,
		debian.installResolved,
		debian.enableResolved,
		checkResolvConfUsesResolved,
		debian.writeDnsmasqConfig,
		debian.writeResolvedConfig,
		debian.restartDnsmasq,
		checkDnsmasqResolves,
		debian.restartResolved,
		verifyDNSResolution,
	}

	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}

	return nil
}

func (debian *Debian) installDnsmasq() error {
	return debian.installPackage(dnsmasqPackageName)
}

func (debian *Debian) installResolved() error {
	return debian.installPackage("systemd-resolved")
}

func (debian *Debian) enableResolved() error {
	if err := debian.systemd.UnmaskService("systemd-resolved"); err != nil {
		return fmt.Errorf("unmask systemd-resolved: %w", err)
	}

	if err := debian.systemd.EnableService("systemd-resolved"); err != nil {
		return fmt.Errorf("enable systemd-resolved: %w", err)
	}

	return nil
}

func (debian *Debian) installPackage(name string) error {
	if debian.apt.IsInstalled(name) {
		return nil
	}

	if err := debian.apt.Install(name); err != nil {
		return fmt.Errorf("install %s: %w", name, err)
	}

	return nil
}

func (debian *Debian) writeDnsmasqConfig() error {
	if err := writeConfig(dnsmasqConfigPath, dnsmasqConfigLines()); err != nil {
		return err
	}

	if err := command.RunAsRoot("dnsmasq", "--test", "--conf-file="+dnsmasqConfigPath); err != nil {
		return fmt.Errorf("validate dnsmasq config: %w", err)
	}

	return nil
}

func (debian *Debian) writeResolvedConfig() error {
	resolvedConfigLines := []string{
		"[Resolve]",
		"DNS=" + net.JoinHostPort(dnsmasqAddress, dnsmasqPort),
		"Domains=~test",
	}

	return writeConfig(resolvedConfigPath, resolvedConfigLines)
}

func (debian *Debian) restartDnsmasq() error {
	if err := debian.systemd.RestartService("dnsmasq"); err != nil {
		return fmt.Errorf("restart dnsmasq: %w", err)
	}

	return nil
}

func (debian *Debian) restartResolved() error {
	if err := debian.systemd.RestartService("systemd-resolved"); err != nil {
		return fmt.Errorf("restart systemd-resolved: %w", err)
	}

	return nil
}

func checkResolvConfUsesResolved() error {
	target, err := filepath.EvalSymlinks(resolvConfPath)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", resolvConfPath, err)
	}

	if target != "/run/systemd/resolve/stub-resolv.conf" {
		return fmt.Errorf("%s points to %s, not to systemd-resolved", resolvConfPath, target)
	}

	return nil
}

func verifyDNSResolution() error {
	if err := command.RunSilently("resolvectl", "query", verificationHost); err != nil {
		return fmt.Errorf("resolvectl query %s: %w", verificationHost, err)
	}

	return nil
}

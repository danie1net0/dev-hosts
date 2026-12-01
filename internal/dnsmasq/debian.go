package dnsmasq

import (
	"context"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"time"

	"gitlab.com/danie1net0/dev-hosts/internal/command"
)

type Apt interface {
	Install(packages ...string) error
	IsInstalled(packageName string) bool
}

type Debian struct {
	apt Apt
}

const (
	dnsmasqAddress     = "127.0.0.1"
	dnsmasqPort        = "5300"
	dnsmasqConfigPath  = "/etc/dnsmasq.d/devhosts.conf"
	resolvedConfigPath = "/etc/systemd/resolved.conf.d/devhosts.conf"
	resolvConfPath     = "/etc/resolv.conf"
	verificationHost   = "devhosts.test"
)

func NewDebian(apt Apt) *Debian {
	return &Debian{
		apt: apt,
	}
}

func (debian *Debian) Configure() error {
	steps := []func() error{
		debian.installResolved,
		enableResolved,
		checkResolvConfUsesResolved,
		writeDnsmasqConfig,
		writeResolvedConfig,
		restartDnsmasq,
		checkDnsmasqResolves,
		restartResolved,
		verifyDNSResolution,
	}

	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}

	return nil
}

func (debian *Debian) installResolved() error {
	if debian.apt.IsInstalled("systemd-resolved") {
		return nil
	}

	if err := debian.apt.Install("systemd-resolved"); err != nil {
		return fmt.Errorf("install systemd-resolved: %w", err)
	}

	return nil
}

func enableResolved() error {
	if err := command.RunAsRoot("systemctl", "unmask", "systemd-resolved"); err != nil {
		return fmt.Errorf("unmask systemd-resolved: %w", err)
	}

	if err := command.RunAsRoot("systemctl", "enable", "--now", "systemd-resolved"); err != nil {
		return fmt.Errorf("enable systemd-resolved: %w", err)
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

func writeDnsmasqConfig() error {
	dnsmasqConfigLines := []string{
		"port=" + dnsmasqPort,
		"listen-address=" + dnsmasqAddress,
		"bind-interfaces",
		"no-resolv",
		"address=/.test/127.0.0.1",
	}

	if err := writeConfig(dnsmasqConfigPath, dnsmasqConfigLines); err != nil {
		return err
	}

	if err := command.RunAsRoot("dnsmasq", "--test", "--conf-file="+dnsmasqConfigPath); err != nil {
		return fmt.Errorf("validate dnsmasq config: %w", err)
	}

	return nil
}

func writeResolvedConfig() error {
	resolvedConfigLines := []string{
		"[Resolve]",
		"DNS=" + net.JoinHostPort(dnsmasqAddress, dnsmasqPort),
		"Domains=~test",
	}

	return writeConfig(resolvedConfigPath, resolvedConfigLines)
}

func writeConfig(path string, lines []string) error {
	if err := command.InstallDirectory(filepath.Dir(path), "0755"); err != nil {
		return fmt.Errorf("install directory for %s: %w", path, err)
	}

	lines = append(lines, "")
	configContent := []byte(strings.Join(lines, "\n"))

	if err := command.WriteFileAsRoot(path, configContent); err != nil {
		return fmt.Errorf("write config file %s: %w", path, err)
	}

	return nil
}

func restartDnsmasq() error {
	return restartService("dnsmasq")
}

func restartResolved() error {
	return restartService("systemd-resolved")
}

func restartService(name string) error {
	if err := command.RunAsRoot("systemctl", "restart", name); err != nil {
		return fmt.Errorf("restart %s: %w", name, err)
	}

	return nil
}

func checkDnsmasqResolves() error {
	resolver := &net.Resolver{
		PreferGo: true,
		Dial: func(dialContext context.Context, network, _ string) (net.Conn, error) {
			dialer := net.Dialer{}

			return dialer.DialContext(dialContext, network, net.JoinHostPort(dnsmasqAddress, dnsmasqPort))
		},
	}

	resolverContext, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	_, err := resolver.LookupHost(resolverContext, verificationHost)
	if err != nil {
		return fmt.Errorf("dnsmasq is not answering %s on %s:%s: %w", verificationHost, dnsmasqAddress, dnsmasqPort, err)
	}

	return nil
}

func verifyDNSResolution() error {
	if err := command.RunSilently("resolvectl", "query", verificationHost); err != nil {
		return fmt.Errorf("resolvectl query %s: %w", verificationHost, err)
	}

	return nil
}

package dnsmasq

import (
	"context"
	"fmt"
	"net"
	"path/filepath"
	"time"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/configfile"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/httpclient"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/packagemanager"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/system"
)

const (
	dnsmasqPackageName = "dnsmasq"
	dnsmasqAddress     = "127.0.0.1"
	dnsmasqPort        = "5300"
	verificationHost   = "devhosts.test"
)

type Server interface {
	Configure() error
}

func New(operatingSystem *system.OperatingSystem, httpClient *httpclient.Client) (Server, error) {
	switch operatingSystem.Family {
	case system.Darwin:
		darwin, err := NewDarwin(packagemanager.NewBrew())
		if err != nil {
			return nil, err
		}

		return darwin, nil
	case system.Debian:
		return NewDebian(packagemanager.NewApt(httpClient), system.NewSystemd()), nil
	default:
		return nil, fmt.Errorf("dnsmasq is not supported on %s", operatingSystem.Family)
	}
}

func checkDnsmasqResolves() error {
	resolver := &net.Resolver{
		PreferGo: true,
		Dial: func(dialContext context.Context, network, _ string) (net.Conn, error) {
			dialer := net.Dialer{}

			return dialer.DialContext(dialContext, network, net.JoinHostPort(dnsmasqAddress, dnsmasqPort))
		},
	}

	resolverContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	for {
		_, err := resolver.LookupHost(resolverContext, verificationHost)
		if err == nil {
			return nil
		}

		select {
		case <-resolverContext.Done():
			return fmt.Errorf("dnsmasq is not answering %s on %s:%s: %w", verificationHost, dnsmasqAddress, dnsmasqPort, err)
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func dnsmasqConfigLines() []string {
	return []string{
		"port=" + dnsmasqPort,
		"listen-address=" + dnsmasqAddress,
		"bind-interfaces",
		"no-resolv",
		"address=/.test/127.0.0.1",
	}
}

func writeConfig(path string, lines []string) error {
	if err := command.InstallDirectory(filepath.Dir(path), "0755"); err != nil {
		return fmt.Errorf("install directory for %s: %w", path, err)
	}

	if err := configfile.WriteAsRoot(path, lines); err != nil {
		return fmt.Errorf("write config file %s: %w", path, err)
	}

	return nil
}

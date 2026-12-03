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

const (
	dnsmasqPackageName = "dnsmasq"
	dnsmasqAddress     = "127.0.0.1"
	dnsmasqPort        = "5300"
	verificationHost   = "devhosts.test"
)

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

	if err := command.WriteFileAsRoot(path, configContent(lines)); err != nil {
		return fmt.Errorf("write config file %s: %w", path, err)
	}

	return nil
}

func configContent(lines []string) []byte {
	return []byte(strings.Join(lines, "\n") + "\n")
}

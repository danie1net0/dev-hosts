package dnsmasq

import (
	"fmt"
	"os"
	"path/filepath"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/configfile"
)

const resolverConfigPath = "/etc/resolver/test"

type Brew interface {
	Install(packages ...string) error
	IsInstalled(packageName string) bool
	Prefix() (string, error)
	RestartService(service string) error
}

type Darwin struct {
	brew                   Brew
	dnsmasqConfigDirectory string
	dnsmasqConfigPath      string
	mainConfigPath         string
}

func NewDarwin(brew Brew) (*Darwin, error) {
	prefix, err := brew.Prefix()
	if err != nil {
		return nil, err
	}

	return &Darwin{
		brew:                   brew,
		dnsmasqConfigDirectory: filepath.Join(prefix, "etc", "dnsmasq.d"),
		dnsmasqConfigPath:      filepath.Join(prefix, "etc", "dnsmasq.d", "devhosts.conf"),
		mainConfigPath:         filepath.Join(prefix, "etc", "dnsmasq.conf"),
	}, nil
}

func (darwin *Darwin) Configure() error {
	steps := []func() error{
		darwin.installDnsmasq,
		darwin.writeDnsmasqConfig,
		darwin.writeResolverConfig,
		darwin.restartDnsmasq,
		checkDnsmasqResolves,
	}

	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}

	return nil
}

func (darwin *Darwin) installDnsmasq() error {
	if darwin.brew.IsInstalled(dnsmasqPackageName) {
		return nil
	}

	if err := darwin.brew.Install(dnsmasqPackageName); err != nil {
		return fmt.Errorf("install dnsmasq: %w", err)
	}

	return nil
}

func (darwin *Darwin) writeDnsmasqConfig() error {
	if err := os.MkdirAll(darwin.dnsmasqConfigDirectory, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", darwin.dnsmasqConfigDirectory, err)
	}

	if err := configfile.Write(darwin.dnsmasqConfigPath, dnsmasqConfigLines()); err != nil {
		return fmt.Errorf("write %s: %w", darwin.dnsmasqConfigPath, err)
	}

	validateArguments := []string{
		"--test",
		"--conf-file=" + darwin.mainConfigPath,
		"--conf-dir=" + darwin.dnsmasqConfigDirectory + ",*.conf",
	}

	if err := command.RunSilently("dnsmasq", validateArguments...); err != nil {
		return fmt.Errorf("validate dnsmasq config: %w", err)
	}

	return nil
}

func (*Darwin) writeResolverConfig() error {
	resolverConfigLines := []string{
		"nameserver " + dnsmasqAddress,
		"port " + dnsmasqPort,
	}

	return writeConfig(resolverConfigPath, resolverConfigLines)
}

func (darwin *Darwin) restartDnsmasq() error {
	if err := darwin.brew.RestartService("dnsmasq"); err != nil {
		return fmt.Errorf("restart dnsmasq: %w", err)
	}

	return nil
}

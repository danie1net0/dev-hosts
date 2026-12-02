package dnsmasq

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gitlab.com/danie1net0/dev-hosts/internal/command"
)

const resolverConfigPath = "/etc/resolver/test"

type Brew interface {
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
		darwin.enableConfigDirectory,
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

func (darwin *Darwin) enableConfigDirectory() error {
	if err := os.MkdirAll(darwin.dnsmasqConfigDirectory, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", darwin.dnsmasqConfigDirectory, err)
	}

	mainConfigContent, err := os.ReadFile(darwin.mainConfigPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", darwin.mainConfigPath, err)
	}

	configDirectoryLine := fmt.Sprintf("conf-dir=%s/,*.conf", darwin.dnsmasqConfigDirectory)

	for line := range strings.SplitSeq(string(mainConfigContent), "\n") {
		if strings.TrimSpace(line) == configDirectoryLine {
			return nil
		}
	}

	if len(mainConfigContent) > 0 && mainConfigContent[len(mainConfigContent)-1] != '\n' {
		mainConfigContent = append(mainConfigContent, '\n')
	}

	mainConfigContent = append(mainConfigContent, configDirectoryLine+"\n"...)

	if err := os.WriteFile(darwin.mainConfigPath, mainConfigContent, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", darwin.mainConfigPath, err)
	}

	return nil
}

func (darwin *Darwin) writeDnsmasqConfig() error {
	if err := os.WriteFile(darwin.dnsmasqConfigPath, configContent(dnsmasqConfigLines()), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", darwin.dnsmasqConfigPath, err)
	}

	if err := command.RunSilently("dnsmasq", "--test", "--conf-file="+darwin.mainConfigPath); err != nil {
		return fmt.Errorf("validate dnsmasq config: %w", err)
	}

	return nil
}

func (darwin *Darwin) writeResolverConfig() error {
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

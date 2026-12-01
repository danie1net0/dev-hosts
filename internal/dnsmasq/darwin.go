package dnsmasq

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Brew interface {
	Prefix() (string, error)
}

type Darwin struct {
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
		dnsmasqConfigDirectory: filepath.Join(prefix, "etc", "dnsmasq.d"),
		dnsmasqConfigPath:      filepath.Join(prefix, "etc", "dnsmasq.d", "devhosts.conf"),
		mainConfigPath:         filepath.Join(prefix, "etc", "dnsmasq.conf"),
	}, nil
}

func (darwin *Darwin) Configure() error {
	steps := []func() error{
		darwin.enableConfigDirectory,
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

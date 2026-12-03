package frankenphp

import (
	"fmt"
	"os"
	"path/filepath"

	"gitlab.com/danie1net0/dev-hosts/internal/command"
)

const (
	phpZTSFormula     = "shivammathur/php/php-zts"
	frankenphpFormula = "dunglas/frankenphp/frankenphp"
	nssFormula        = "nss"
)

type Brew interface {
	IsInstalled(packageName string) bool
	Trust(formulas ...string) error
	Install(packages ...string) error
	InstallWithoutLink(packages ...string) error
	Prefix() (string, error)
	StartService(service string) error
	StopService(service string) error
}

type Darwin struct {
	brew           Brew
	caddyfilePath  string
	sitesDirectory string
}

func NewDarwin(brew Brew) (*Darwin, error) {
	homePath, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("get user home directory: %w", err)
	}

	brewPrefix, err := brew.Prefix()
	if err != nil {
		return nil, err
	}

	return &Darwin{
		brew:           brew,
		caddyfilePath:  filepath.Join(brewPrefix, caddyfileRelativePath),
		sitesDirectory: filepath.Join(homePath, sitesDirectoryRelativePath),
	}, nil
}

func (darwin *Darwin) Install() error {
	if darwin.brew.IsInstalled(frankenphpFormula) {
		return nil
	}

	err := darwin.brew.Trust(phpZTSFormula, frankenphpFormula)
	if err != nil {
		return fmt.Errorf("trust formulas: %w", err)
	}

	err = darwin.brew.InstallWithoutLink(phpZTSFormula)
	if err != nil {
		return fmt.Errorf("install php-zts: %w", err)
	}

	return darwin.brew.Install(frankenphpFormula)
}

func (darwin *Darwin) Configure() error {
	steps := []func() error{
		darwin.installNSS,
		darwin.makeSitesDirectory,
		darwin.writeCaddyfile,
		darwin.validateCaddyfile,
		darwin.stopFrankenPHP,
		checkPortsAvailability,
		darwin.startFrankenPHP,
		checkFrankenPHPResponds,
	}

	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}

	return nil
}

func (darwin *Darwin) installNSS() error {
	if darwin.brew.IsInstalled(nssFormula) {
		return nil
	}

	if err := darwin.brew.Install(nssFormula); err != nil {
		return fmt.Errorf("install %s: %w", nssFormula, err)
	}

	return nil
}

func (darwin *Darwin) writeCaddyfile() error {
	if err := os.WriteFile(darwin.caddyfilePath, configContent(caddyfileLines(darwin.sitesDirectory)), 0o644); err != nil {
		return fmt.Errorf("write caddyfile: %w", err)
	}

	return nil
}

func (darwin *Darwin) makeSitesDirectory() error {
	if err := os.MkdirAll(darwin.sitesDirectory, 0o755); err != nil {
		return fmt.Errorf("create sites directory: %w", err)
	}

	return nil
}

func (darwin *Darwin) validateCaddyfile() error {
	if err := command.RunSilently(frankenphpBinaryName, "validate", "--config", darwin.caddyfilePath); err != nil {
		return fmt.Errorf("validate caddyfile: %w", err)
	}

	return nil
}

func (darwin *Darwin) stopFrankenPHP() error {
	if err := darwin.brew.StopService(frankenphpFormula); err != nil {
		return fmt.Errorf("stop frankenphp: %w", err)
	}

	return nil
}

func (darwin *Darwin) startFrankenPHP() error {
	if err := darwin.brew.StartService(frankenphpFormula); err != nil {
		return fmt.Errorf("start frankenphp: %w", err)
	}

	return nil
}

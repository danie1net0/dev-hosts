package frankenphp

import (
	"fmt"
	"os/exec"
	"path/filepath"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/configfile"
)

const (
	phpZTSFormula         = "shivammathur/php/php-zts"
	frankenphpFormula     = "dunglas/frankenphp/frankenphp"
	nssFormula            = "nss"
	caddyfileRelativePath = "etc/Caddyfile"
)

type Brew interface {
	IsInstalled(packageName string) bool
	Trust(formulas ...string) error
	Install(packages ...string) error
	InstallWithoutLink(packages ...string) error
	Link(formula string) error
	Prefix() (string, error)
	StartService(service string) error
	StopService(service string) error
}

type Darwin struct {
	brew           Brew
	caddyfilePath  string
	sitesDirectory string
}

func NewDarwin(brew Brew, sitesDirectory string) (*Darwin, error) {
	brewPrefix, err := brew.Prefix()
	if err != nil {
		return nil, err
	}

	return &Darwin{
		brew:           brew,
		caddyfilePath:  filepath.Join(brewPrefix, caddyfileRelativePath),
		sitesDirectory: sitesDirectory,
	}, nil
}

func (darwin *Darwin) Install() error {
	steps := []func() error{
		darwin.installFrankenPHP,
		darwin.linkPHP,
	}

	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}

	return nil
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

func (darwin *Darwin) Reload() error {
	if err := command.RunSilently(frankenphpBinaryName, "reload", "--config", darwin.caddyfilePath); err != nil {
		return fmt.Errorf("reload frankenphp: %w", err)
	}

	return nil
}

func (darwin *Darwin) installFrankenPHP() error {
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

func (darwin *Darwin) linkPHP() error {
	if _, err := exec.LookPath("php"); err == nil {
		return nil
	}

	if err := darwin.brew.Link(phpZTSFormula); err != nil {
		return fmt.Errorf("link php-zts: %w", err)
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
	if err := configfile.Write(darwin.caddyfilePath, caddyfileLines(darwin.sitesDirectory)); err != nil {
		return fmt.Errorf("write caddyfile: %w", err)
	}

	return nil
}

func (darwin *Darwin) makeSitesDirectory() error {
	return makeSitesDirectory(darwin.sitesDirectory)
}

func (darwin *Darwin) validateCaddyfile() error {
	return validateCaddyfile(darwin.caddyfilePath)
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

package frankenphp

import (
	"fmt"
	"os/user"
	"path/filepath"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/configfile"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/packagemanager"
)

const (
	frankenphpPackage    = "frankenphp"
	frankenphpBinaryPath = "/usr/bin/frankenphp"
	phpVersion           = "86"
	repositoryURL        = "https://pkg.henderkes.com/api/packages/" + phpVersion + "/debian"
	repositoryKeyURL     = repositoryURL + "/repository.key"
	nssPackage           = "libnss3-tools"
	caddyfileDirectory   = "/etc/devhosts"
	caddyfilePath        = caddyfileDirectory + "/Caddyfile"
	systemdConfigPath    = "/etc/systemd/system/frankenphp.service.d/devhosts.conf"
)

type Apt interface {
	IsInstalled(packageName string) bool
	Install(packages ...string) error
	AddRepository(repository packagemanager.Repository) error
}

type Systemd interface {
	StartService(service string) error
	StopService(service string) error
	DaemonReload() error
}

type Debian struct {
	apt            Apt
	systemd        Systemd
	sitesDirectory string
}

func NewDebian(apt Apt, systemd Systemd, sitesDirectory string) *Debian {
	return &Debian{
		apt:            apt,
		systemd:        systemd,
		sitesDirectory: sitesDirectory,
	}
}

func (debian *Debian) Install() error {
	if debian.apt.IsInstalled(frankenphpPackage) {
		return nil
	}

	frankenphpRepository := packagemanager.Repository{
		Name:      "static-php" + phpVersion,
		KeyURL:    repositoryKeyURL,
		URL:       repositoryURL,
		Suite:     "php-zts",
		Component: "main",
	}

	err := debian.apt.AddRepository(frankenphpRepository)
	if err != nil {
		return fmt.Errorf("add static php repository: %w", err)
	}

	return debian.apt.Install(frankenphpPackage)
}

func (debian *Debian) Configure() error {
	steps := []func() error{
		debian.installNSS,
		debian.makeSitesDirectory,
		debian.writeCaddyfile,
		debian.validateCaddyfile,
		debian.writeSystemdConfig,
		debian.daemonReload,
		debian.stopFrankenPHP,
		checkPortsAvailability,
		debian.startFrankenPHP,
		checkFrankenPHPResponds,
	}

	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}

	return nil
}

func (*Debian) Reload() error {
	if err := command.RunSilently(frankenphpBinaryName, "reload", "--config", caddyfilePath); err != nil {
		return fmt.Errorf("reload frankenphp: %w", err)
	}

	return nil
}

func (debian *Debian) installNSS() error {
	if debian.apt.IsInstalled(nssPackage) {
		return nil
	}

	if err := debian.apt.Install(nssPackage); err != nil {
		return fmt.Errorf("install %s: %w", nssPackage, err)
	}

	return nil
}

func (debian *Debian) writeCaddyfile() error {
	if err := command.InstallDirectory(caddyfileDirectory, "0755"); err != nil {
		return fmt.Errorf("install directory for %s: %w", caddyfileDirectory, err)
	}

	if err := configfile.WriteAsRoot(caddyfilePath, caddyfileLines(debian.sitesDirectory)); err != nil {
		return fmt.Errorf("write config file %s: %w", caddyfilePath, err)
	}

	return nil
}

func (debian *Debian) makeSitesDirectory() error {
	return makeSitesDirectory(debian.sitesDirectory)
}

func (*Debian) validateCaddyfile() error {
	return validateCaddyfile(caddyfilePath)
}

func (*Debian) writeSystemdConfig() error {
	currentUser, err := user.Current()
	if err != nil {
		return fmt.Errorf("get current user: %w", err)
	}

	group, err := user.LookupGroupId(currentUser.Gid)
	if err != nil {
		return fmt.Errorf("get current user group: %w", err)
	}

	systemdConfigDirectory := filepath.Dir(systemdConfigPath)

	if err := command.InstallDirectory(systemdConfigDirectory, "0755"); err != nil {
		return fmt.Errorf("install directory for %s: %w", systemdConfigDirectory, err)
	}

	systemdConfigLines := []string{
		"[Service]",
		"User=" + currentUser.Username,
		"Group=" + group.Name,
		"ProtectHome=false",
		"ExecStartPre=",
		"ExecStartPre=" + fmt.Sprintf("%s validate --config %s", frankenphpBinaryPath, caddyfilePath),
		"ExecStart=",
		"ExecStart=" + fmt.Sprintf("%s run --environ --config %s", frankenphpBinaryPath, caddyfilePath),
		"ExecReload=",
		"ExecReload=" + fmt.Sprintf("%s reload --config %s --force", frankenphpBinaryPath, caddyfilePath),
	}

	if err := configfile.WriteAsRoot(systemdConfigPath, systemdConfigLines); err != nil {
		return fmt.Errorf("write frankenphp systemd config: %w", err)
	}

	return nil
}

func (debian *Debian) daemonReload() error {
	if err := debian.systemd.DaemonReload(); err != nil {
		return fmt.Errorf("daemon reload: %w", err)
	}

	return nil
}

func (debian *Debian) stopFrankenPHP() error {
	if err := debian.systemd.StopService(frankenphpPackage); err != nil {
		return fmt.Errorf("stop frankenphp: %w", err)
	}

	return nil
}

func (debian *Debian) startFrankenPHP() error {
	if err := debian.systemd.StartService(frankenphpPackage); err != nil {
		return fmt.Errorf("start frankenphp: %w", err)
	}

	return nil
}

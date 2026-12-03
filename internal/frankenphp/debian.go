package frankenphp

import (
	"fmt"

	"gitlab.com/danie1net0/dev-hosts/internal/packagemanager"
)

const (
	frankenphpPackage = "frankenphp"
	phpVersion        = "86"
	repositoryURL     = "https://pkg.henderkes.com/api/packages/" + phpVersion + "/debian"
	repositoryKeyURL  = repositoryURL + "/repository.key"
	nssPackage        = "libnss3-tools"
)

type Apt interface {
	IsInstalled(packageName string) bool
	Install(packages ...string) error
	AddRepository(repository packagemanager.Repository) error
}

type Debian struct {
	apt Apt
}

func NewDebian(apt Apt) *Debian {
	return &Debian{
		apt: apt,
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
	if err := debian.installNss(nssPackage); err != nil {
		return err
	}

	return nil
}

func (debian *Debian) installNss(packageName string) error {
	if debian.apt.IsInstalled(packageName) {
		return nil
	}

	if err := debian.apt.Install(packageName); err != nil {
		return fmt.Errorf("install %s: %w", packageName, err)
	}

	return nil
}

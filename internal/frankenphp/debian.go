package frankenphp

import (
	"fmt"

	"gitlab.com/danie1net0/dev-hosts/internal/packagemanager"
)

type Apt interface {
	IsInstalled(packageName string) bool
	Install(packages ...string) error
	AddRepository(repository packagemanager.Repository) error
}

type Debian struct {
	apt Apt
}

const (
	frankenphpPackage = "frankenphp"
	phpVersion        = "86"
	repositoryURL     = "https://pkg.henderkes.com/api/packages/" + phpVersion + "/debian"
	repositoryKeyURL  = repositoryURL + "/repository.key"
)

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

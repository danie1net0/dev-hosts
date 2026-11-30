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

type Package struct {
	apt Apt
}

const (
	frankenphpPackage = "frankenphp"
	phpVersion        = "86"
	repositoryURL     = "https://pkg.henderkes.com/api/packages/" + phpVersion + "/debian"
	repositoryKeyURL  = repositoryURL + "/repository.key"
)

func NewPackage(apt Apt) *Package {
	return &Package{
		apt: apt,
	}
}

func (aptPackage *Package) Install() error {
	if aptPackage.apt.IsInstalled(frankenphpPackage) {
		return nil
	}

	frankenphpRepository := packagemanager.Repository{
		Name:      "static-php" + phpVersion,
		KeyURL:    repositoryKeyURL,
		URL:       repositoryURL,
		Suite:     "php-zts",
		Component: "main",
	}

	err := aptPackage.apt.AddRepository(frankenphpRepository)
	if err != nil {
		return fmt.Errorf("add static php repository: %w", err)
	}

	return aptPackage.apt.Install(frankenphpPackage)
}

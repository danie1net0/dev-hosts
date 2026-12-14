package mysql

import (
	"cmp"
	"errors"
	"fmt"
	"runtime"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/configfile"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/packagemanager"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/system"
)

const (
	debian                    = "debian"
	ubuntu                    = "ubuntu"
	packageName               = "mysql-server"
	repositoryKeyURL          = "https://repo.mysql.com/RPM-GPG-KEY-mysql-2023"
	customMySQLConfigPath     = "/etc/mysql/conf.d/devhosts.cnf"
	passwordlessRootStatement = "ALTER USER 'root'@'localhost' IDENTIFIED WITH caching_sha2_password BY '';"
)

type Apt interface {
	IsInstalled(packageName string) bool
	Install(packages ...string) error
	AddRepository(repository packagemanager.Repository) error
	Update() error
}

type Systemd interface {
	EnableService(service string) error
	RestartService(service string) error
}

type HTTPClient interface {
	Exists(url string) (bool, error)
}

type Debian struct {
	repositoryURL string
	codename      string
	architecture  string
	apt           Apt
	systemd       Systemd
	httpClient    HTTPClient
}

func NewDebian(osRelease *system.OSRelease, apt Apt, systemd Systemd, httpClient HTTPClient) (*Debian, error) {
	if osRelease == nil {
		return nil, errors.New("os-release is required")
	}

	base, err := detectBaseDistro(osRelease)
	if err != nil {
		return nil, err
	}

	codename, err := detectCodename(osRelease)
	if err != nil {
		return nil, err
	}

	return &Debian{
		repositoryURL: "https://repo.mysql.com/apt/" + base,
		codename:      codename,
		architecture:  runtime.GOARCH,
		apt:           apt,
		systemd:       systemd,
		httpClient:    httpClient,
	}, nil
}

func (debian *Debian) Install() error {
	steps := []func() error{
		debian.installMySQLWhenMissing,
		restrictToLoopback,
		debian.enableMySQL,
		debian.restartMySQL,
		checkMySQLResponds,
		allowPasswordlessRoot,
		verifyRootAccess,
	}

	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}

	return nil
}

func (debian *Debian) installMySQLWhenMissing() error {
	if debian.apt.IsInstalled("mariadb-server") {
		return errors.New("mariadb is already installed")
	}

	if debian.apt.IsInstalled(packageName) {
		return nil
	}

	aptAvailable, err := debian.verifyMySQLAptAvailable()
	if err != nil {
		return err
	}

	externalRepositoryAvailable, err := debian.verifyMySQLExternalRepositoryAvailable()
	if err != nil {
		return err
	}

	if !externalRepositoryAvailable && !aptAvailable {
		return errors.New("mysql is not supported on this system. you can install mariadb instead")
	}

	if err := debian.addRepositoryWhenAvailable(externalRepositoryAvailable); err != nil {
		return err
	}

	if err := debian.apt.Install(packageName); err != nil {
		return fmt.Errorf("install mysql server: %w", err)
	}

	return nil
}

func (debian *Debian) addRepositoryWhenAvailable(externalRepositoryAvailable bool) error {
	if !externalRepositoryAvailable {
		return nil
	}

	return debian.addRepository()
}

func (debian *Debian) verifyMySQLAptAvailable() (bool, error) {
	if err := debian.apt.Update(); err != nil {
		return false, fmt.Errorf("update package list: %w", err)
	}

	output, err := command.Output("apt-cache", "madison", packageName)
	if err != nil {
		return false, fmt.Errorf("verify mysql apt availability: %w", err)
	}

	return output != "", nil
}

func (debian *Debian) verifyMySQLExternalRepositoryAvailable() (bool, error) {
	repositoryPackagesURL := fmt.Sprintf(
		"%s/dists/%s/%s/binary-%s/Packages.gz",
		debian.repositoryURL,
		debian.codename,
		mysqlVersion,
		debian.architecture,
	)

	return debian.httpClient.Exists(repositoryPackagesURL)
}

func (debian *Debian) enableMySQL() error {
	if err := debian.systemd.EnableService("mysql"); err != nil {
		return fmt.Errorf("enable mysql server: %w", err)
	}

	return nil
}

func (debian *Debian) restartMySQL() error {
	if err := debian.systemd.RestartService("mysql"); err != nil {
		return fmt.Errorf("restart mysql server: %w", err)
	}

	return nil
}

func (debian *Debian) addRepository() error {
	mySQLRepository := packagemanager.Repository{
		Name:      "mysql-devhosts",
		KeyURL:    repositoryKeyURL,
		URL:       debian.repositoryURL,
		Suite:     debian.codename,
		Component: mysqlVersion,
	}

	err := debian.apt.AddRepository(mySQLRepository)
	if err != nil {
		return fmt.Errorf("add mysql repository: %w", err)
	}

	return nil
}

func restrictToLoopback() error {
	loopbackLines := []string{
		"[mysqld]",
		"bind-address=" + localhostBindAddress,
		"mysqlx-bind-address=" + localhostBindAddress,
	}

	if err := configfile.WriteAsRoot(customMySQLConfigPath, loopbackLines); err != nil {
		return fmt.Errorf("write mysql bind config: %w", err)
	}

	return nil
}

func detectBaseDistro(osRelease *system.OSRelease) (string, error) {
	if osRelease.ContainsFamily(ubuntu) {
		return ubuntu, nil
	}

	if osRelease.ContainsFamily(debian) {
		return debian, nil
	}

	return "", fmt.Errorf("unknown os-release %s", osRelease.ID)
}

func detectCodename(osRelease *system.OSRelease) (string, error) {
	isUbuntu := osRelease.ContainsFamily(ubuntu)
	ubuntuCodename := cmp.Or(osRelease.UbuntuCodename, osRelease.VersionCodename)

	if isUbuntu && ubuntuCodename != "" {
		return ubuntuCodename, nil
	}

	if isUbuntu {
		return "", fmt.Errorf("ubuntu codename not found for %s", osRelease.ID)
	}

	isDebian := osRelease.ContainsFamily(debian)
	debianCodename := cmp.Or(osRelease.DebianCodename, osRelease.VersionCodename)

	if isDebian && debianCodename != "" {
		return debianCodename, nil
	}

	if isDebian {
		return "", fmt.Errorf("debian codename not found for %s", osRelease.ID)
	}

	return "", fmt.Errorf("unknown os-release %s", osRelease.ID)
}

func allowPasswordlessRoot() error {
	if err := command.RunAsRoot("mysql", "-u", "root", "-e", passwordlessRootStatement); err != nil {
		return fmt.Errorf("configure mysql root user: %w", err)
	}

	return nil
}

func verifyRootAccess() error {
	if err := command.RunSilently("mysql", "-u", "root", "-e", "SELECT 1;"); err != nil {
		return fmt.Errorf("verify mysql root access: %w", err)
	}

	return nil
}

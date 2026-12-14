package mysql

import (
	"errors"
	"fmt"
	"time"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/httpclient"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/packagemanager"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/system"
)

const (
	mysqlVersion         = "mysql-8.4-lts"
	localhostBindAddress = "127.0.0.1"
	readinessAttempts    = 30
	readinessInterval    = time.Second
)

type Installer interface {
	Install() error
}

func New(operatingSystem *system.OperatingSystem, httpClient *httpclient.Client) (Installer, error) {
	if operatingSystem.Family == system.Debian {
		return buildDebianInstaller(operatingSystem, httpClient)
	}

	return nil, fmt.Errorf("unsupported operating system: %s", operatingSystem.Family)
}

func buildDebianInstaller(operatingSystem *system.OperatingSystem, httpClient *httpclient.Client) (Installer, error) {
	apt := packagemanager.NewApt(httpClient)
	systemd := system.NewSystemd()

	debianInstaller, err := NewDebian(operatingSystem.OSRelease, apt, systemd, httpClient)
	if err != nil {
		return nil, err
	}

	return debianInstaller, nil
}

func checkMySQLResponds() error {
	for range readinessAttempts {
		if command.RunSilently("mysqladmin", "ping", "--silent") == nil {
			return nil
		}

		time.Sleep(readinessInterval)
	}

	return errors.New("mysql did not become ready in time")
}

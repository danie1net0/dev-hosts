package frankenphp

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/httpclient"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/packagemanager"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/system"
)

const (
	frankenphpBinaryName = "frankenphp"
	httpAddress          = "127.0.0.1:80"
	adminAddress         = "127.0.0.1:2019"
	adminConfigURL       = "http://" + adminAddress + "/config/"
)

type WebServer interface {
	Install() error
	Reload() error
	Configure() error
}

func New(operatingSystem *system.OperatingSystem, httpClient *httpclient.Client, sitesDirectory string) (WebServer, error) {
	switch operatingSystem.Family {
	case system.Darwin:
		darwin, err := NewDarwin(packagemanager.NewBrew(), sitesDirectory)
		if err != nil {
			return nil, err
		}

		return darwin, nil
	case system.Debian:
		return NewDebian(packagemanager.NewApt(httpClient), system.NewSystemd(), sitesDirectory), nil
	default:
		return nil, fmt.Errorf("web server is not supported on %s", operatingSystem.Family)
	}
}

func caddyfileLines(sitesDirectory string) []string {
	return []string{
		"{",
		"\tfrankenphp",
		"}",
		"",
		fmt.Sprintf(`import "%s/*.caddyfile"`, sitesDirectory),
	}
}

func makeSitesDirectory(sitesDirectory string) error {
	if err := os.MkdirAll(sitesDirectory, 0o755); err != nil {
		return fmt.Errorf("create sites directory: %w", err)
	}

	return nil
}

func validateCaddyfile(path string) error {
	if err := command.RunSilently(frankenphpBinaryName, "validate", "--config", path); err != nil {
		return fmt.Errorf("validate caddyfile: %w", err)
	}

	return nil
}

func checkFrankenPHPResponds() error {
	requestContext, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	for {
		err := requestAdminConfig(requestContext)
		if err == nil {
			return nil
		}

		select {
		case <-requestContext.Done():
			return fmt.Errorf("frankenphp is not answering on %s: %w", adminConfigURL, err)
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func requestAdminConfig(requestContext context.Context) error {
	request, err := http.NewRequestWithContext(requestContext, http.MethodGet, adminConfigURL, nil)
	if err != nil {
		return err
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}

	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %s", response.Status)
	}

	return nil
}

func checkPortsAvailability() error {
	if err := checkPortAvailable(httpAddress); err != nil {
		return err
	}

	if err := checkPortAvailable(adminAddress); err != nil {
		return err
	}

	return nil
}

func checkPortAvailable(address string) error {
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("invalid address %s: %w", address, err)
	}

	connection, err := net.DialTimeout("tcp", address, time.Second)
	if err != nil {
		return nil
	}

	connection.Close()

	return fmt.Errorf(`%s is already in use by another program, run "lsof -i :%s" to find it`, address, port)
}

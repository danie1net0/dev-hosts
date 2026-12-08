package packagemanager

import (
	"fmt"
	"path/filepath"
	"strings"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/configfile"
)

const (
	keyringDirectory = "/etc/apt/keyrings"
	sourcesDirectory = "/etc/apt/sources.list.d"
)

type Downloader interface {
	Download(url string) ([]byte, error)
}

type Apt struct {
	downloader Downloader
}

type Repository struct {
	Name      string
	KeyURL    string
	URL       string
	Suite     string
	Component string
}

func NewApt(downloader Downloader) *Apt {
	return &Apt{
		downloader: downloader,
	}
}

func (*Apt) Name() string {
	return "apt"
}

func (*Apt) Install(packages ...string) error {
	return command.RunAsRoot("apt-get", append([]string{"install", "-y"}, packages...)...)
}

func (*Apt) IsInstalled(packageName string) bool {
	output, err := command.Output("dpkg-query", "-W", "-f=${Status}", packageName)
	if err != nil {
		return false
	}

	fields := strings.Fields(output)

	return len(fields) == 3 && fields[2] == "installed"
}

func (apt *Apt) AddRepository(repository Repository) error {
	repositoryKey, err := apt.downloader.Download(repository.KeyURL)
	if err != nil {
		return err
	}

	err = command.InstallDirectory(keyringDirectory, "0755")
	if err != nil {
		return fmt.Errorf("create keyring directory: %w", err)
	}

	keyPath := filepath.Join(keyringDirectory, repository.Name+".asc")
	err = command.WriteFileAsRoot(keyPath, repositoryKey)
	if err != nil {
		return fmt.Errorf("write repository key: %w", err)
	}

	repositoryLine := fmt.Sprintf("deb [signed-by=%s] %s %s %s", keyPath, repository.URL, repository.Suite, repository.Component)
	sourceList := filepath.Join(sourcesDirectory, repository.Name+".list")
	err = configfile.WriteAsRoot(sourceList, []string{repositoryLine})
	if err != nil {
		return fmt.Errorf("write repository line: %w", err)
	}

	err = command.RunAsRoot("apt-get", "update")
	if err != nil {
		return fmt.Errorf("update package list: %w", err)
	}

	return nil
}

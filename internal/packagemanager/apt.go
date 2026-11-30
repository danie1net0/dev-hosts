package packagemanager

import (
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"gitlab.com/danie1net0/dev-hosts/internal/command"
)

type Apt struct{}

type Repository struct {
	Name      string
	KeyURL    string
	URL       string
	Suite     string
	Component string
}

const (
	keyringDirectory = "/etc/apt/keyrings"
	sourcesDirectory = "/etc/apt/sources.list.d"
)

func NewApt() *Apt {
	return &Apt{}
}

func (apt *Apt) Name() string {
	return "apt"
}

func (apt *Apt) Install(packages ...string) error {
	return command.RunAsRoot("apt-get", append([]string{"install", "-y"}, packages...)...)
}

func (apt *Apt) IsInstalled(packageName string) bool {
	output, err := command.Output("dpkg-query", "-W", "-f=${Status}", packageName)
	if err != nil {
		return false
	}

	fields := strings.Fields(output)

	return len(fields) == 3 && fields[2] == "installed"
}

func (apt *Apt) IsRootRequired() bool {
	return true
}

func (apt *Apt) AddRepository(repository Repository) error {
	response, err := http.Get(repository.KeyURL)
	if err != nil {
		return fmt.Errorf("download repository key: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("download repository key with status %d", response.StatusCode)
	}

	repositoryKey, err := io.ReadAll(response.Body)
	if err != nil {
		return fmt.Errorf("read repository key: %w", err)
	}

	err = command.RunAsRoot("install", "-d", "-m", "0755", keyringDirectory)
	if err != nil {
		return fmt.Errorf("create keyring directory: %w", err)
	}

	keyPath := filepath.Join(keyringDirectory, repository.Name+".asc")
	err = command.WriteFileAsRoot(keyPath, repositoryKey)
	if err != nil {
		return fmt.Errorf("write repository key: %w", err)
	}

	repositoryLine := fmt.Sprintf("deb [signed-by=%s] %s %s %s\n", keyPath, repository.URL, repository.Suite, repository.Component)
	sourceList := filepath.Join(sourcesDirectory, repository.Name+".list")
	err = command.WriteFileAsRoot(sourceList, []byte(repositoryLine))
	if err != nil {
		return fmt.Errorf("write repository line: %w", err)
	}

	err = command.RunAsRoot("apt-get", "update")
	if err != nil {
		return fmt.Errorf("update package list: %w", err)
	}

	return nil
}

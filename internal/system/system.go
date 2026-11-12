package system

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"runtime"
	"slices"
	"strings"

	"gitlab.com/danie1net0/dev-hosts/internal/packagemanager"
)

type Family string

const (
	Darwin Family = "darwin"
	Debian Family = "debian"
	Arch   Family = "arch"
	Fedora Family = "fedora"
)

var knownLinuxFamilies = []Family{Debian, Arch, Fedora}

var (
	currentOperatingSystem       = runtime.GOOS
	rootFileSystem         fs.FS = os.DirFS("/")
)

type OperatingSystem struct {
	Family         Family
	PackageManager packagemanager.Manager
}

func NewOperatingSystem(family Family, packageManager packagemanager.Manager) *OperatingSystem {
	return &OperatingSystem{
		Family:         family,
		PackageManager: packageManager,
	}
}

func (operatingSystem *OperatingSystem) Install(packages ...string) error {
	var missing []string

	for _, packageName := range packages {
		if operatingSystem.PackageManager.IsInstalled(packageName) {
			continue
		}

		missing = append(missing, packageName)
	}

	if len(missing) == 0 {
		return nil
	}

	return operatingSystem.PackageManager.Install(missing...)
}

func Detect() (*OperatingSystem, error) {
	operatingSystemName := currentOperatingSystem
	if operatingSystemName == "darwin" {
		return NewOperatingSystem(Darwin, packagemanager.NewBrew()), nil
	}

	if operatingSystemName != "linux" {
		return nil, fmt.Errorf("%s is not supported yet", operatingSystemName)
	}

	linuxFamily, err := detectLinux(rootFileSystem)
	if err != nil {
		return nil, err
	}

	if linuxFamily == Debian {
		return NewOperatingSystem(Debian, packagemanager.NewApt()), nil
	}

	return nil, fmt.Errorf("unsupported linux distribution %q", linuxFamily)
}

func detectLinux(fileSystem fs.FS) (Family, error) {
	osReleaseContent, err := readOSRelease(fileSystem)
	if err != nil {
		return "", err
	}

	osReleaseFields := parseOSRelease(osReleaseContent)

	osIdentifier := osReleaseFields["ID"]
	if osIdentifier == "" {
		return "", errors.New("os-release has no ID")
	}

	candidates := append([]string{osIdentifier}, strings.Fields(osReleaseFields["ID_LIKE"])...)

	for _, candidate := range candidates {
		if slices.Contains(knownLinuxFamilies, Family(candidate)) {
			return Family(candidate), nil
		}
	}

	return "", fmt.Errorf("unknown linux family %q", osIdentifier)
}

func readOSRelease(fileSystem fs.FS) (string, error) {
	osReleaseFileContent, err := fs.ReadFile(fileSystem, "etc/os-release")
	if err != nil {
		return "", fmt.Errorf("unable to read os-release: %w", err)
	}

	return string(osReleaseFileContent), nil
}

func parseOSRelease(osReleaseContent string) map[string]string {
	osReleaseLines := strings.Split(osReleaseContent, "\n")
	osReleaseFields := make(map[string]string)

	for _, line := range osReleaseLines {
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}

		osReleaseFields[key] = strings.Trim(value, "\"'")
	}

	return osReleaseFields
}

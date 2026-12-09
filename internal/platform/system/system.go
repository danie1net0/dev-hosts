package system

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"runtime"
	"slices"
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
	Family Family
}

func NewOperatingSystem(family Family) *OperatingSystem {
	return &OperatingSystem{
		Family: family,
	}
}

func Detect() (*OperatingSystem, error) {
	operatingSystemName := currentOperatingSystem
	if operatingSystemName == "darwin" {
		return NewOperatingSystem(Darwin), nil
	}

	if operatingSystemName != "linux" {
		return nil, fmt.Errorf("%s is not supported yet", operatingSystemName)
	}

	linuxFamily, err := detectLinux(rootFileSystem)
	if err != nil {
		return nil, err
	}

	if linuxFamily == Debian {
		return NewOperatingSystem(Debian), nil
	}

	return nil, fmt.Errorf("unsupported linux distribution %q", linuxFamily)
}

func detectLinux(fileSystem fs.FS) (Family, error) {
	osRelease, err := ReadOSRelease(fileSystem)
	if err != nil {
		return "", err
	}

	if osRelease.ID == "" {
		return "", errors.New("os-release has no ID")
	}

	candidates := append([]string{osRelease.ID}, osRelease.IDLike...)

	for _, candidate := range candidates {
		if slices.Contains(knownLinuxFamilies, Family(candidate)) {
			return Family(candidate), nil
		}
	}

	return "", fmt.Errorf("unknown linux family %q", osRelease.ID)
}

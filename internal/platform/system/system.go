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
	Family    Family
	OSRelease *OSRelease
}

func NewOperatingSystem(family Family, osRelease *OSRelease) *OperatingSystem {
	return &OperatingSystem{
		Family:    family,
		OSRelease: osRelease,
	}
}

func Detect() (*OperatingSystem, error) {
	operatingSystemName := currentOperatingSystem
	if operatingSystemName == "darwin" {
		return NewOperatingSystem(Darwin, nil), nil
	}

	if operatingSystemName != "linux" {
		return nil, fmt.Errorf("%s is not supported yet", operatingSystemName)
	}

	linuxFamily, osRelease, err := detectLinux(rootFileSystem)
	if err != nil {
		return nil, err
	}

	if linuxFamily == Debian {
		return NewOperatingSystem(Debian, osRelease), nil
	}

	return nil, fmt.Errorf("unsupported linux distribution %q", linuxFamily)
}

func detectLinux(fileSystem fs.FS) (Family, *OSRelease, error) {
	osRelease, err := FetchOSRelease(fileSystem)
	if err != nil {
		return "", nil, err
	}

	if osRelease.ID == "" {
		return "", nil, errors.New("os-release has no ID")
	}

	for _, candidate := range osRelease.Candidates() {
		if slices.Contains(knownLinuxFamilies, Family(candidate)) {
			return Family(candidate), osRelease, nil
		}
	}

	return "", nil, fmt.Errorf("unknown linux family %q", osRelease.ID)
}

package system

import (
	"fmt"
	"io/fs"
	"strings"
)

type OSRelease struct {
	ID              string
	IDLike          []string
	VersionCodename string
	UbuntuCodename  string
	DebianCodename  string
}

func ReadOSRelease(fileSystem fs.FS) (*OSRelease, error) {
	osReleaseContent, err := readOSRelease(fileSystem)
	if err != nil {
		return nil, err
	}

	return parseOSRelease(osReleaseContent), nil
}

func readOSRelease(fileSystem fs.FS) (string, error) {
	osReleaseFileContent, err := fs.ReadFile(fileSystem, "etc/os-release")
	if err != nil {
		return "", fmt.Errorf("unable to read os-release: %w", err)
	}

	return string(osReleaseFileContent), nil
}

func parseOSRelease(osReleaseContent string) *OSRelease {
	osReleaseLines := strings.Split(osReleaseContent, "\n")
	osRelease := &OSRelease{}

	for _, line := range osReleaseLines {
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}

		value = strings.Trim(value, "\"'")

		switch key {
		case "ID":
			osRelease.ID = value
		case "ID_LIKE":
			osRelease.IDLike = strings.Fields(value)
		case "VERSION_CODENAME":
			osRelease.VersionCodename = value
		case "UBUNTU_CODENAME":
			osRelease.UbuntuCodename = value
		case "DEBIAN_CODENAME":
			osRelease.DebianCodename = value
		}
	}

	return osRelease
}

package system

import (
	"errors"
	"io/fs"
	"reflect"
	"testing"
	"testing/fstest"
)

func TestNewOperatingSystem(test *testing.T) {
	osRelease := &OSRelease{ID: "debian"}

	operatingSystem := NewOperatingSystem(Debian, osRelease)

	if operatingSystem.Family != Debian {
		test.Errorf("Family = %q, want %q", operatingSystem.Family, Debian)
	}

	if operatingSystem.OSRelease != osRelease {
		test.Errorf("OSRelease = %p, want %p", operatingSystem.OSRelease, osRelease)
	}
}

func newOSReleaseFileSystem(content string) fstest.MapFS {
	return fstest.MapFS{
		"etc/os-release": {Data: []byte(content)},
	}
}

func stubPlatform(test *testing.T, operatingSystemName string, fileSystem fs.FS) {
	originalOperatingSystem := currentOperatingSystem
	originalFileSystem := rootFileSystem

	currentOperatingSystem = operatingSystemName
	rootFileSystem = fileSystem

	test.Cleanup(func() {
		currentOperatingSystem = originalOperatingSystem
		rootFileSystem = originalFileSystem
	})
}

func errorMessage(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}

func TestDetectLinux(test *testing.T) {
	testCases := []struct {
		name             string
		content          string
		wantFamily       Family
		wantErrorMessage string
	}{
		{
			name:       "detects debian by ID",
			content:    "ID=debian",
			wantFamily: Debian,
		},
		{
			name:       "detects fedora by ID",
			content:    "ID=fedora",
			wantFamily: Fedora,
		},
		{
			name:       "detects ubuntu as debian by ID_LIKE",
			content:    "ID=ubuntu\nID_LIKE=debian",
			wantFamily: Debian,
		},
		{
			name:       "detects archarm as arch by ID_LIKE",
			content:    "ID=archarm\nID_LIKE=arch",
			wantFamily: Arch,
		},
		{
			name:       "detects linuxmint as debian by later ID_LIKE entry",
			content:    "ID=linuxmint\nID_LIKE=\"ubuntu debian\"",
			wantFamily: Debian,
		},
		{
			name:       "detects rocky as fedora by quoted ID_LIKE",
			content:    "ID=\"rocky\"\nID_LIKE=\"rhel centos fedora\"",
			wantFamily: Fedora,
		},
		{
			name:       "prefers ID over ID_LIKE",
			content:    "ID=fedora\nID_LIKE=debian",
			wantFamily: Fedora,
		},
		{
			name:       "detects pop os as debian by ID_LIKE",
			content:    popOSRelease,
			wantFamily: Debian,
		},
		{
			name:       "detects debian without ID_LIKE",
			content:    debianOSRelease,
			wantFamily: Debian,
		},
		{
			name:       "detects arch without ID_LIKE and codename",
			content:    archOSRelease,
			wantFamily: Arch,
		},
		{
			name:             "returns error for unknown family",
			content:          "ID=opensuse-tumbleweed\nID_LIKE=\"opensuse suse\"",
			wantErrorMessage: `unknown linux family "opensuse-tumbleweed"`,
		},
		{
			name:             "returns error when ID is missing",
			content:          "ID_LIKE=debian",
			wantErrorMessage: "os-release has no ID",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			family, osRelease, err := detectLinux(newOSReleaseFileSystem(testCase.content))

			if family != testCase.wantFamily {
				test.Errorf("family = %q, want %q", family, testCase.wantFamily)
			}

			wantOSRelease := testCase.wantErrorMessage == ""
			if (osRelease != nil) != wantOSRelease {
				test.Errorf("os-release = %+v, want present %t", osRelease, wantOSRelease)
			}

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}
		})
	}

	test.Run("returns read error when os-release is missing", func(test *testing.T) {
		family, osRelease, err := detectLinux(fstest.MapFS{})

		if !errors.Is(err, fs.ErrNotExist) {
			test.Errorf("error = %v, want %v", err, fs.ErrNotExist)
		}

		if family != "" {
			test.Errorf("family = %q, want empty", family)
		}

		if osRelease != nil {
			test.Errorf("os-release = %+v, want nil", osRelease)
		}
	})
}

func TestDetect(test *testing.T) {
	testCases := []struct {
		name                string
		operatingSystemName string
		content             string
		wantOperatingSystem *OperatingSystem
		wantErrorMessage    string
	}{
		{
			name:                "detects macOS",
			operatingSystemName: "darwin",
			wantOperatingSystem: NewOperatingSystem(Darwin, nil),
		},
		{
			name:                "detects debian",
			operatingSystemName: "linux",
			content:             "ID=debian",
			wantOperatingSystem: NewOperatingSystem(Debian, &OSRelease{ID: "debian"}),
		},
		{
			name:                "detects debian derivative",
			operatingSystemName: "linux",
			content:             "ID=ubuntu\nID_LIKE=debian\nVERSION_CODENAME=noble\nUBUNTU_CODENAME=noble",
			wantOperatingSystem: NewOperatingSystem(Debian, &OSRelease{ID: "ubuntu", IDLike: []string{"debian"}, VersionCodename: "noble", UbuntuCodename: "noble"}),
		},
		{
			name:                "returns error for fedora",
			operatingSystemName: "linux",
			content:             "ID=fedora",
			wantErrorMessage:    `unsupported linux distribution "fedora"`,
		},
		{
			name:                "returns error for arch",
			operatingSystemName: "linux",
			content:             "ID=arch",
			wantErrorMessage:    `unsupported linux distribution "arch"`,
		},
		{
			name:                "returns linux detection error",
			operatingSystemName: "linux",
			content:             "ID=opensuse-tumbleweed",
			wantErrorMessage:    `unknown linux family "opensuse-tumbleweed"`,
		},
		{
			name:                "returns error for unsupported operating system",
			operatingSystemName: "windows",
			wantErrorMessage:    "windows is not supported yet",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			stubPlatform(test, testCase.operatingSystemName, newOSReleaseFileSystem(testCase.content))

			operatingSystem, err := Detect()

			if !reflect.DeepEqual(operatingSystem, testCase.wantOperatingSystem) {
				test.Errorf("operating system = %+v, want %+v", operatingSystem, testCase.wantOperatingSystem)
			}

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}
		})
	}

	test.Run("does not read os-release on macOS", func(test *testing.T) {
		stubPlatform(test, "darwin", fstest.MapFS{})

		_, err := Detect()

		if err != nil {
			test.Errorf("error = %v, want nil", err)
		}
	})

	test.Run("returns read error when os-release is missing", func(test *testing.T) {
		stubPlatform(test, "linux", fstest.MapFS{})

		operatingSystem, err := Detect()

		if !errors.Is(err, fs.ErrNotExist) {
			test.Errorf("error = %v, want %v", err, fs.ErrNotExist)
		}

		if operatingSystem != nil {
			test.Errorf("operating system = %+v, want nil", operatingSystem)
		}
	})
}

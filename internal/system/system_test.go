package system

import (
	"errors"
	"io/fs"
	"reflect"
	"testing"
	"testing/fstest"

	"gitlab.com/danie1net0/dev-hosts/internal/packagemanager"
)

var _ packagemanager.Manager = (*fakePackageManager)(nil)

type fakePackageManager struct {
	installed    map[string]bool
	installError error
	calls        [][]string
}

func (fake *fakePackageManager) Name() string {
	return "fake"
}

func (fake *fakePackageManager) Install(packages ...string) error {
	fake.calls = append(fake.calls, packages)

	return fake.installError
}

func (fake *fakePackageManager) IsInstalled(packageName string) bool {
	return fake.installed[packageName]
}

func (fake *fakePackageManager) IsRootRequired() bool {
	return false
}

func TestNewOperatingSystem(test *testing.T) {
	packageManager := &fakePackageManager{}

	operatingSystem := NewOperatingSystem(Darwin, packageManager)

	if operatingSystem.Family != Darwin {
		test.Errorf("Family = %q, want %q", operatingSystem.Family, Darwin)
	}

	if operatingSystem.PackageManager != packageManager {
		test.Errorf("PackageManager = %v, want %v", operatingSystem.PackageManager, packageManager)
	}
}

func TestOperatingSystemInstall(test *testing.T) {
	installError := errors.New("install failed")

	testCases := []struct {
		name         string
		installed    map[string]bool
		installError error
		packages     []string
		wantCalls    [][]string
		wantError    error
	}{
		{
			name:      "installs every package when none is installed",
			packages:  []string{"caddy", "mkcert"},
			wantCalls: [][]string{{"caddy", "mkcert"}},
		},
		{
			name:      "installs only missing packages in a single call",
			installed: map[string]bool{"caddy": true},
			packages:  []string{"caddy", "mkcert", "dnsmasq"},
			wantCalls: [][]string{{"mkcert", "dnsmasq"}},
		},
		{
			name:      "skips install when every package is installed",
			installed: map[string]bool{"caddy": true, "mkcert": true},
			packages:  []string{"caddy", "mkcert"},
		},
		{
			name: "skips install when no package is given",
		},
		{
			name:         "returns package manager error",
			installError: installError,
			packages:     []string{"caddy"},
			wantCalls:    [][]string{{"caddy"}},
			wantError:    installError,
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			packageManager := &fakePackageManager{
				installed:    testCase.installed,
				installError: testCase.installError,
			}

			err := NewOperatingSystem(Debian, packageManager).Install(testCase.packages...)

			if !errors.Is(err, testCase.wantError) {
				test.Errorf("error = %v, want %v", err, testCase.wantError)
			}

			if !reflect.DeepEqual(packageManager.calls, testCase.wantCalls) {
				test.Errorf("Install calls = %v, want %v", packageManager.calls, testCase.wantCalls)
			}
		})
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

func TestParseOSRelease(test *testing.T) {
	testCases := []struct {
		name       string
		content    string
		wantFields map[string]string
	}{
		{
			name:       "parses unquoted values",
			content:    "ID=debian\nVERSION_ID=12",
			wantFields: map[string]string{"ID": "debian", "VERSION_ID": "12"},
		},
		{
			name:       "removes double quotes",
			content:    `PRETTY_NAME="Debian GNU/Linux 12 (bookworm)"`,
			wantFields: map[string]string{"PRETTY_NAME": "Debian GNU/Linux 12 (bookworm)"},
		},
		{
			name:       "removes single quotes",
			content:    "ID='fedora'",
			wantFields: map[string]string{"ID": "fedora"},
		},
		{
			name:       "keeps equals sign inside value",
			content:    `HOME_URL="https://example.com/?page=1"`,
			wantFields: map[string]string{"HOME_URL": "https://example.com/?page=1"},
		},
		{
			name:       "keeps empty value",
			content:    "VARIANT_ID=",
			wantFields: map[string]string{"VARIANT_ID": ""},
		},
		{
			name:       "ignores lines without separator",
			content:    "# comment\n\nID=arch\n",
			wantFields: map[string]string{"ID": "arch"},
		},
		{
			name:       "returns empty map for empty content",
			content:    "",
			wantFields: map[string]string{},
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			fields := parseOSRelease(testCase.content)

			if !reflect.DeepEqual(fields, testCase.wantFields) {
				test.Errorf("fields = %v, want %v", fields, testCase.wantFields)
			}
		})
	}
}

func TestReadOSRelease(test *testing.T) {
	test.Run("returns file content", func(test *testing.T) {
		content, err := readOSRelease(newOSReleaseFileSystem("ID=debian\n"))

		if err != nil {
			test.Fatalf("error = %v, want nil", err)
		}

		if content != "ID=debian\n" {
			test.Errorf("content = %q, want %q", content, "ID=debian\n")
		}
	})

	test.Run("wraps missing file error", func(test *testing.T) {
		content, err := readOSRelease(fstest.MapFS{})

		if !errors.Is(err, fs.ErrNotExist) {
			test.Errorf("error = %v, want %v", err, fs.ErrNotExist)
		}

		if content != "" {
			test.Errorf("content = %q, want empty", content)
		}
	})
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
			family, err := detectLinux(newOSReleaseFileSystem(testCase.content))

			if family != testCase.wantFamily {
				test.Errorf("family = %q, want %q", family, testCase.wantFamily)
			}

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}
		})
	}

	test.Run("returns read error when os-release is missing", func(test *testing.T) {
		family, err := detectLinux(fstest.MapFS{})

		if !errors.Is(err, fs.ErrNotExist) {
			test.Errorf("error = %v, want %v", err, fs.ErrNotExist)
		}

		if family != "" {
			test.Errorf("family = %q, want empty", family)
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
			name:                "detects macOS with brew",
			operatingSystemName: "darwin",
			wantOperatingSystem: NewOperatingSystem(Darwin, packagemanager.NewBrew()),
		},
		{
			name:                "detects debian with apt",
			operatingSystemName: "linux",
			content:             "ID=debian",
			wantOperatingSystem: NewOperatingSystem(Debian, packagemanager.NewApt()),
		},
		{
			name:                "detects debian derivative with apt",
			operatingSystemName: "linux",
			content:             "ID=ubuntu\nID_LIKE=debian",
			wantOperatingSystem: NewOperatingSystem(Debian, packagemanager.NewApt()),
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

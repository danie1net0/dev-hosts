package system

import (
	"errors"
	"reflect"
	"testing"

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

	operatingSystem := NewOperatingSystem("macOS", packageManager)

	if operatingSystem.Name != "macOS" {
		test.Errorf("Name = %q, want %q", operatingSystem.Name, "macOS")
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

			err := NewOperatingSystem("test", packageManager).Install(testCase.packages...)

			if !errors.Is(err, testCase.wantError) {
				test.Errorf("error = %v, want %v", err, testCase.wantError)
			}

			if !reflect.DeepEqual(packageManager.calls, testCase.wantCalls) {
				test.Errorf("Install calls = %v, want %v", packageManager.calls, testCase.wantCalls)
			}
		})
	}
}

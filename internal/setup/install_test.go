package setup

import (
	"errors"
	"reflect"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/packagemanager/packagemanagertest"
	"gitlab.com/danie1net0/dev-hosts/internal/system"
)

func TestInstallExecute(test *testing.T) {
	installError := errors.New("install failed")

	testCases := []struct {
		name         string
		installed    map[string]bool
		installError error
		wantCalls    [][]string
		wantError    error
	}{
		{
			name:      "installs every required package",
			wantCalls: [][]string{{"dnsmasq", "mkcert"}},
		},
		{
			name:      "installs only missing required packages",
			installed: map[string]bool{"dnsmasq": true},
			wantCalls: [][]string{{"mkcert"}},
		},
		{
			name:      "skips install when every required package is installed",
			installed: map[string]bool{"dnsmasq": true, "mkcert": true},
		},
		{
			name:         "returns operating system install error",
			installError: installError,
			wantCalls:    [][]string{{"dnsmasq", "mkcert"}},
			wantError:    installError,
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			packageManager := &packagemanagertest.Fake{
				Installed:    testCase.installed,
				InstallError: testCase.installError,
			}
			operatingSystem := system.NewOperatingSystem(system.Debian, packageManager)

			err := NewInstall(operatingSystem).Execute()

			if !errors.Is(err, testCase.wantError) {
				test.Errorf("error = %v, want %v", err, testCase.wantError)
			}

			if !reflect.DeepEqual(packageManager.Calls, testCase.wantCalls) {
				test.Errorf("Install calls = %v, want %v", packageManager.Calls, testCase.wantCalls)
			}
		})
	}
}

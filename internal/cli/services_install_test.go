package cli

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/database/mysql"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/system"
)

type fakeServiceInstaller struct {
	installError error
	calls        int
}

func (installer *fakeServiceInstaller) Install() error {
	installer.calls++

	return installer.installError
}

type fakeInstallerProvider struct {
	operatingSystem          *system.OperatingSystem
	detectError              error
	installer                *fakeServiceInstaller
	installerError           error
	detectCalls              int
	installerOperatingSystem *system.OperatingSystem
	installerNames           []string
}

func (provider *fakeInstallerProvider) Detect() (*system.OperatingSystem, error) {
	provider.detectCalls++

	return provider.operatingSystem, provider.detectError
}

func (provider *fakeInstallerProvider) Installer(operatingSystem *system.OperatingSystem, name string) (serviceInstaller, error) {
	provider.installerOperatingSystem = operatingSystem
	provider.installerNames = append(provider.installerNames, name)

	if provider.installerError != nil {
		return nil, provider.installerError
	}

	return provider.installer, nil
}

func newFakeInstallerProvider() *fakeInstallerProvider {
	return &fakeInstallerProvider{
		operatingSystem: debianOperatingSystem(),
		installer:       &fakeServiceInstaller{},
	}
}

func executeServicesInstall(provider installerProvider, arguments ...string) commandResult {
	var output bytes.Buffer
	var errorOutput bytes.Buffer

	command := newServicesInstallCommand(provider)
	command.SetOut(&output)
	command.SetErr(&errorOutput)
	command.SetArgs(arguments)

	err := command.Execute()

	return commandResult{
		output:      output.String(),
		errorOutput: errorOutput.String(),
		err:         err,
	}
}

func TestServicesInstallCommand(test *testing.T) {
	test.Run("installs given service on detected operating system", func(test *testing.T) {
		provider := newFakeInstallerProvider()

		result := executeServicesInstall(provider, "mysql")

		if result.err != nil {
			test.Fatalf("error = %v, want nil", result.err)
		}

		if provider.installerOperatingSystem != provider.operatingSystem {
			test.Errorf("installer operating system = %+v, want %+v", provider.installerOperatingSystem, provider.operatingSystem)
		}

		if want := []string{"mysql"}; !reflect.DeepEqual(provider.installerNames, want) {
			test.Errorf("installer names = %q, want %q", provider.installerNames, want)
		}

		if provider.installer.calls != 1 {
			test.Errorf("install calls = %d, want 1", provider.installer.calls)
		}

		for _, want := range []string{"Installing service mysql...", "Service mysql installed successfully"} {
			if !strings.Contains(result.output, want) {
				test.Errorf("output = %q, want %q", result.output, want)
			}
		}
	})

	test.Run("returns detect error without building installer", func(test *testing.T) {
		detectError := errors.New("detect failed")
		provider := newFakeInstallerProvider()
		provider.detectError = detectError

		result := executeServicesInstall(provider, "mysql")

		if result.err != detectError {
			test.Errorf("error = %v, want %v", result.err, detectError)
		}

		if len(provider.installerNames) != 0 {
			test.Errorf("installer names = %q, want empty", provider.installerNames)
		}
	})

	test.Run("returns installer error without installing", func(test *testing.T) {
		installerError := errors.New("installer failed")
		provider := newFakeInstallerProvider()
		provider.installerError = installerError

		result := executeServicesInstall(provider, "mysql")

		if result.err != installerError {
			test.Errorf("error = %v, want %v", result.err, installerError)
		}

		if provider.installer.calls != 0 {
			test.Errorf("install calls = %d, want 0", provider.installer.calls)
		}

		if strings.Contains(result.output, "Installing service") {
			test.Errorf("output = %q, want no installing message", result.output)
		}
	})

	test.Run("returns install error without success message", func(test *testing.T) {
		installError := errors.New("install failed")
		provider := newFakeInstallerProvider()
		provider.installer.installError = installError

		result := executeServicesInstall(provider, "mysql")

		if result.err != installError {
			test.Errorf("error = %v, want %v", result.err, installError)
		}

		if strings.Contains(result.output, "installed successfully") {
			test.Errorf("output = %q, want no success message", result.output)
		}
	})

	argumentCases := []struct {
		name             string
		arguments        []string
		wantErrorMessage string
	}{
		{name: "rejects missing service", arguments: nil, wantErrorMessage: "accepts 1 arg(s), received 0"},
		{name: "rejects more than one service", arguments: []string{"mysql", "mysql"}, wantErrorMessage: "accepts 1 arg(s), received 2"},
		{name: "rejects unknown service", arguments: []string{"postgres"}, wantErrorMessage: `invalid argument "postgres" for "install"`},
		{name: "rejects service in uppercase", arguments: []string{"MySQL"}, wantErrorMessage: `invalid argument "MySQL" for "install"`},
	}

	for _, testCase := range argumentCases {
		test.Run(testCase.name+" without detecting operating system", func(test *testing.T) {
			provider := newFakeInstallerProvider()

			result := executeServicesInstall(provider, testCase.arguments...)

			if errorMessage(result.err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(result.err), testCase.wantErrorMessage)
			}

			if provider.detectCalls != 0 {
				test.Errorf("detect calls = %d, want 0", provider.detectCalls)
			}
		})
	}
}

func TestSystemInstallerProvider(test *testing.T) {
	provider := systemInstallerProvider{httpClient: testClient}

	test.Run("detects operating system with system detect", func(test *testing.T) {
		wantOperatingSystem, wantError := system.Detect()

		operatingSystem, err := provider.Detect()

		if !reflect.DeepEqual(operatingSystem, wantOperatingSystem) {
			test.Errorf("operating system = %+v, want %+v", operatingSystem, wantOperatingSystem)
		}

		if errorMessage(err) != errorMessage(wantError) {
			test.Errorf("error = %q, want %q", errorMessage(err), errorMessage(wantError))
		}
	})

	test.Run("builds mysql installer", func(test *testing.T) {
		osRelease := &system.OSRelease{ID: "debian", VersionCodename: "bookworm"}
		operatingSystem := system.NewOperatingSystem(system.Debian, osRelease)

		installer, err := provider.Installer(operatingSystem, "mysql")

		if err != nil {
			test.Fatalf("error = %v, want nil", err)
		}

		if _, isMySQLDebian := installer.(*mysql.Debian); !isMySQLDebian {
			test.Errorf("installer = %T, want *mysql.Debian", installer)
		}
	})

	test.Run("returns mysql factory error without installer", func(test *testing.T) {
		installer, err := provider.Installer(system.NewOperatingSystem(system.Darwin, nil), "mysql")

		if installer != nil {
			test.Errorf("installer = %T, want nil", installer)
		}

		if wantErrorMessage := "unsupported operating system: darwin"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})

	test.Run("returns error for unknown service", func(test *testing.T) {
		installer, err := provider.Installer(debianOperatingSystem(), "postgres")

		if installer != nil {
			test.Errorf("installer = %T, want nil", installer)
		}

		if wantErrorMessage := "service postgres is not available"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})
}

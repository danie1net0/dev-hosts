package cli

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/database/mysql"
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
	installer      *fakeServiceInstaller
	installerError error
	installerNames []string
}

func (provider *fakeInstallerProvider) Installer(name string) (serviceInstaller, error) {
	provider.installerNames = append(provider.installerNames, name)

	if provider.installerError != nil {
		return nil, provider.installerError
	}

	return provider.installer, nil
}

func newFakeInstallerProvider() *fakeInstallerProvider {
	return &fakeInstallerProvider{
		installer: &fakeServiceInstaller{},
	}
}

func executeServicesInstall(provider serviceInstallerProvider, arguments ...string) commandResult {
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
	test.Run("installs given service", func(test *testing.T) {
		provider := newFakeInstallerProvider()

		result := executeServicesInstall(provider, "mysql")

		if result.err != nil {
			test.Fatalf("error = %v, want nil", result.err)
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
		test.Run(testCase.name+" without building installer", func(test *testing.T) {
			provider := newFakeInstallerProvider()

			result := executeServicesInstall(provider, testCase.arguments...)

			if errorMessage(result.err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(result.err), testCase.wantErrorMessage)
			}

			if len(provider.installerNames) != 0 {
				test.Errorf("installer names = %q, want empty", provider.installerNames)
			}
		})
	}
}

func TestDefaultServiceInstallerProvider(test *testing.T) {
	provider := defaultServiceInstallerProvider{httpClient: testClient}

	test.Run("is built from environment", func(test *testing.T) {
		if got := newServiceInstallerProvider(testEnvironment); got != provider {
			test.Errorf("provider = %+v, want %+v", got, provider)
		}
	})

	test.Run("builds mysql installer for detected operating system", func(test *testing.T) {
		installer, err := provider.Installer("mysql")

		wantInstaller, wantError := mysql.New(detectedOperatingSystem(test), testClient)
		if errorMessage(err) != errorMessage(wantError) {
			test.Errorf("error = %q, want %q", errorMessage(err), errorMessage(wantError))
		}

		if reflect.TypeOf(installer) != reflect.TypeOf(wantInstaller) {
			test.Errorf("installer = %T, want %T", installer, wantInstaller)
		}
	})

	test.Run("returns error for unknown service", func(test *testing.T) {
		installer, err := provider.Installer("postgres")

		if installer != nil {
			test.Errorf("installer = %T, want nil", installer)
		}

		if wantErrorMessage := "service postgres is not available"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})
}

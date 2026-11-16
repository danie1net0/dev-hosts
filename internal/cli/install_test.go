package cli

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/packagemanager/packagemanagertest"
	"gitlab.com/danie1net0/dev-hosts/internal/system"
)

const successfulInstallOutput = "Detecting operating system...\n" +
	"Installing required packages...\n" +
	"Required packages are ready.\n"

type commandResult struct {
	output      string
	errorOutput string
	err         error
}

func executeCommand(detect func() (*system.OperatingSystem, error), arguments ...string) commandResult {
	var output bytes.Buffer
	var errorOutput bytes.Buffer

	command := newRootCommand(detect)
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

func detectWith(packageManager *packagemanagertest.Fake) func() (*system.OperatingSystem, error) {
	return func() (*system.OperatingSystem, error) {
		return system.NewOperatingSystem(system.Debian, packageManager), nil
	}
}

func errorMessage(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}

func TestInstallCommand(test *testing.T) {
	installError := errors.New("install failed")

	testCases := []struct {
		name             string
		installed        map[string]bool
		installError     error
		wantCalls        [][]string
		wantOutput       string
		wantErrorMessage string
	}{
		{
			name:       "installs missing required packages",
			wantCalls:  [][]string{{"dnsmasq", "mkcert"}},
			wantOutput: successfulInstallOutput,
		},
		{
			name:       "skips required packages already installed",
			installed:  map[string]bool{"dnsmasq": true, "mkcert": true},
			wantOutput: successfulInstallOutput,
		},
		{
			name:             "returns install error with context",
			installError:     installError,
			wantCalls:        [][]string{{"dnsmasq", "mkcert"}},
			wantOutput:       "Detecting operating system...\nInstalling required packages...\n",
			wantErrorMessage: "failed to install required packages: install failed",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			packageManager := &packagemanagertest.Fake{
				Installed:    testCase.installed,
				InstallError: testCase.installError,
			}

			result := executeCommand(detectWith(packageManager), "install")

			if errorMessage(result.err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(result.err), testCase.wantErrorMessage)
			}

			if result.output != testCase.wantOutput {
				test.Errorf("output = %q, want %q", result.output, testCase.wantOutput)
			}

			if !reflect.DeepEqual(packageManager.Calls, testCase.wantCalls) {
				test.Errorf("Install calls = %v, want %v", packageManager.Calls, testCase.wantCalls)
			}
		})
	}

	test.Run("returns detect error without installing", func(test *testing.T) {
		detectError := errors.New("windows is not supported yet")
		detect := func() (*system.OperatingSystem, error) {
			return nil, detectError
		}

		result := executeCommand(detect, "install")

		if !errors.Is(result.err, detectError) {
			test.Errorf("error = %v, want %v", result.err, detectError)
		}

		if result.output != "Detecting operating system...\n" {
			test.Errorf("output = %q, want %q", result.output, "Detecting operating system...\n")
		}
	})

	test.Run("prints error without usage when install fails", func(test *testing.T) {
		packageManager := &packagemanagertest.Fake{InstallError: installError}

		result := executeCommand(detectWith(packageManager), "install")

		wantErrorOutput := "Error: failed to install required packages: install failed\n"
		if result.errorOutput != wantErrorOutput {
			test.Errorf("error output = %q, want %q", result.errorOutput, wantErrorOutput)
		}
	})

	test.Run("rejects extra arguments without installing", func(test *testing.T) {
		packageManager := &packagemanagertest.Fake{}

		result := executeCommand(detectWith(packageManager), "install", "foo")

		wantErrorMessage := `unknown command "foo" for "devhosts install"`
		if errorMessage(result.err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(result.err), wantErrorMessage)
		}

		if packageManager.Calls != nil {
			test.Errorf("Install calls = %v, want none", packageManager.Calls)
		}
	})

	test.Run("shows help without detecting operating system", func(test *testing.T) {
		detect := func() (*system.OperatingSystem, error) {
			test.Error("detect called, want not called")

			return nil, nil
		}

		result := executeCommand(detect, "install", "--help")

		if result.err != nil {
			test.Errorf("error = %v, want nil", result.err)
		}

		if !strings.Contains(result.output, "devhosts install") {
			test.Errorf("output = %q, want help for devhosts install", result.output)
		}
	})
}

package cli

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/packagemanager/packagemanagertest"
	"gitlab.com/danie1net0/dev-hosts/internal/setup"
	"gitlab.com/danie1net0/dev-hosts/internal/system"
)

const detectingOutput = "Detecting operating system...\n"

const packagesOutput = "Installing required packages...\n" +
	"Installing required packages: done\n"

const frankenPHPOutput = "Installing FrankenPHP...\n" +
	"Installing FrankenPHP: done\n"

type commandResult struct {
	output      string
	errorOutput string
	err         error
}

type fakeWebServer struct {
	installError error
	calls        int
}

func (webServer *fakeWebServer) Install() error {
	webServer.calls++

	return webServer.installError
}

func executeCommand(dependencies commandDependencies, arguments ...string) commandResult {
	var output bytes.Buffer
	var errorOutput bytes.Buffer

	command := newRootCommand(dependencies)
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

func dependenciesWith(operatingSystem *system.OperatingSystem, webServer *fakeWebServer) commandDependencies {
	return commandDependencies{
		detect: func() (*system.OperatingSystem, error) {
			return operatingSystem, nil
		},
		newWebServer: func(*system.OperatingSystem) (setup.WebServer, error) {
			return webServer, nil
		},
	}
}

func debianWith(packageManager *packagemanagertest.Fake) *system.OperatingSystem {
	return system.NewOperatingSystem(system.Debian, packageManager)
}

func unusedDependencies(test *testing.T) commandDependencies {
	return commandDependencies{
		detect: func() (*system.OperatingSystem, error) {
			test.Error("detect called, want not called")

			return nil, nil
		},
		newWebServer: func(*system.OperatingSystem) (setup.WebServer, error) {
			test.Error("newWebServer called, want not called")

			return nil, nil
		},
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
	webServerError := errors.New("download failed")

	testCases := []struct {
		name               string
		family             system.Family
		installed          map[string]bool
		installError       error
		webServerError     error
		wantCalls          [][]string
		wantWebServerCalls int
		wantOutput         string
		wantErrorMessage   string
	}{
		{
			name:               "installs missing required packages and frankenphp on debian",
			family:             system.Debian,
			wantCalls:          [][]string{{"dnsmasq", "mkcert"}},
			wantWebServerCalls: 1,
			wantOutput:         detectingOutput + packagesOutput + frankenPHPOutput,
		},
		{
			name:               "installs missing required packages and frankenphp on macos",
			family:             system.Darwin,
			wantCalls:          [][]string{{"dnsmasq", "mkcert"}},
			wantWebServerCalls: 1,
			wantOutput:         detectingOutput + packagesOutput + frankenPHPOutput,
		},
		{
			name:               "skips required packages already installed",
			family:             system.Debian,
			installed:          map[string]bool{"dnsmasq": true, "mkcert": true},
			wantWebServerCalls: 1,
			wantOutput:         detectingOutput + packagesOutput + frankenPHPOutput,
		},
		{
			name:             "returns install error with context without installing frankenphp",
			family:           system.Debian,
			installError:     installError,
			wantCalls:        [][]string{{"dnsmasq", "mkcert"}},
			wantOutput:       detectingOutput + "Installing required packages...\n",
			wantErrorMessage: "install required packages: install failed",
		},
		{
			name:               "returns frankenphp error with context",
			family:             system.Debian,
			webServerError:     webServerError,
			wantCalls:          [][]string{{"dnsmasq", "mkcert"}},
			wantWebServerCalls: 1,
			wantOutput:         detectingOutput + packagesOutput + "Installing FrankenPHP...\n",
			wantErrorMessage:   "install frankenphp: download failed",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			packageManager := &packagemanagertest.Fake{
				Installed:    testCase.installed,
				InstallError: testCase.installError,
			}
			operatingSystem := system.NewOperatingSystem(testCase.family, packageManager)
			webServer := &fakeWebServer{installError: testCase.webServerError}

			result := executeCommand(dependenciesWith(operatingSystem, webServer), "install")

			if errorMessage(result.err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(result.err), testCase.wantErrorMessage)
			}

			if result.output != testCase.wantOutput {
				test.Errorf("output = %q, want %q", result.output, testCase.wantOutput)
			}

			if !reflect.DeepEqual(packageManager.Calls, testCase.wantCalls) {
				test.Errorf("Install calls = %v, want %v", packageManager.Calls, testCase.wantCalls)
			}

			if webServer.calls != testCase.wantWebServerCalls {
				test.Errorf("web server Install calls = %d, want %d", webServer.calls, testCase.wantWebServerCalls)
			}
		})
	}

	test.Run("returns detect error without installing", func(test *testing.T) {
		detectError := errors.New("windows is not supported yet")
		dependencies := unusedDependencies(test)
		dependencies.detect = func() (*system.OperatingSystem, error) {
			return nil, detectError
		}

		result := executeCommand(dependencies, "install")

		if !errors.Is(result.err, detectError) {
			test.Errorf("error = %v, want %v", result.err, detectError)
		}

		if result.output != detectingOutput {
			test.Errorf("output = %q, want %q", result.output, detectingOutput)
		}
	})

	test.Run("creates web server for detected operating system", func(test *testing.T) {
		operatingSystem := debianWith(&packagemanagertest.Fake{})
		dependencies := dependenciesWith(operatingSystem, &fakeWebServer{})

		var received *system.OperatingSystem
		dependencies.newWebServer = func(detected *system.OperatingSystem) (setup.WebServer, error) {
			received = detected

			return &fakeWebServer{}, nil
		}

		result := executeCommand(dependencies, "install")

		if result.err != nil {
			test.Fatalf("error = %v, want nil", result.err)
		}

		if received != operatingSystem {
			test.Errorf("newWebServer received %v, want %v", received, operatingSystem)
		}
	})

	test.Run("returns web server creation error without installing", func(test *testing.T) {
		webServerError := errors.New("unknown user config directory")
		packageManager := &packagemanagertest.Fake{}
		dependencies := dependenciesWith(debianWith(packageManager), nil)
		dependencies.newWebServer = func(*system.OperatingSystem) (setup.WebServer, error) {
			return nil, webServerError
		}

		result := executeCommand(dependencies, "install")

		if !errors.Is(result.err, webServerError) {
			test.Errorf("error = %v, want %v", result.err, webServerError)
		}

		if result.output != detectingOutput {
			test.Errorf("output = %q, want %q", result.output, detectingOutput)
		}

		if packageManager.Calls != nil {
			test.Errorf("Install calls = %v, want none", packageManager.Calls)
		}
	})

	test.Run("prints error without usage when install fails", func(test *testing.T) {
		packageManager := &packagemanagertest.Fake{InstallError: installError}

		result := executeCommand(dependenciesWith(debianWith(packageManager), &fakeWebServer{}), "install")

		wantErrorOutput := "Error: install required packages: install failed\n"
		if result.errorOutput != wantErrorOutput {
			test.Errorf("error output = %q, want %q", result.errorOutput, wantErrorOutput)
		}
	})

	test.Run("rejects extra arguments without installing", func(test *testing.T) {
		packageManager := &packagemanagertest.Fake{}

		result := executeCommand(dependenciesWith(debianWith(packageManager), &fakeWebServer{}), "install", "foo")

		wantErrorMessage := `unknown command "foo" for "devhosts install"`
		if errorMessage(result.err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(result.err), wantErrorMessage)
		}

		if packageManager.Calls != nil {
			test.Errorf("Install calls = %v, want none", packageManager.Calls)
		}
	})

	test.Run("shows help without detecting operating system", func(test *testing.T) {
		result := executeCommand(unusedDependencies(test), "install", "--help")

		if result.err != nil {
			test.Errorf("error = %v, want nil", result.err)
		}

		if !strings.Contains(result.output, "devhosts install") {
			test.Errorf("output = %q, want help for devhosts install", result.output)
		}
	})
}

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

const dnsMasqOutput = "Setting up DNSMasq...\n" +
	"Setting up DNSMasq: done\n"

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

type fakeDNSMasq struct {
	configureError error
	calls          int
}

func (dnsMasq *fakeDNSMasq) Configure() error {
	dnsMasq.calls++

	return dnsMasq.configureError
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

func fakeServices() setup.Services {
	return setup.Services{
		WebServer: &fakeWebServer{},
		DNSMasq:   &fakeDNSMasq{},
	}
}

func dependenciesWith(operatingSystem *system.OperatingSystem, services setup.Services) commandDependencies {
	return commandDependencies{
		detect: func() (*system.OperatingSystem, error) {
			return operatingSystem, nil
		},
		newServices: func(*system.OperatingSystem) (setup.Services, error) {
			return services, nil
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
		newServices: func(*system.OperatingSystem) (setup.Services, error) {
			test.Error("newServices called, want not called")

			return setup.Services{}, nil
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
	dnsMasqError := errors.New("restart failed")

	testCases := []struct {
		name               string
		family             system.Family
		installed          map[string]bool
		installError       error
		webServerError     error
		dnsMasqError       error
		wantCalls          [][]string
		wantWebServerCalls int
		wantDNSMasqCalls   int
		wantOutput         string
		wantErrorMessage   string
	}{
		{
			name:               "runs every step on debian",
			family:             system.Debian,
			wantCalls:          [][]string{{"dnsmasq", "mkcert"}},
			wantWebServerCalls: 1,
			wantDNSMasqCalls:   1,
			wantOutput:         detectingOutput + packagesOutput + frankenPHPOutput + dnsMasqOutput,
		},
		{
			name:               "runs every step on macos",
			family:             system.Darwin,
			wantCalls:          [][]string{{"dnsmasq", "mkcert"}},
			wantWebServerCalls: 1,
			wantDNSMasqCalls:   1,
			wantOutput:         detectingOutput + packagesOutput + frankenPHPOutput + dnsMasqOutput,
		},
		{
			name:               "skips required packages already installed",
			family:             system.Debian,
			installed:          map[string]bool{"dnsmasq": true, "mkcert": true},
			wantWebServerCalls: 1,
			wantDNSMasqCalls:   1,
			wantOutput:         detectingOutput + packagesOutput + frankenPHPOutput + dnsMasqOutput,
		},
		{
			name:             "returns install error with context without running next steps",
			family:           system.Debian,
			installError:     installError,
			wantCalls:        [][]string{{"dnsmasq", "mkcert"}},
			wantOutput:       detectingOutput + "Installing required packages...\n",
			wantErrorMessage: "install required packages: install failed",
		},
		{
			name:               "returns frankenphp error with context without setting up dnsmasq",
			family:             system.Debian,
			webServerError:     webServerError,
			wantCalls:          [][]string{{"dnsmasq", "mkcert"}},
			wantWebServerCalls: 1,
			wantOutput:         detectingOutput + packagesOutput + "Installing FrankenPHP...\n",
			wantErrorMessage:   "install frankenphp: download failed",
		},
		{
			name:               "returns dnsmasq error with context",
			family:             system.Debian,
			dnsMasqError:       dnsMasqError,
			wantCalls:          [][]string{{"dnsmasq", "mkcert"}},
			wantWebServerCalls: 1,
			wantDNSMasqCalls:   1,
			wantOutput:         detectingOutput + packagesOutput + frankenPHPOutput + "Setting up DNSMasq...\n",
			wantErrorMessage:   "set up dnsmasq: restart failed",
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
			dnsMasq := &fakeDNSMasq{configureError: testCase.dnsMasqError}
			services := setup.Services{WebServer: webServer, DNSMasq: dnsMasq}

			result := executeCommand(dependenciesWith(operatingSystem, services), "install")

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

			if dnsMasq.calls != testCase.wantDNSMasqCalls {
				test.Errorf("dnsmasq Configure calls = %d, want %d", dnsMasq.calls, testCase.wantDNSMasqCalls)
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

	test.Run("creates services for detected operating system", func(test *testing.T) {
		operatingSystem := debianWith(&packagemanagertest.Fake{})
		dependencies := dependenciesWith(operatingSystem, fakeServices())

		var received *system.OperatingSystem
		dependencies.newServices = func(detected *system.OperatingSystem) (setup.Services, error) {
			received = detected

			return fakeServices(), nil
		}

		result := executeCommand(dependencies, "install")

		if result.err != nil {
			test.Fatalf("error = %v, want nil", result.err)
		}

		if received != operatingSystem {
			test.Errorf("newServices received %v, want %v", received, operatingSystem)
		}
	})

	test.Run("returns services creation error without installing", func(test *testing.T) {
		servicesError := errors.New("arch is not supported yet")
		packageManager := &packagemanagertest.Fake{}
		dependencies := dependenciesWith(debianWith(packageManager), setup.Services{})
		dependencies.newServices = func(*system.OperatingSystem) (setup.Services, error) {
			return setup.Services{}, servicesError
		}

		result := executeCommand(dependencies, "install")

		if !errors.Is(result.err, servicesError) {
			test.Errorf("error = %v, want %v", result.err, servicesError)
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

		result := executeCommand(dependenciesWith(debianWith(packageManager), fakeServices()), "install")

		wantErrorOutput := "Error: install required packages: install failed\n"
		if result.errorOutput != wantErrorOutput {
			test.Errorf("error output = %q, want %q", result.errorOutput, wantErrorOutput)
		}
	})

	test.Run("rejects extra arguments without installing", func(test *testing.T) {
		packageManager := &packagemanagertest.Fake{}

		result := executeCommand(dependenciesWith(debianWith(packageManager), fakeServices()), "install", "foo")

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

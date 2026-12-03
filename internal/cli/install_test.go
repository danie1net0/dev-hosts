package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/packagemanager/packagemanagertest"
	"gitlab.com/danie1net0/dev-hosts/internal/setup"
	"gitlab.com/danie1net0/dev-hosts/internal/system"
)

const detectingOutput = "Detecting operating system...\n"

const frankenPHPOutput = "Installing FrankenPHP...\n" +
	"Installing FrankenPHP: done\n"

const dnsMasqOutput = "Setting up DNSMasq...\n" +
	"Setting up DNSMasq: done\n"

const webServerSetupOutput = "Setting up FrankenPHP and certificates...\n" +
	"Setting up FrankenPHP and certificates: done\n"

type commandResult struct {
	output      string
	errorOutput string
	err         error
}

type fakeWebServer struct {
	installError   error
	configureError error
	installCalls   int
	configureCalls int
}

func (webServer *fakeWebServer) Install() error {
	webServer.installCalls++

	return webServer.installError
}

func (webServer *fakeWebServer) Configure() error {
	webServer.configureCalls++

	return webServer.configureError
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
	installError := errors.New("download failed")
	dnsMasqError := errors.New("restart failed")
	configureError := errors.New("trust failed")

	testCases := []struct {
		name                        string
		installError                error
		dnsMasqError                error
		configureError              error
		wantWebServerInstallCalls   int
		wantDNSMasqCalls            int
		wantWebServerConfigureCalls int
		wantOutput                  string
		wantErrorMessage            string
	}{
		{
			name:                        "runs every step",
			wantWebServerInstallCalls:   1,
			wantDNSMasqCalls:            1,
			wantWebServerConfigureCalls: 1,
			wantOutput:                  detectingOutput + frankenPHPOutput + dnsMasqOutput + webServerSetupOutput,
		},
		{
			name:                      "returns frankenphp install error with context without running next steps",
			installError:              installError,
			wantWebServerInstallCalls: 1,
			wantOutput:                detectingOutput + "Installing FrankenPHP...\n",
			wantErrorMessage:          "install frankenphp: download failed",
		},
		{
			name:                      "returns dnsmasq error with context without setting up frankenphp",
			dnsMasqError:              dnsMasqError,
			wantWebServerInstallCalls: 1,
			wantDNSMasqCalls:          1,
			wantOutput:                detectingOutput + frankenPHPOutput + "Setting up DNSMasq...\n",
			wantErrorMessage:          "set up dnsmasq: restart failed",
		},
		{
			name:                        "returns frankenphp setup error with context",
			configureError:              configureError,
			wantWebServerInstallCalls:   1,
			wantDNSMasqCalls:            1,
			wantWebServerConfigureCalls: 1,
			wantOutput:                  detectingOutput + frankenPHPOutput + dnsMasqOutput + "Setting up FrankenPHP and certificates...\n",
			wantErrorMessage:            "set up frankenphp and certificates: trust failed",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			webServer := &fakeWebServer{installError: testCase.installError, configureError: testCase.configureError}
			dnsMasq := &fakeDNSMasq{configureError: testCase.dnsMasqError}
			services := setup.Services{WebServer: webServer, DNSMasq: dnsMasq}

			result := executeCommand(dependenciesWith(debianWith(&packagemanagertest.Fake{}), services), "install")

			if errorMessage(result.err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(result.err), testCase.wantErrorMessage)
			}

			if result.output != testCase.wantOutput {
				test.Errorf("output = %q, want %q", result.output, testCase.wantOutput)
			}

			if webServer.installCalls != testCase.wantWebServerInstallCalls {
				test.Errorf("web server Install calls = %d, want %d", webServer.installCalls, testCase.wantWebServerInstallCalls)
			}

			if dnsMasq.calls != testCase.wantDNSMasqCalls {
				test.Errorf("dnsmasq Configure calls = %d, want %d", dnsMasq.calls, testCase.wantDNSMasqCalls)
			}

			if webServer.configureCalls != testCase.wantWebServerConfigureCalls {
				test.Errorf("web server Configure calls = %d, want %d", webServer.configureCalls, testCase.wantWebServerConfigureCalls)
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
		dependencies := dependenciesWith(debianWith(&packagemanagertest.Fake{}), setup.Services{})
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
	})

	test.Run("prints error without usage when install fails", func(test *testing.T) {
		services := setup.Services{WebServer: &fakeWebServer{installError: installError}, DNSMasq: &fakeDNSMasq{}}

		result := executeCommand(dependenciesWith(debianWith(&packagemanagertest.Fake{}), services), "install")

		wantErrorOutput := "Error: install frankenphp: download failed\n"
		if result.errorOutput != wantErrorOutput {
			test.Errorf("error output = %q, want %q", result.errorOutput, wantErrorOutput)
		}
	})

	test.Run("rejects extra arguments without installing", func(test *testing.T) {
		webServer := &fakeWebServer{}
		services := setup.Services{WebServer: webServer, DNSMasq: &fakeDNSMasq{}}

		result := executeCommand(dependenciesWith(debianWith(&packagemanagertest.Fake{}), services), "install", "foo")

		wantErrorMessage := `unknown command "foo" for "devhosts install"`
		if errorMessage(result.err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(result.err), wantErrorMessage)
		}

		if webServer.installCalls != 0 {
			test.Errorf("web server Install calls = %d, want 0", webServer.installCalls)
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

package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/system"
	"gitlab.com/danie1net0/dev-hosts/internal/setup"
)

const detectingOutput = "Detecting operating system...\n"

const frankenPHPOutput = "Installing FrankenPHP...\n" +
	"Installing FrankenPHP: done\n"

const composerOutput = "Installing Composer...\n" +
	"Installing Composer: done\n"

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
	reloadError    error
	installCalls   int
	configureCalls int
	reloadCalls    int
}

func (webServer *fakeWebServer) Install() error {
	webServer.installCalls++

	return webServer.installError
}

func (webServer *fakeWebServer) Configure() error {
	webServer.configureCalls++

	return webServer.configureError
}

func (webServer *fakeWebServer) Reload() error {
	webServer.reloadCalls++

	return webServer.reloadError
}

type fakeDNSMasq struct {
	configureError error
	calls          int
}

func (dnsMasq *fakeDNSMasq) Configure() error {
	dnsMasq.calls++

	return dnsMasq.configureError
}

type fakeComposer struct {
	installError error
	outsidePath  bool
	calls        int
}

func (*fakeComposer) BinaryDirectory() string {
	return "/home/me/.local/bin"
}

func (composer *fakeComposer) IsInPath() bool {
	return !composer.outsidePath
}

func (composer *fakeComposer) Install() error {
	composer.calls++

	return composer.installError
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
		Composer:  &fakeComposer{},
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

func debianOperatingSystem() *system.OperatingSystem {
	return system.NewOperatingSystem(system.Debian)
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
	composerError := errors.New("checksum mismatch")
	dnsMasqError := errors.New("restart failed")
	configureError := errors.New("trust failed")

	testCases := []struct {
		name                        string
		installError                error
		composerError               error
		dnsMasqError                error
		configureError              error
		wantWebServerInstallCalls   int
		wantComposerCalls           int
		wantDNSMasqCalls            int
		wantWebServerConfigureCalls int
		wantOutput                  string
		wantErrorMessage            string
	}{
		{
			name:                        "runs every step",
			wantWebServerInstallCalls:   1,
			wantComposerCalls:           1,
			wantDNSMasqCalls:            1,
			wantWebServerConfigureCalls: 1,
			wantOutput:                  detectingOutput + frankenPHPOutput + composerOutput + dnsMasqOutput + webServerSetupOutput,
		},
		{
			name:                      "returns frankenphp install error with context without running next steps",
			installError:              installError,
			wantWebServerInstallCalls: 1,
			wantOutput:                detectingOutput + "Installing FrankenPHP...\n",
			wantErrorMessage:          "install frankenphp: download failed",
		},
		{
			name:                      "returns composer error with context without setting up dnsmasq",
			composerError:             composerError,
			wantWebServerInstallCalls: 1,
			wantComposerCalls:         1,
			wantOutput:                detectingOutput + frankenPHPOutput + "Installing Composer...\n",
			wantErrorMessage:          "install composer: checksum mismatch",
		},
		{
			name:                      "returns dnsmasq error with context without setting up frankenphp",
			dnsMasqError:              dnsMasqError,
			wantWebServerInstallCalls: 1,
			wantComposerCalls:         1,
			wantDNSMasqCalls:          1,
			wantOutput:                detectingOutput + frankenPHPOutput + composerOutput + "Setting up DNSMasq...\n",
			wantErrorMessage:          "set up dnsmasq: restart failed",
		},
		{
			name:                        "returns frankenphp setup error with context",
			configureError:              configureError,
			wantWebServerInstallCalls:   1,
			wantComposerCalls:           1,
			wantDNSMasqCalls:            1,
			wantWebServerConfigureCalls: 1,
			wantOutput:                  detectingOutput + frankenPHPOutput + composerOutput + dnsMasqOutput + "Setting up FrankenPHP and certificates...\n",
			wantErrorMessage:            "set up frankenphp and certificates: trust failed",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			webServer := &fakeWebServer{installError: testCase.installError, configureError: testCase.configureError}
			composer := &fakeComposer{installError: testCase.composerError}
			dnsMasq := &fakeDNSMasq{configureError: testCase.dnsMasqError}
			services := setup.Services{WebServer: webServer, DNSMasq: dnsMasq, Composer: composer}

			result := executeCommand(dependenciesWith(debianOperatingSystem(), services), "install")

			if errorMessage(result.err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(result.err), testCase.wantErrorMessage)
			}

			if result.output != testCase.wantOutput {
				test.Errorf("output = %q, want %q", result.output, testCase.wantOutput)
			}

			if webServer.installCalls != testCase.wantWebServerInstallCalls {
				test.Errorf("web server Install calls = %d, want %d", webServer.installCalls, testCase.wantWebServerInstallCalls)
			}

			if composer.calls != testCase.wantComposerCalls {
				test.Errorf("composer Install calls = %d, want %d", composer.calls, testCase.wantComposerCalls)
			}

			if dnsMasq.calls != testCase.wantDNSMasqCalls {
				test.Errorf("dnsmasq Configure calls = %d, want %d", dnsMasq.calls, testCase.wantDNSMasqCalls)
			}

			if webServer.configureCalls != testCase.wantWebServerConfigureCalls {
				test.Errorf("web server Configure calls = %d, want %d", webServer.configureCalls, testCase.wantWebServerConfigureCalls)
			}
		})
	}

	test.Run("warns at the end when composer directory is not in path", func(test *testing.T) {
		services := setup.Services{WebServer: &fakeWebServer{}, DNSMasq: &fakeDNSMasq{}, Composer: &fakeComposer{outsidePath: true}}

		result := executeCommand(dependenciesWith(debianOperatingSystem(), services), "install")

		if result.err != nil {
			test.Fatalf("error = %v, want nil", result.err)
		}

		wantOutput := detectingOutput + frankenPHPOutput + composerOutput + dnsMasqOutput + webServerSetupOutput +
			"Warning: /home/me/.local/bin is not in your PATH, add it to use composer: export PATH=\"/home/me/.local/bin:$PATH\"\n"
		if result.output != wantOutput {
			test.Errorf("output = %q, want %q", result.output, wantOutput)
		}
	})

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
		operatingSystem := debianOperatingSystem()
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
		dependencies := dependenciesWith(debianOperatingSystem(), setup.Services{})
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

	test.Run("leaves error printing to caller", func(test *testing.T) {
		services := setup.Services{WebServer: &fakeWebServer{installError: installError}, DNSMasq: &fakeDNSMasq{}, Composer: &fakeComposer{}}

		result := executeCommand(dependenciesWith(debianOperatingSystem(), services), "install")

		if !errors.Is(result.err, installError) {
			test.Errorf("error = %v, want %v", result.err, installError)
		}

		if result.errorOutput != "" {
			test.Errorf("error output = %q, want empty", result.errorOutput)
		}
	})

	test.Run("rejects extra arguments without installing", func(test *testing.T) {
		webServer := &fakeWebServer{}
		services := setup.Services{WebServer: webServer, DNSMasq: &fakeDNSMasq{}, Composer: &fakeComposer{}}

		result := executeCommand(dependenciesWith(debianOperatingSystem(), services), "install", "foo")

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

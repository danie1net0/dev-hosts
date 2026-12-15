package cli

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command/commandtest"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/system"
	"gitlab.com/danie1net0/dev-hosts/internal/setup"
	"gitlab.com/danie1net0/dev-hosts/internal/tool/dnsmasq"
	"gitlab.com/danie1net0/dev-hosts/internal/tool/frankenphp"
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

type fakeApplicationInstallerProvider struct {
	services      setup.Services
	servicesError error
	calls         int
}

func (provider *fakeApplicationInstallerProvider) Services() (setup.Services, error) {
	provider.calls++

	return provider.services, provider.servicesError
}

func executeInstall(provider applicationInstallerProvider, arguments ...string) commandResult {
	return executeCommand(newInstallCommand(provider), append([]string{"install"}, arguments...)...)
}

func installProvider(services setup.Services) *fakeApplicationInstallerProvider {
	return &fakeApplicationInstallerProvider{services: services}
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

			result := executeInstall(installProvider(services))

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

		result := executeInstall(installProvider(services))

		if result.err != nil {
			test.Fatalf("error = %v, want nil", result.err)
		}

		wantOutput := detectingOutput + frankenPHPOutput + composerOutput + dnsMasqOutput + webServerSetupOutput +
			"Warning: /home/me/.local/bin is not in your PATH, add it to use composer: export PATH=\"/home/me/.local/bin:$PATH\"\n"
		if result.output != wantOutput {
			test.Errorf("output = %q, want %q", result.output, wantOutput)
		}
	})

	test.Run("returns provider error without installing", func(test *testing.T) {
		providerError := errors.New("windows is not supported yet")
		provider := &fakeApplicationInstallerProvider{servicesError: providerError}

		result := executeInstall(provider)

		if !errors.Is(result.err, providerError) {
			test.Errorf("error = %v, want %v", result.err, providerError)
		}

		if result.output != detectingOutput {
			test.Errorf("output = %q, want %q", result.output, detectingOutput)
		}

		if provider.calls != 1 {
			test.Errorf("Services calls = %d, want 1", provider.calls)
		}
	})

	test.Run("leaves error printing to caller", func(test *testing.T) {
		services := setup.Services{WebServer: &fakeWebServer{installError: installError}, DNSMasq: &fakeDNSMasq{}, Composer: &fakeComposer{}}

		result := executeInstall(installProvider(services))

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

		result := executeInstall(installProvider(services), "foo")

		wantErrorMessage := `unknown command "foo" for "devhosts install"`
		if errorMessage(result.err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(result.err), wantErrorMessage)
		}

		if webServer.installCalls != 0 {
			test.Errorf("web server Install calls = %d, want 0", webServer.installCalls)
		}
	})

	test.Run("shows help without detecting operating system", func(test *testing.T) {
		provider := &fakeApplicationInstallerProvider{}

		result := executeInstall(provider, "--help")

		if provider.calls != 0 {
			test.Errorf("Services calls = %d, want 0", provider.calls)
		}

		if result.err != nil {
			test.Errorf("error = %v, want nil", result.err)
		}

		if !strings.Contains(result.output, "devhosts install") {
			test.Errorf("output = %q, want help for devhosts install", result.output)
		}
	})
}

func TestDefaultApplicationInstallerProvider(test *testing.T) {
	test.Run("is built from environment", func(test *testing.T) {
		want := defaultApplicationInstallerProvider{httpClient: testClient, paths: testPaths}

		if got := newApplicationInstallerProvider(testEnvironment); got != want {
			test.Errorf("provider = %+v, want %+v", got, want)
		}
	})

	test.Run("builds services for detected operating system", func(test *testing.T) {
		commandtest.InstallFakeCommandWithOutput(test, "brew", "/opt/homebrew\n", 0)
		operatingSystem := detectedOperatingSystem(test)
		provider := defaultApplicationInstallerProvider{httpClient: testClient, paths: testPaths}

		services, err := provider.Services()

		wantWebServer, wantWebServerError := frankenphp.New(operatingSystem, testClient, testPaths.sitesDirectory)
		wantDNSMasq, wantDNSMasqError := dnsmasq.New(operatingSystem, testClient)
		if wantError := errors.Join(wantWebServerError, wantDNSMasqError); wantError != nil {
			test.Skipf("host operating system %s is not supported: %v", operatingSystem.Family, wantError)
		}

		if err != nil {
			test.Fatalf("error = %v, want nil", err)
		}

		if reflect.TypeOf(services.WebServer) != reflect.TypeOf(wantWebServer) {
			test.Errorf("web server = %T, want %T", services.WebServer, wantWebServer)
		}

		if reflect.TypeOf(services.DNSMasq) != reflect.TypeOf(wantDNSMasq) {
			test.Errorf("dnsmasq = %T, want %T", services.DNSMasq, wantDNSMasq)
		}

		if want := filepath.Join(testPaths.homeDirectory, ".local", "bin"); services.Composer.BinaryDirectory() != want {
			test.Errorf("composer binary directory = %q, want %q", services.Composer.BinaryDirectory(), want)
		}
	})

	test.Run("returns factory error without services", func(test *testing.T) {
		if detectedOperatingSystem(test).Family != system.Darwin {
			test.Skip("brew prefix is only read on darwin")
		}

		commandtest.InstallFakeCommand(test, "brew", 1)
		provider := defaultApplicationInstallerProvider{httpClient: testClient, paths: testPaths}

		services, err := provider.Services()

		if services != (setup.Services{}) {
			test.Errorf("services = %+v, want empty", services)
		}

		if wantErrorMessage := "get brew prefix: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})
}

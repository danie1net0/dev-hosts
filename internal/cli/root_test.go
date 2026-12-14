package cli

import (
	"bytes"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command/commandtest"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/httpclient"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/system"
	"gitlab.com/danie1net0/dev-hosts/internal/setup"
	"gitlab.com/danie1net0/dev-hosts/internal/tool/composer"
	"gitlab.com/danie1net0/dev-hosts/internal/tool/dnsmasq"
	"gitlab.com/danie1net0/dev-hosts/internal/tool/frankenphp"
)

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

	command := newRootCommand(dependencies, testEnvironment)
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
	return system.NewOperatingSystem(system.Debian, nil)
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

func TestRootCommand(test *testing.T) {
	test.Run("shows help without detecting operating system", func(test *testing.T) {
		result := executeCommand(unusedDependencies(test))

		if result.err != nil {
			test.Errorf("error = %v, want nil", result.err)
		}

		if !strings.Contains(result.output, "devhosts publishes the apps") {
			test.Errorf("output = %q, want root help", result.output)
		}

		if !strings.Contains(result.output, "install") {
			test.Errorf("output = %q, want install command listed", result.output)
		}
	})

	test.Run("returns error for unknown command", func(test *testing.T) {
		result := executeCommand(unusedDependencies(test), "publish")

		wantErrorMessage := `unknown command "publish" for "devhosts"`
		if errorMessage(result.err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(result.err), wantErrorMessage)
		}
	})
}

func bufferedConsole() (*console, *bytes.Buffer, *bytes.Buffer) {
	output := &bytes.Buffer{}
	errorOutput := &bytes.Buffer{}

	return newConsole(output, errorOutput), output, errorOutput
}

func TestRun(test *testing.T) {
	test.Run("returns zero and uses given dependencies when command succeeds", func(test *testing.T) {
		webServer := &fakeWebServer{}
		dnsMasq := &fakeDNSMasq{}
		operatingSystem := system.NewOperatingSystem(system.Darwin, nil)
		services := setup.Services{WebServer: webServer, DNSMasq: dnsMasq, Composer: &fakeComposer{}}

		console, output, errorOutput := bufferedConsole()

		exitCode := run(dependenciesWith(operatingSystem, services), testEnvironment, []string{"install"}, console)

		if exitCode != 0 {
			test.Errorf("exit code = %d, want 0", exitCode)
		}

		if !strings.HasPrefix(output.String(), "Detecting operating system...\n") {
			test.Errorf("output = %q, want command output in console output", output.String())
		}

		if errorOutput.Len() != 0 {
			test.Errorf("error output = %q, want empty", errorOutput.String())
		}

		if webServer.installCalls != 1 {
			test.Errorf("web server Install calls = %d, want 1", webServer.installCalls)
		}

		if dnsMasq.calls != 1 {
			test.Errorf("dnsmasq Configure calls = %d, want 1", dnsMasq.calls)
		}

		if webServer.configureCalls != 1 {
			test.Errorf("web server Configure calls = %d, want 1", webServer.configureCalls)
		}
	})

	test.Run("returns one when command fails", func(test *testing.T) {
		dependencies := unusedDependencies(test)
		dependencies.detect = func() (*system.OperatingSystem, error) {
			return nil, errors.New("windows is not supported yet")
		}

		console, _, errorOutput := bufferedConsole()

		exitCode := run(dependencies, testEnvironment, []string{"install"}, console)

		if exitCode != 1 {
			test.Errorf("exit code = %d, want 1", exitCode)
		}

		if want := "Error: windows is not supported yet\n"; errorOutput.String() != want {
			test.Errorf("error output = %q, want %q", errorOutput.String(), want)
		}
	})

	test.Run("prints error once without usage when install fails", func(test *testing.T) {
		services := setup.Services{WebServer: &fakeWebServer{installError: errors.New("download failed")}, DNSMasq: &fakeDNSMasq{}, Composer: &fakeComposer{}}
		console, _, errorOutput := bufferedConsole()

		run(dependenciesWith(debianOperatingSystem(), services), testEnvironment, []string{"install"}, console)

		if want := "Error: install frankenphp: download failed\n"; errorOutput.String() != want {
			test.Errorf("error output = %q, want %q", errorOutput.String(), want)
		}
	})

	test.Run("returns one and prints error for unknown command", func(test *testing.T) {
		console, output, errorOutput := bufferedConsole()

		exitCode := run(unusedDependencies(test), testEnvironment, []string{"publish"}, console)

		if exitCode != 1 {
			test.Errorf("exit code = %d, want 1", exitCode)
		}

		if want := "Error: unknown command \"publish\" for \"devhosts\"\n"; errorOutput.String() != want {
			test.Errorf("error output = %q, want %q", errorOutput.String(), want)
		}

		if output.Len() != 0 {
			test.Errorf("output = %q, want empty", output.String())
		}
	})

	test.Run("writes help to console output", func(test *testing.T) {
		console, output, _ := bufferedConsole()

		run(unusedDependencies(test), testEnvironment, []string{"--help"}, console)

		if !strings.Contains(output.String(), "devhosts publishes the apps") {
			test.Errorf("output = %q, want root help", output.String())
		}
	})
}

func TestBuildPaths(test *testing.T) {
	test.Run("keeps sites inside devhosts config directory in home", func(test *testing.T) {
		homePath := test.TempDir()
		test.Setenv("HOME", homePath)

		paths, err := buildPaths()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if want := filepath.Join(homePath, ".config", "devhosts", "sites"); paths.sitesDirectory != want {
			test.Errorf("sites directory = %q, want %q", paths.sitesDirectory, want)
		}

		if paths.homeDirectory != homePath {
			test.Errorf("home directory = %q, want %q", paths.homeDirectory, homePath)
		}
	})

	test.Run("returns home directory error with context", func(test *testing.T) {
		test.Setenv("HOME", "")

		_, err := buildPaths()

		if wantErrorMessage := "get user home directory: $HOME is not defined"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})
}

var (
	testPaths       = globalPaths{homeDirectory: "/home/me", sitesDirectory: "/home/me/.config/devhosts/sites"}
	testClient      = httpclient.New(time.Second)
	testEnvironment = environment{paths: testPaths, httpClient: testClient}
)

func TestBuildDependencies(test *testing.T) {
	test.Run("keeps given paths", func(test *testing.T) {
		if got := buildDependencies(testEnvironment).paths; got != testPaths {
			test.Errorf("paths = %+v, want %+v", got, testPaths)
		}
	})

	test.Run("detects operating system with system detect", func(test *testing.T) {
		dependencies := buildDependencies(testEnvironment)

		got := reflect.ValueOf(dependencies.detect).Pointer()
		want := reflect.ValueOf(system.Detect).Pointer()
		if got != want {
			test.Error("detect is not system.Detect")
		}
	})

	test.Run("creates darwin services on macos", func(test *testing.T) {
		commandtest.InstallFakeCommandWithOutput(test, "brew", "/opt/homebrew\n", 0)
		operatingSystem := system.NewOperatingSystem(system.Darwin, nil)

		services, err := buildDependencies(testEnvironment).newServices(operatingSystem)

		if err != nil {
			test.Fatalf("error = %v, want nil", err)
		}

		_, isFrankenPHPDarwin := services.WebServer.(*frankenphp.Darwin)
		if !isFrankenPHPDarwin {
			test.Errorf("web server = %T, want *frankenphp.Darwin", services.WebServer)
		}

		_, isDNSMasqDarwin := services.DNSMasq.(*dnsmasq.Darwin)
		if !isDNSMasqDarwin {
			test.Errorf("dnsmasq = %T, want *dnsmasq.Darwin", services.DNSMasq)
		}

		_, isComposer := services.Composer.(*composer.Composer)
		if !isComposer {
			test.Errorf("composer = %T, want *composer.Composer", services.Composer)
		}
	})

	test.Run("returns brew prefix error without services on macos", func(test *testing.T) {
		commandtest.InstallFakeCommand(test, "brew", 1)
		operatingSystem := system.NewOperatingSystem(system.Darwin, nil)

		services, err := buildDependencies(testEnvironment).newServices(operatingSystem)

		if services != (setup.Services{}) {
			test.Errorf("services = %+v, want empty", services)
		}

		if wantErrorMessage := "get brew prefix: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})

	test.Run("creates debian services on debian", func(test *testing.T) {
		operatingSystem := system.NewOperatingSystem(system.Debian, nil)

		services, err := buildDependencies(testEnvironment).newServices(operatingSystem)

		if err != nil {
			test.Fatalf("error = %v, want nil", err)
		}

		_, isFrankenPHPDebian := services.WebServer.(*frankenphp.Debian)
		if !isFrankenPHPDebian {
			test.Errorf("web server = %T, want *frankenphp.Debian", services.WebServer)
		}

		_, isDNSMasqDebian := services.DNSMasq.(*dnsmasq.Debian)
		if !isDNSMasqDebian {
			test.Errorf("dnsmasq = %T, want *dnsmasq.Debian", services.DNSMasq)
		}

		_, isComposer := services.Composer.(*composer.Composer)
		if !isComposer {
			test.Errorf("composer = %T, want *composer.Composer", services.Composer)
		}
	})

	unsupportedFamilies := []system.Family{system.Arch, system.Fedora}
	for _, family := range unsupportedFamilies {
		test.Run("returns error for unsupported "+string(family), func(test *testing.T) {
			operatingSystem := system.NewOperatingSystem(family, nil)

			services, err := buildDependencies(testEnvironment).newServices(operatingSystem)

			if services != (setup.Services{}) {
				test.Errorf("services = %+v, want empty", services)
			}

			wantErrorMessage := "services are not supported on " + string(family)
			if errorMessage(err) != wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
			}
		})
	}
}

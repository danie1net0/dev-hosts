package cli

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/httpclient"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/system"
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

func executeCommand(subcommand *cobra.Command, arguments ...string) commandResult {
	rootCommand := &cobra.Command{Use: "devhosts", SilenceUsage: true, SilenceErrors: true}
	rootCommand.AddCommand(subcommand)

	return executeRoot(rootCommand, arguments...)
}

func executeRootCommand(arguments ...string) commandResult {
	return executeRoot(newRootCommand(testEnvironment), arguments...)
}

func executeRoot(rootCommand *cobra.Command, arguments ...string) commandResult {
	var output bytes.Buffer
	var errorOutput bytes.Buffer

	rootCommand.SetOut(&output)
	rootCommand.SetErr(&errorOutput)
	rootCommand.SetArgs(arguments)

	err := rootCommand.Execute()

	return commandResult{
		output:      output.String(),
		errorOutput: errorOutput.String(),
		err:         err,
	}
}

func detectedOperatingSystem(test *testing.T) *system.OperatingSystem {
	test.Helper()

	operatingSystem, err := system.Detect()
	if err != nil {
		test.Fatalf("detect operating system: %v", err)
	}

	return operatingSystem
}

func errorMessage(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}

func TestRootCommand(test *testing.T) {
	test.Run("shows help without detecting operating system", func(test *testing.T) {
		result := executeRootCommand()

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
		result := executeRootCommand("publish")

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
	test.Run("returns zero and writes help to console output", func(test *testing.T) {
		console, output, errorOutput := bufferedConsole()

		exitCode := run(testEnvironment, []string{"--help"}, console)

		if exitCode != 0 {
			test.Errorf("exit code = %d, want 0", exitCode)
		}

		if !strings.Contains(output.String(), "devhosts publishes the apps") {
			test.Errorf("output = %q, want root help", output.String())
		}

		if errorOutput.Len() != 0 {
			test.Errorf("error output = %q, want empty", errorOutput.String())
		}
	})

	test.Run("returns one and prints error once without usage when command fails", func(test *testing.T) {
		console, output, errorOutput := bufferedConsole()

		exitCode := run(testEnvironment, []string{"services", "install", "postgres"}, console)

		if exitCode != 1 {
			test.Errorf("exit code = %d, want 1", exitCode)
		}

		if want := "Error: invalid argument \"postgres\" for \"devhosts services install\"\n"; errorOutput.String() != want {
			test.Errorf("error output = %q, want %q", errorOutput.String(), want)
		}

		if output.Len() != 0 {
			test.Errorf("output = %q, want empty", output.String())
		}
	})

	test.Run("returns one and prints error for unknown command", func(test *testing.T) {
		console, output, errorOutput := bufferedConsole()

		exitCode := run(testEnvironment, []string{"publish"}, console)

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

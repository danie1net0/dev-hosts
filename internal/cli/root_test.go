package cli

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/frankenphp"
	"gitlab.com/danie1net0/dev-hosts/internal/packagemanager/packagemanagertest"
	"gitlab.com/danie1net0/dev-hosts/internal/system"
)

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

func TestRun(test *testing.T) {
	test.Run("returns zero and uses given dependencies when command succeeds", func(test *testing.T) {
		packageManager := &packagemanagertest.Fake{}
		webServer := &fakeWebServer{}
		operatingSystem := system.NewOperatingSystem(system.Darwin, packageManager)

		exitCode := run(dependenciesWith(operatingSystem, webServer), []string{"install"})

		if exitCode != 0 {
			test.Errorf("exit code = %d, want 0", exitCode)
		}

		wantCalls := [][]string{{"dnsmasq", "mkcert"}}
		if !reflect.DeepEqual(packageManager.Calls, wantCalls) {
			test.Errorf("Install calls = %v, want %v", packageManager.Calls, wantCalls)
		}

		if webServer.calls != 1 {
			test.Errorf("web server Install calls = %d, want 1", webServer.calls)
		}
	})

	test.Run("returns one when command fails", func(test *testing.T) {
		dependencies := unusedDependencies(test)
		dependencies.detect = func() (*system.OperatingSystem, error) {
			return nil, errors.New("windows is not supported yet")
		}

		exitCode := run(dependencies, []string{"install"})

		if exitCode != 1 {
			test.Errorf("exit code = %d, want 1", exitCode)
		}
	})

	test.Run("returns one for unknown command", func(test *testing.T) {
		exitCode := run(unusedDependencies(test), []string{"publish"})

		if exitCode != 1 {
			test.Errorf("exit code = %d, want 1", exitCode)
		}
	})
}

func TestBuildDependencies(test *testing.T) {
	test.Run("detects operating system with system detect", func(test *testing.T) {
		dependencies := buildDependencies()

		got := reflect.ValueOf(dependencies.detect).Pointer()
		want := reflect.ValueOf(system.Detect).Pointer()
		if got != want {
			test.Error("detect is not system.Detect")
		}
	})

	test.Run("creates frankenphp formula as web server on macos", func(test *testing.T) {
		operatingSystem := system.NewOperatingSystem(system.Darwin, &packagemanagertest.Fake{})

		webServer, err := buildDependencies().newWebServer(operatingSystem)

		if err != nil {
			test.Fatalf("error = %v, want nil", err)
		}

		_, isFormula := webServer.(*frankenphp.Formula)
		if !isFormula {
			test.Errorf("web server = %T, want *frankenphp.Formula", webServer)
		}
	})

	test.Run("creates frankenphp package as web server on debian", func(test *testing.T) {
		operatingSystem := system.NewOperatingSystem(system.Debian, &packagemanagertest.Fake{})

		webServer, err := buildDependencies().newWebServer(operatingSystem)

		if err != nil {
			test.Fatalf("error = %v, want nil", err)
		}

		_, isPackage := webServer.(*frankenphp.Package)
		if !isPackage {
			test.Errorf("web server = %T, want *frankenphp.Package", webServer)
		}
	})

	unsupportedFamilies := []system.Family{system.Arch, system.Fedora}
	for _, family := range unsupportedFamilies {
		test.Run("returns error for unsupported "+string(family), func(test *testing.T) {
			operatingSystem := system.NewOperatingSystem(family, &packagemanagertest.Fake{})

			webServer, err := buildDependencies().newWebServer(operatingSystem)

			if webServer != nil {
				test.Errorf("web server = %T, want nil", webServer)
			}

			wantErrorMessage := "frankenphp is not supported on " + string(family)
			if errorMessage(err) != wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
			}
		})
	}
}

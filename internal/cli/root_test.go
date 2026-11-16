package cli

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/packagemanager/packagemanagertest"
	"gitlab.com/danie1net0/dev-hosts/internal/system"
)

func TestRootCommand(test *testing.T) {
	test.Run("shows help without detecting operating system", func(test *testing.T) {
		detect := func() (*system.OperatingSystem, error) {
			test.Error("detect called, want not called")

			return nil, nil
		}

		result := executeCommand(detect)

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
		detect := func() (*system.OperatingSystem, error) {
			test.Error("detect called, want not called")

			return nil, nil
		}

		result := executeCommand(detect, "publish")

		wantErrorMessage := `unknown command "publish" for "devhosts"`
		if errorMessage(result.err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(result.err), wantErrorMessage)
		}
	})
}

func TestRun(test *testing.T) {
	test.Run("returns zero and uses given detect when command succeeds", func(test *testing.T) {
		packageManager := &packagemanagertest.Fake{}

		exitCode := run(detectWith(packageManager), []string{"install"})

		if exitCode != 0 {
			test.Errorf("exit code = %d, want 0", exitCode)
		}

		wantCalls := [][]string{{"dnsmasq", "mkcert"}}
		if !reflect.DeepEqual(packageManager.Calls, wantCalls) {
			test.Errorf("Install calls = %v, want %v", packageManager.Calls, wantCalls)
		}
	})

	test.Run("returns one when command fails", func(test *testing.T) {
		detect := func() (*system.OperatingSystem, error) {
			return nil, errors.New("windows is not supported yet")
		}

		exitCode := run(detect, []string{"install"})

		if exitCode != 1 {
			test.Errorf("exit code = %d, want 1", exitCode)
		}
	})

	test.Run("returns one for unknown command", func(test *testing.T) {
		detect := func() (*system.OperatingSystem, error) {
			test.Error("detect called, want not called")

			return nil, nil
		}

		exitCode := run(detect, []string{"publish"})

		if exitCode != 1 {
			test.Errorf("exit code = %d, want 1", exitCode)
		}
	})
}

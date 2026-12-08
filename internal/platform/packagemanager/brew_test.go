package packagemanager

import (
	"errors"
	"os/exec"
	"reflect"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command/commandtest"
)

func TestBrewName(test *testing.T) {
	if got := NewBrew().Name(); got != "brew" {
		test.Errorf("Name() = %q, want %q", got, "brew")
	}
}

func TestBrewInstall(test *testing.T) {
	test.Run("runs brew install with every package", func(test *testing.T) {
		logPath := commandtest.InstallFakeCommand(test, "brew", 0)

		if err := NewBrew().Install("caddy", "mkcert"); err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, logPath), []string{"install caddy mkcert"}; !reflect.DeepEqual(got, want) {
			test.Errorf("brew calls = %v, want %v", got, want)
		}
	})

	test.Run("returns exit error when brew fails", func(test *testing.T) {
		commandtest.InstallFakeCommand(test, "brew", 1)

		var exitError *exec.ExitError
		if err := NewBrew().Install("caddy"); !errors.As(err, &exitError) {
			test.Errorf("error = %v, want *exec.ExitError", err)
		}
	})

	test.Run("returns not found error when brew is missing", func(test *testing.T) {
		test.Setenv("PATH", test.TempDir())

		if err := NewBrew().Install("caddy"); !errors.Is(err, exec.ErrNotFound) {
			test.Errorf("error = %v, want %v", err, exec.ErrNotFound)
		}
	})
}

func TestBrewInstallWithoutLink(test *testing.T) {
	test.Run("runs brew install with skip link and every package", func(test *testing.T) {
		logPath := commandtest.InstallFakeCommand(test, "brew", 0)

		if err := NewBrew().InstallWithoutLink("php-zts", "caddy"); err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, logPath), []string{"install --skip-link php-zts caddy"}; !reflect.DeepEqual(got, want) {
			test.Errorf("brew calls = %v, want %v", got, want)
		}
	})

	test.Run("returns exit error when brew fails", func(test *testing.T) {
		commandtest.InstallFakeCommand(test, "brew", 1)

		var exitError *exec.ExitError
		if err := NewBrew().InstallWithoutLink("php-zts"); !errors.As(err, &exitError) {
			test.Errorf("error = %v, want *exec.ExitError", err)
		}
	})

	test.Run("returns not found error when brew is missing", func(test *testing.T) {
		test.Setenv("PATH", test.TempDir())

		if err := NewBrew().InstallWithoutLink("php-zts"); !errors.Is(err, exec.ErrNotFound) {
			test.Errorf("error = %v, want %v", err, exec.ErrNotFound)
		}
	})
}

func TestBrewLink(test *testing.T) {
	test.Run("runs brew link with formula", func(test *testing.T) {
		logPath := commandtest.InstallFakeCommand(test, "brew", 0)

		if err := NewBrew().Link("shivammathur/php/php-zts"); err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, logPath), []string{"link shivammathur/php/php-zts"}; !reflect.DeepEqual(got, want) {
			test.Errorf("brew calls = %v, want %v", got, want)
		}
	})

	test.Run("returns exit error when brew fails", func(test *testing.T) {
		commandtest.InstallFakeCommand(test, "brew", 1)

		var exitError *exec.ExitError
		if err := NewBrew().Link("shivammathur/php/php-zts"); !errors.As(err, &exitError) {
			test.Errorf("error = %v, want *exec.ExitError", err)
		}
	})

	test.Run("returns not found error when brew is missing", func(test *testing.T) {
		test.Setenv("PATH", test.TempDir())

		if err := NewBrew().Link("shivammathur/php/php-zts"); !errors.Is(err, exec.ErrNotFound) {
			test.Errorf("error = %v, want %v", err, exec.ErrNotFound)
		}
	})
}

func TestBrewTrust(test *testing.T) {
	test.Run("runs brew trust with every formula", func(test *testing.T) {
		logPath := commandtest.InstallFakeCommand(test, "brew", 0)

		if err := NewBrew().Trust("vendor/tap/first", "vendor/tap/second"); err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, logPath), []string{"trust --formula vendor/tap/first vendor/tap/second"}; !reflect.DeepEqual(got, want) {
			test.Errorf("brew calls = %v, want %v", got, want)
		}
	})

	test.Run("returns exit error when brew fails", func(test *testing.T) {
		commandtest.InstallFakeCommand(test, "brew", 1)

		var exitError *exec.ExitError
		if err := NewBrew().Trust("vendor/tap/first"); !errors.As(err, &exitError) {
			test.Errorf("error = %v, want *exec.ExitError", err)
		}
	})

	test.Run("returns not found error when brew is missing", func(test *testing.T) {
		test.Setenv("PATH", test.TempDir())

		if err := NewBrew().Trust("vendor/tap/first"); !errors.Is(err, exec.ErrNotFound) {
			test.Errorf("error = %v, want %v", err, exec.ErrNotFound)
		}
	})
}

func TestBrewIsInstalled(test *testing.T) {
	testCases := []struct {
		name     string
		exitCode int
		want     bool
	}{
		{name: "returns true when brew list succeeds", exitCode: 0, want: true},
		{name: "returns false when brew list fails", exitCode: 1, want: false},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			logPath := commandtest.InstallFakeCommand(test, "brew", testCase.exitCode)

			if got := NewBrew().IsInstalled("caddy"); got != testCase.want {
				test.Errorf("IsInstalled() = %v, want %v", got, testCase.want)
			}

			if got, want := commandtest.ReadCalls(test, logPath), []string{"list caddy"}; !reflect.DeepEqual(got, want) {
				test.Errorf("brew calls = %v, want %v", got, want)
			}
		})
	}

	test.Run("returns false when brew is missing", func(test *testing.T) {
		test.Setenv("PATH", test.TempDir())

		if NewBrew().IsInstalled("caddy") {
			test.Error("IsInstalled() = true, want false")
		}
	})
}

func TestBrewPrefix(test *testing.T) {
	test.Run("returns brew prefix without trailing newline", func(test *testing.T) {
		logPath := commandtest.InstallFakeCommandWithOutput(test, "brew", "/opt/homebrew\n", 0)

		prefix, err := NewBrew().Prefix()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if prefix != "/opt/homebrew" {
			test.Errorf("Prefix() = %q, want %q", prefix, "/opt/homebrew")
		}

		if got, want := commandtest.ReadCalls(test, logPath), []string{"--prefix"}; !reflect.DeepEqual(got, want) {
			test.Errorf("brew calls = %v, want %v", got, want)
		}
	})

	test.Run("returns exit error with context and empty prefix when brew fails", func(test *testing.T) {
		commandtest.InstallFakeCommandWithOutput(test, "brew", "/opt/homebrew\n", 1)

		prefix, err := NewBrew().Prefix()

		if _, ok := errors.AsType[*exec.ExitError](err); !ok {
			test.Errorf("error = %v, want *exec.ExitError", err)
		}

		if wantErrorMessage := "get brew prefix: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}

		if prefix != "" {
			test.Errorf("Prefix() = %q, want empty", prefix)
		}
	})

	test.Run("returns not found error when brew is missing", func(test *testing.T) {
		test.Setenv("PATH", test.TempDir())

		if _, err := NewBrew().Prefix(); !errors.Is(err, exec.ErrNotFound) {
			test.Errorf("error = %v, want %v", err, exec.ErrNotFound)
		}
	})
}

func TestBrewRestartService(test *testing.T) {
	test.Run("runs brew services restart with service name", func(test *testing.T) {
		logPath := commandtest.InstallFakeCommand(test, "brew", 0)

		if err := NewBrew().RestartService("dnsmasq"); err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, logPath), []string{"services restart dnsmasq"}; !reflect.DeepEqual(got, want) {
			test.Errorf("brew calls = %v, want %v", got, want)
		}
	})

	test.Run("returns exit error when brew fails", func(test *testing.T) {
		commandtest.InstallFakeCommand(test, "brew", 1)

		if _, ok := errors.AsType[*exec.ExitError](NewBrew().RestartService("dnsmasq")); !ok {
			test.Error("error is not *exec.ExitError")
		}
	})
}

func TestBrewStopService(test *testing.T) {
	test.Run("runs brew services stop with service name", func(test *testing.T) {
		logPath := commandtest.InstallFakeCommand(test, "brew", 0)

		if err := NewBrew().StopService("frankenphp"); err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, logPath), []string{"services stop frankenphp"}; !reflect.DeepEqual(got, want) {
			test.Errorf("brew calls = %v, want %v", got, want)
		}
	})

	test.Run("returns exit error when brew fails", func(test *testing.T) {
		commandtest.InstallFakeCommand(test, "brew", 1)

		if _, ok := errors.AsType[*exec.ExitError](NewBrew().StopService("frankenphp")); !ok {
			test.Error("error is not *exec.ExitError")
		}
	})
}

func TestBrewStartService(test *testing.T) {
	test.Run("runs brew services start with service name", func(test *testing.T) {
		logPath := commandtest.InstallFakeCommand(test, "brew", 0)

		if err := NewBrew().StartService("frankenphp"); err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, logPath), []string{"services start frankenphp"}; !reflect.DeepEqual(got, want) {
			test.Errorf("brew calls = %v, want %v", got, want)
		}
	})

	test.Run("returns exit error when brew fails", func(test *testing.T) {
		commandtest.InstallFakeCommand(test, "brew", 1)

		if _, ok := errors.AsType[*exec.ExitError](NewBrew().StartService("frankenphp")); !ok {
			test.Error("error is not *exec.ExitError")
		}
	})
}

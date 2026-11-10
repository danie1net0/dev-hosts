package system

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type fakePackageManager struct {
	installed    map[string]bool
	installError error
	calls        [][]string
}

func (fake *fakePackageManager) Name() string {
	return "fake"
}

func (fake *fakePackageManager) Install(packages ...string) error {
	fake.calls = append(fake.calls, packages)

	return fake.installError
}

func (fake *fakePackageManager) IsInstalled(packageName string) bool {
	return fake.installed[packageName]
}

func (fake *fakePackageManager) IsRootRequired() bool {
	return false
}

func installFakeCommand(test *testing.T, name string, exitCode int) string {
	test.Helper()

	return installFakeCommandWithOutput(test, name, "", exitCode)
}

func installFakeCommandWithOutput(test *testing.T, name string, output string, exitCode int) string {
	test.Helper()

	directory := test.TempDir()
	logPath := filepath.Join(directory, name+".log")
	script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$*\" >> '%s'\nprintf '%%s' '%s'\nexit %d\n", logPath, output, exitCode)

	if err := os.WriteFile(filepath.Join(directory, name), []byte(script), 0o755); err != nil {
		test.Fatal(err)
	}

	test.Setenv("PATH", directory+string(os.PathListSeparator)+os.Getenv("PATH"))

	return logPath
}

func readCalls(test *testing.T, logPath string) []string {
	test.Helper()

	data, err := os.ReadFile(logPath)
	if err != nil {
		test.Fatal(err)
	}

	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func stubEffectiveUserID(test *testing.T, userID int) {
	test.Helper()

	original := effectiveUserID
	test.Cleanup(func() {
		effectiveUserID = original
	})

	effectiveUserID = func() int {
		return userID
	}
}

func TestNewOperatingSystem(test *testing.T) {
	packageManager := &fakePackageManager{}

	operatingSystem := NewOperatingSystem("macOS", packageManager)

	if operatingSystem.Name != "macOS" {
		test.Errorf("Name = %q, want %q", operatingSystem.Name, "macOS")
	}

	if operatingSystem.PackageManager != packageManager {
		test.Errorf("PackageManager = %v, want %v", operatingSystem.PackageManager, packageManager)
	}
}

func TestOperatingSystemInstall(test *testing.T) {
	installError := errors.New("install failed")

	testCases := []struct {
		name         string
		installed    map[string]bool
		installError error
		packages     []string
		wantCalls    [][]string
		wantError    error
	}{
		{
			name:      "installs every package when none is installed",
			packages:  []string{"caddy", "mkcert"},
			wantCalls: [][]string{{"caddy", "mkcert"}},
		},
		{
			name:      "installs only missing packages in a single call",
			installed: map[string]bool{"caddy": true},
			packages:  []string{"caddy", "mkcert", "dnsmasq"},
			wantCalls: [][]string{{"mkcert", "dnsmasq"}},
		},
		{
			name:      "skips install when every package is installed",
			installed: map[string]bool{"caddy": true, "mkcert": true},
			packages:  []string{"caddy", "mkcert"},
		},
		{
			name: "skips install when no package is given",
		},
		{
			name:         "returns package manager error",
			installError: installError,
			packages:     []string{"caddy"},
			wantCalls:    [][]string{{"caddy"}},
			wantError:    installError,
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			packageManager := &fakePackageManager{
				installed:    testCase.installed,
				installError: testCase.installError,
			}

			err := NewOperatingSystem("test", packageManager).Install(testCase.packages...)

			if !errors.Is(err, testCase.wantError) {
				test.Errorf("error = %v, want %v", err, testCase.wantError)
			}

			if !reflect.DeepEqual(packageManager.calls, testCase.wantCalls) {
				test.Errorf("Install calls = %v, want %v", packageManager.calls, testCase.wantCalls)
			}
		})
	}
}

func TestRunCommand(test *testing.T) {
	test.Run("passes arguments to the command", func(test *testing.T) {
		logPath := installFakeCommand(test, "tool", 0)

		if err := runCommand("tool", "a", "b"); err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := readCalls(test, logPath), []string{"a b"}; !reflect.DeepEqual(got, want) {
			test.Errorf("calls = %v, want %v", got, want)
		}
	})

	test.Run("returns exit error on non-zero exit code", func(test *testing.T) {
		installFakeCommand(test, "tool", 3)

		var exitError *exec.ExitError
		if err := runCommand("tool"); !errors.As(err, &exitError) || exitError.ExitCode() != 3 {
			test.Errorf("error = %v, want exit status 3", err)
		}
	})

	test.Run("returns not found error for unknown command", func(test *testing.T) {
		test.Setenv("PATH", test.TempDir())

		if err := runCommand("tool"); !errors.Is(err, exec.ErrNotFound) {
			test.Errorf("error = %v, want %v", err, exec.ErrNotFound)
		}
	})
}

func TestRunCommandSilently(test *testing.T) {
	test.Run("passes arguments to the command", func(test *testing.T) {
		logPath := installFakeCommand(test, "tool", 0)

		if err := runCommandSilently("tool", "a", "b"); err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := readCalls(test, logPath), []string{"a b"}; !reflect.DeepEqual(got, want) {
			test.Errorf("calls = %v, want %v", got, want)
		}
	})

	test.Run("returns exit error on non-zero exit code", func(test *testing.T) {
		installFakeCommand(test, "tool", 1)

		var exitError *exec.ExitError
		if err := runCommandSilently("tool"); !errors.As(err, &exitError) {
			test.Errorf("error = %v, want *exec.ExitError", err)
		}
	})
}

func TestCommandOutput(test *testing.T) {
	test.Run("returns standard output", func(test *testing.T) {
		logPath := installFakeCommandWithOutput(test, "tool", "first line\nsecond line", 0)

		output, err := commandOutput("tool", "a", "b")
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if want := "first line\nsecond line"; output != want {
			test.Errorf("output = %q, want %q", output, want)
		}

		if got, want := readCalls(test, logPath), []string{"a b"}; !reflect.DeepEqual(got, want) {
			test.Errorf("calls = %v, want %v", got, want)
		}
	})

	test.Run("returns partial output and exit error on non-zero exit code", func(test *testing.T) {
		installFakeCommandWithOutput(test, "tool", "partial", 1)

		output, err := commandOutput("tool")

		var exitError *exec.ExitError
		if !errors.As(err, &exitError) {
			test.Errorf("error = %v, want *exec.ExitError", err)
		}

		if want := "partial"; output != want {
			test.Errorf("output = %q, want %q", output, want)
		}
	})

	test.Run("returns not found error for unknown command", func(test *testing.T) {
		test.Setenv("PATH", test.TempDir())

		output, err := commandOutput("tool")

		if !errors.Is(err, exec.ErrNotFound) {
			test.Errorf("error = %v, want %v", err, exec.ErrNotFound)
		}

		if output != "" {
			test.Errorf("output = %q, want empty", output)
		}
	})
}

func TestRunCommandAsRoot(test *testing.T) {
	test.Run("prefixes command with sudo when not root", func(test *testing.T) {
		stubEffectiveUserID(test, 1000)
		logPath := installFakeCommand(test, "sudo", 0)

		if err := runCommandAsRoot("tool", "a", "b"); err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := readCalls(test, logPath), []string{"tool a b"}; !reflect.DeepEqual(got, want) {
			test.Errorf("sudo calls = %v, want %v", got, want)
		}
	})

	test.Run("runs command directly when root", func(test *testing.T) {
		stubEffectiveUserID(test, 0)
		installFakeCommand(test, "sudo", 1)
		logPath := installFakeCommand(test, "tool", 0)

		if err := runCommandAsRoot("tool", "a"); err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := readCalls(test, logPath), []string{"a"}; !reflect.DeepEqual(got, want) {
			test.Errorf("calls = %v, want %v", got, want)
		}
	})

	test.Run("does not modify caller arguments", func(test *testing.T) {
		stubEffectiveUserID(test, 1000)
		installFakeCommand(test, "sudo", 0)
		arguments := []string{"a", "b"}

		if err := runCommandAsRoot("tool", arguments...); err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if want := []string{"a", "b"}; !reflect.DeepEqual(arguments, want) {
			test.Errorf("arguments = %v, want %v", arguments, want)
		}
	})
}

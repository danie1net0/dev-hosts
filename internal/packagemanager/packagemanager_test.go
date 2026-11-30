package packagemanager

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

func installFakeTee(test *testing.T, failingPath string) (string, string) {
	test.Helper()

	directory := test.TempDir()
	logPath := filepath.Join(directory, "tee.log")
	captureDirectory := filepath.Join(directory, "captured")

	if err := os.Mkdir(captureDirectory, 0o755); err != nil {
		test.Fatal(err)
	}

	script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$*\" >> '%s'\ncat > '%s'/\"$(basename \"$1\")\"\nif [ \"$1\" = '%s' ]; then\n  exit 1\nfi\nexit 0\n", logPath, captureDirectory, failingPath)

	if err := os.WriteFile(filepath.Join(directory, "tee"), []byte(script), 0o755); err != nil {
		test.Fatal(err)
	}

	test.Setenv("PATH", directory+string(os.PathListSeparator)+os.Getenv("PATH"))

	return logPath, captureDirectory
}

func installPassthroughSudo(test *testing.T) string {
	test.Helper()

	directory := test.TempDir()
	logPath := filepath.Join(directory, "sudo.log")
	script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$*\" >> '%s'\nexec \"$@\"\n", logPath)

	if err := os.WriteFile(filepath.Join(directory, "sudo"), []byte(script), 0o755); err != nil {
		test.Fatal(err)
	}

	test.Setenv("PATH", directory+string(os.PathListSeparator)+os.Getenv("PATH"))

	return logPath
}

func readCaptured(test *testing.T, captureDirectory string, name string) string {
	test.Helper()

	data, err := os.ReadFile(filepath.Join(captureDirectory, name))
	if err != nil {
		test.Fatal(err)
	}

	return string(data)
}

func assertNoCalls(test *testing.T, logPath string) {
	test.Helper()

	_, err := os.Stat(logPath)
	if !errors.Is(err, os.ErrNotExist) {
		test.Errorf("calls logged in %s, want none", logPath)
	}
}

func TestWriteFileAsRoot(test *testing.T) {
	test.Run("writes content through tee directly when root", func(test *testing.T) {
		stubEffectiveUserID(test, 0)
		installFakeCommand(test, "sudo", 1)
		logPath, captureDirectory := installFakeTee(test, "")

		if err := writeFileAsRoot("/etc/example/file.conf", []byte("content\n")); err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := readCalls(test, logPath), []string{"/etc/example/file.conf"}; !reflect.DeepEqual(got, want) {
			test.Errorf("tee calls = %v, want %v", got, want)
		}

		if got := readCaptured(test, captureDirectory, "file.conf"); got != "content\n" {
			test.Errorf("written content = %q, want %q", got, "content\n")
		}
	})

	test.Run("writes content through sudo tee when not root", func(test *testing.T) {
		stubEffectiveUserID(test, 1000)
		_, captureDirectory := installFakeTee(test, "")
		sudoLogPath := installPassthroughSudo(test)

		if err := writeFileAsRoot("/etc/example/file.conf", []byte("content\n")); err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := readCalls(test, sudoLogPath), []string{"tee /etc/example/file.conf"}; !reflect.DeepEqual(got, want) {
			test.Errorf("sudo calls = %v, want %v", got, want)
		}

		if got := readCaptured(test, captureDirectory, "file.conf"); got != "content\n" {
			test.Errorf("written content = %q, want %q", got, "content\n")
		}
	})

	test.Run("returns exit error when tee fails", func(test *testing.T) {
		stubEffectiveUserID(test, 0)
		installFakeTee(test, "/etc/example/file.conf")

		var exitError *exec.ExitError
		if err := writeFileAsRoot("/etc/example/file.conf", []byte("content")); !errors.As(err, &exitError) {
			test.Errorf("error = %v, want *exec.ExitError", err)
		}
	})

	test.Run("returns not found error when tee is missing", func(test *testing.T) {
		stubEffectiveUserID(test, 0)
		test.Setenv("PATH", test.TempDir())

		if err := writeFileAsRoot("/etc/example/file.conf", []byte("content")); !errors.Is(err, exec.ErrNotFound) {
			test.Errorf("error = %v, want %v", err, exec.ErrNotFound)
		}
	})
}

func errorMessage(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}

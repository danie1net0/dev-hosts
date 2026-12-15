package command

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command/commandtest"
)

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

func TestRun(test *testing.T) {
	test.Run("passes arguments to the command", func(test *testing.T) {
		logPath := commandtest.InstallFakeCommand(test, "tool", 0)

		err := Run("tool", "a", "b")
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, logPath), []string{"a b"}; !reflect.DeepEqual(got, want) {
			test.Errorf("calls = %v, want %v", got, want)
		}
	})

	test.Run("returns exit error on non-zero exit code", func(test *testing.T) {
		commandtest.InstallFakeCommand(test, "tool", 3)

		var exitError *exec.ExitError
		if err := Run("tool"); !errors.As(err, &exitError) || exitError.ExitCode() != 3 {
			test.Errorf("error = %v, want exit status 3", err)
		}
	})

	test.Run("returns not found error for unknown command", func(test *testing.T) {
		test.Setenv("PATH", test.TempDir())

		if err := Run("tool"); !errors.Is(err, exec.ErrNotFound) {
			test.Errorf("error = %v, want %v", err, exec.ErrNotFound)
		}
	})
}

func TestRunSilently(test *testing.T) {
	test.Run("passes arguments to the command", func(test *testing.T) {
		logPath := commandtest.InstallFakeCommand(test, "tool", 0)

		err := RunSilently("tool", "a", "b")
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, logPath), []string{"a b"}; !reflect.DeepEqual(got, want) {
			test.Errorf("calls = %v, want %v", got, want)
		}
	})

	test.Run("returns exit error on non-zero exit code", func(test *testing.T) {
		commandtest.InstallFakeCommand(test, "tool", 1)

		var exitError *exec.ExitError
		if err := RunSilently("tool"); !errors.As(err, &exitError) {
			test.Errorf("error = %v, want *exec.ExitError", err)
		}
	})
}

func TestOutput(test *testing.T) {
	test.Run("returns standard output", func(test *testing.T) {
		logPath := commandtest.InstallFakeCommandWithOutput(test, "tool", "first line\nsecond line", 0)

		output, err := Output("tool", "a", "b")
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if want := "first line\nsecond line"; output != want {
			test.Errorf("output = %q, want %q", output, want)
		}

		if got, want := commandtest.ReadCalls(test, logPath), []string{"a b"}; !reflect.DeepEqual(got, want) {
			test.Errorf("calls = %v, want %v", got, want)
		}
	})

	test.Run("returns partial output and exit error on non-zero exit code", func(test *testing.T) {
		commandtest.InstallFakeCommandWithOutput(test, "tool", "partial", 1)

		output, err := Output("tool")

		if _, ok := errors.AsType[*exec.ExitError](err); !ok {
			test.Errorf("error = %v, want *exec.ExitError", err)
		}

		if want := "partial"; output != want {
			test.Errorf("output = %q, want %q", output, want)
		}
	})

	test.Run("returns not found error for unknown command", func(test *testing.T) {
		test.Setenv("PATH", test.TempDir())

		output, err := Output("tool")

		if !errors.Is(err, exec.ErrNotFound) {
			test.Errorf("error = %v, want %v", err, exec.ErrNotFound)
		}

		if output != "" {
			test.Errorf("output = %q, want empty", output)
		}
	})
}

func TestRunAsRoot(test *testing.T) {
	test.Run("prefixes command with sudo when not root", func(test *testing.T) {
		stubEffectiveUserID(test, 1000)
		logPath := commandtest.InstallFakeCommand(test, "sudo", 0)

		err := RunAsRoot("tool", "a", "b")
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, logPath), []string{"tool a b"}; !reflect.DeepEqual(got, want) {
			test.Errorf("sudo calls = %v, want %v", got, want)
		}
	})

	test.Run("runs command directly when root", func(test *testing.T) {
		stubEffectiveUserID(test, 0)
		sudoLogPath := commandtest.InstallFakeCommand(test, "sudo", 1)
		logPath := commandtest.InstallFakeCommand(test, "tool", 0)

		err := RunAsRoot("tool", "a")
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, logPath), []string{"a"}; !reflect.DeepEqual(got, want) {
			test.Errorf("calls = %v, want %v", got, want)
		}

		commandtest.AssertNoCalls(test, sudoLogPath)
	})

	test.Run("returns exit error of the command run through sudo", func(test *testing.T) {
		stubEffectiveUserID(test, 1000)
		commandtest.InstallPassthroughSudo(test)
		commandtest.InstallFakeCommand(test, "tool", 4)

		var exitError *exec.ExitError
		if err := RunAsRoot("tool"); !errors.As(err, &exitError) || exitError.ExitCode() != 4 {
			test.Errorf("error = %v, want exit status 4", err)
		}
	})

	test.Run("does not modify caller arguments", func(test *testing.T) {
		stubEffectiveUserID(test, 1000)
		commandtest.InstallFakeCommand(test, "sudo", 0)
		arguments := []string{"a", "b"}

		err := RunAsRoot("tool", arguments...)
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if want := []string{"a", "b"}; !reflect.DeepEqual(arguments, want) {
			test.Errorf("arguments = %v, want %v", arguments, want)
		}
	})
}

func installEnvironmentRecorder(test *testing.T, name string, variable string) string {
	test.Helper()

	directory := test.TempDir()
	recordPath := filepath.Join(directory, "recorded")
	script := "#!/bin/sh\nprintf '%s|%s\\n' \"$" + variable + "\" \"$*\" >> '" + recordPath + "'\n"

	err := os.WriteFile(filepath.Join(directory, name), []byte(script), 0o755)
	if err != nil {
		test.Fatal(err)
	}

	test.Setenv("PATH", directory+string(os.PathListSeparator)+os.Getenv("PATH"))

	return recordPath
}

func readRecorded(test *testing.T, recordPath string) string {
	test.Helper()

	content, err := os.ReadFile(recordPath)
	if err != nil {
		test.Fatal(err)
	}

	return strings.TrimSpace(string(content))
}

func TestRunAsRootWithEnvironment(test *testing.T) {
	test.Run("runs env with variables and command through sudo when not root", func(test *testing.T) {
		stubEffectiveUserID(test, 1000)
		sudoLogPath := commandtest.InstallPassthroughSudo(test)
		recordPath := installEnvironmentRecorder(test, "tool", "FRONTEND")

		err := RunAsRootWithEnvironment([]string{"FRONTEND=noninteractive", "OTHER=1"}, "tool", "a", "b")
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, sudoLogPath), []string{"env FRONTEND=noninteractive OTHER=1 tool a b"}; !reflect.DeepEqual(got, want) {
			test.Errorf("sudo calls = %v, want %v", got, want)
		}

		if got, want := readRecorded(test, recordPath), "noninteractive|a b"; got != want {
			test.Errorf("command saw %q, want %q", got, want)
		}
	})

	test.Run("runs env directly when root", func(test *testing.T) {
		stubEffectiveUserID(test, 0)
		sudoLogPath := commandtest.InstallFakeCommand(test, "sudo", 1)
		recordPath := installEnvironmentRecorder(test, "tool", "FRONTEND")

		err := RunAsRootWithEnvironment([]string{"FRONTEND=noninteractive"}, "tool", "a")
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := readRecorded(test, recordPath), "noninteractive|a"; got != want {
			test.Errorf("command saw %q, want %q", got, want)
		}

		commandtest.AssertNoCalls(test, sudoLogPath)
	})

	test.Run("returns exit error of the command", func(test *testing.T) {
		stubEffectiveUserID(test, 1000)
		commandtest.InstallPassthroughSudo(test)
		commandtest.InstallFakeCommand(test, "tool", 4)

		var exitError *exec.ExitError
		if err := RunAsRootWithEnvironment([]string{"FRONTEND=noninteractive"}, "tool"); !errors.As(err, &exitError) || exitError.ExitCode() != 4 {
			test.Errorf("error = %v, want exit status 4", err)
		}
	})

	test.Run("does not modify caller environment slice", func(test *testing.T) {
		stubEffectiveUserID(test, 1000)
		commandtest.InstallFakeCommand(test, "sudo", 0)
		environment := make([]string, 1, 4)
		environment[0] = "FRONTEND=noninteractive"

		err := RunAsRootWithEnvironment(environment, "tool", "a")
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got := environment[:cap(environment)][1]; got != "" {
			test.Errorf("environment backing array changed to %q, want untouched", got)
		}
	})
}

func TestWriteFileAsRoot(test *testing.T) {
	test.Run("writes content through tee directly when root", func(test *testing.T) {
		stubEffectiveUserID(test, 0)
		sudoLogPath := commandtest.InstallFakeCommand(test, "sudo", 1)
		logPath, captureDirectory := commandtest.InstallFakeTee(test, "")
		chmodLogPath := commandtest.InstallFakeCommand(test, "chmod", 0)

		err := WriteFileAsRoot("/etc/example/file.conf", []byte("content\n"))
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, logPath), []string{"/etc/example/file.conf"}; !reflect.DeepEqual(got, want) {
			test.Errorf("tee calls = %v, want %v", got, want)
		}

		if got := commandtest.ReadCaptured(test, captureDirectory, "file.conf"); got != "content\n" {
			test.Errorf("written content = %q, want %q", got, "content\n")
		}

		if got, want := commandtest.ReadCalls(test, chmodLogPath), []string{"0644 /etc/example/file.conf"}; !reflect.DeepEqual(got, want) {
			test.Errorf("chmod calls = %v, want %v", got, want)
		}

		commandtest.AssertNoCalls(test, sudoLogPath)
	})

	test.Run("writes content through sudo tee when not root", func(test *testing.T) {
		stubEffectiveUserID(test, 1000)
		_, captureDirectory := commandtest.InstallFakeTee(test, "")
		sudoLogPath := commandtest.InstallPassthroughSudo(test)

		err := WriteFileAsRoot("/etc/example/file.conf", []byte("content\n"))
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, sudoLogPath), []string{"tee /etc/example/file.conf", "chmod 0644 /etc/example/file.conf"}; !reflect.DeepEqual(got, want) {
			test.Errorf("sudo calls = %v, want %v", got, want)
		}

		if got := commandtest.ReadCaptured(test, captureDirectory, "file.conf"); got != "content\n" {
			test.Errorf("written content = %q, want %q", got, "content\n")
		}
	})

	test.Run("returns write error with context without changing permission", func(test *testing.T) {
		stubEffectiveUserID(test, 0)
		commandtest.InstallFakeTee(test, "/etc/example/file.conf")
		chmodLogPath := commandtest.InstallFakeCommand(test, "chmod", 0)

		err := WriteFileAsRoot("/etc/example/file.conf", []byte("content"))

		var exitError *exec.ExitError
		if !errors.As(err, &exitError) {
			test.Errorf("error = %v, want *exec.ExitError", err)
		}

		if wantErrorMessage := "write file: exit status 1"; err == nil || err.Error() != wantErrorMessage {
			test.Errorf("error = %v, want %q", err, wantErrorMessage)
		}

		commandtest.AssertNoCalls(test, chmodLogPath)
	})

	test.Run("returns permission error with context", func(test *testing.T) {
		stubEffectiveUserID(test, 0)
		commandtest.InstallFakeTee(test, "")
		commandtest.InstallFakeCommand(test, "chmod", 1)

		err := WriteFileAsRoot("/etc/example/file.conf", []byte("content"))

		var exitError *exec.ExitError
		if !errors.As(err, &exitError) {
			test.Errorf("error = %v, want *exec.ExitError", err)
		}

		if wantErrorMessage := "set file permission: exit status 1"; err == nil || err.Error() != wantErrorMessage {
			test.Errorf("error = %v, want %q", err, wantErrorMessage)
		}
	})

	test.Run("returns not found error when tee is missing", func(test *testing.T) {
		stubEffectiveUserID(test, 0)
		test.Setenv("PATH", test.TempDir())

		if err := WriteFileAsRoot("/etc/example/file.conf", []byte("content")); !errors.Is(err, exec.ErrNotFound) {
			test.Errorf("error = %v, want %v", err, exec.ErrNotFound)
		}
	})
}

func TestInstallDirectory(test *testing.T) {
	test.Run("creates directory with permission as root", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		logPath := commandtest.InstallFakeCommand(test, "install", 0)

		err := InstallDirectory("/etc/example", "0755")
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, logPath), []string{"-d -m 0755 /etc/example"}; !reflect.DeepEqual(got, want) {
			test.Errorf("install calls = %v, want %v", got, want)
		}
	})

	test.Run("returns exit error when install fails", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		commandtest.InstallFakeCommand(test, "install", 1)

		err := InstallDirectory("/etc/example", "0755")

		if _, ok := errors.AsType[*exec.ExitError](err); !ok {
			test.Errorf("error = %v, want *exec.ExitError", err)
		}
	})
}

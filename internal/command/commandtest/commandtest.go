package commandtest

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func InstallFakeCommand(test *testing.T, name string, exitCode int) string {
	test.Helper()

	return InstallFakeCommandWithOutput(test, name, "", exitCode)
}

func InstallFakeCommandWithOutput(test *testing.T, name string, output string, exitCode int) string {
	test.Helper()

	directory := test.TempDir()
	logPath := filepath.Join(directory, name+".log")
	script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$*\" >> '%s'\nprintf '%%s' '%s'\nexit %d\n", logPath, output, exitCode)

	installScript(test, directory, name, script)

	return logPath
}

func InstallFakeCommandFailingOn(test *testing.T, name string, failingArguments string) string {
	test.Helper()

	directory := test.TempDir()
	logPath := filepath.Join(directory, name+".log")
	script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$*\" >> '%s'\nif [ \"$*\" = '%s' ]; then\n  exit 1\nfi\nexit 0\n", logPath, failingArguments)

	installScript(test, directory, name, script)

	return logPath
}

func InstallPassthroughSudo(test *testing.T) string {
	test.Helper()

	directory := test.TempDir()
	logPath := filepath.Join(directory, "sudo.log")
	script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$*\" >> '%s'\nexec \"$@\"\n", logPath)

	installScript(test, directory, "sudo", script)

	return logPath
}

func InstallFakeTee(test *testing.T, failingPath string) (string, string) {
	test.Helper()

	directory := test.TempDir()
	logPath := filepath.Join(directory, "tee.log")
	captureDirectory := filepath.Join(directory, "captured")

	err := os.Mkdir(captureDirectory, 0o755)
	if err != nil {
		test.Fatal(err)
	}

	script := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$*\" >> '%s'\ncat > '%s'/\"$(basename \"$1\")\"\nif [ \"$1\" = '%s' ]; then\n  exit 1\nfi\nexit 0\n", logPath, captureDirectory, failingPath)

	installScript(test, directory, "tee", script)

	return logPath, captureDirectory
}

func ReadCalls(test *testing.T, logPath string) []string {
	test.Helper()

	data, err := os.ReadFile(logPath)
	if err != nil {
		test.Fatal(err)
	}

	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func ReadCaptured(test *testing.T, captureDirectory string, name string) string {
	test.Helper()

	data, err := os.ReadFile(filepath.Join(captureDirectory, name))
	if err != nil {
		test.Fatal(err)
	}

	return string(data)
}

func AssertNoCalls(test *testing.T, logPath string) {
	test.Helper()

	_, err := os.Stat(logPath)
	if !errors.Is(err, os.ErrNotExist) {
		test.Errorf("calls logged in %s, want none", logPath)
	}
}

func installScript(test *testing.T, directory string, name string, script string) {
	test.Helper()

	err := os.WriteFile(filepath.Join(directory, name), []byte(script), 0o755)
	if err != nil {
		test.Fatal(err)
	}

	test.Setenv("PATH", directory+string(os.PathListSeparator)+os.Getenv("PATH"))
}

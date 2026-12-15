package commandtest

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const fakeScript = `#!/bin/sh
. "$0.env"
printf '%s\n' "$*" >> "$log"
if [ "$mode" = passthrough ]; then
  exec "$@"
fi
if [ "$mode" = tee ]; then
  cat > "$capture/$(basename "$1")"
fi
printf '%s' "$output"
if [ -n "$failing" ] && [ "$*" = "$failing" ]; then
  exit 1
fi
exit "$exit_code"
`

type fakeConfig struct {
	mode     string
	output   string
	exitCode int
	failing  string
	capture  string
}

var (
	sharedScriptOnce  sync.Once
	sharedScriptPath  string
	sharedScriptError error
)

func InstallFakeCommand(test *testing.T, name string, exitCode int) string {
	test.Helper()

	return installFake(test, name, fakeConfig{exitCode: exitCode})
}

func InstallFakeCommandWithOutput(test *testing.T, name string, output string, exitCode int) string {
	test.Helper()

	return installFake(test, name, fakeConfig{output: output, exitCode: exitCode})
}

func InstallFakeCommandFailingOn(test *testing.T, name string, failingArguments string) string {
	test.Helper()

	return installFake(test, name, fakeConfig{failing: failingArguments})
}

func InstallPassthroughSudo(test *testing.T) string {
	test.Helper()

	return installFake(test, "sudo", fakeConfig{mode: "passthrough"})
}

func InstallFakeTee(test *testing.T, failingPath string) (string, string) {
	test.Helper()

	captureDirectory := filepath.Join(test.TempDir(), "captured")

	err := os.Mkdir(captureDirectory, 0o755)
	if err != nil {
		test.Fatal(err)
	}

	installFake(test, "chmod", fakeConfig{})
	logPath := installFake(test, "tee", fakeConfig{mode: "tee", failing: failingPath, capture: captureDirectory})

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

func installFake(test *testing.T, name string, config fakeConfig) string {
	test.Helper()

	scriptPath := sharedScript(test)
	directory := test.TempDir()
	commandPath := filepath.Join(directory, name)
	logPath := filepath.Join(directory, name+".log")

	err := os.Symlink(scriptPath, commandPath)
	if err != nil {
		test.Fatal(err)
	}

	environment := strings.Join([]string{
		"log=" + shellQuote(logPath),
		"mode=" + shellQuote(config.mode),
		"output=" + shellQuote(config.output),
		"exit_code=" + strconv.Itoa(config.exitCode),
		"failing=" + shellQuote(config.failing),
		"capture=" + shellQuote(config.capture),
		"",
	}, "\n")

	err = os.WriteFile(commandPath+".env", []byte(environment), 0o644)
	if err != nil {
		test.Fatal(err)
	}

	test.Setenv("PATH", directory+string(os.PathListSeparator)+os.Getenv("PATH"))

	return logPath
}

func sharedScript(test *testing.T) string {
	test.Helper()

	sharedScriptOnce.Do(func() {
		sharedScriptPath, sharedScriptError = writeSharedScript()
	})

	if sharedScriptError != nil {
		test.Fatal(sharedScriptError)
	}

	return sharedScriptPath
}

func writeSharedScript() (string, error) {
	cacheDirectory, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("find user cache directory: %w", err)
	}

	directory := filepath.Join(cacheDirectory, "devhosts", "commandtest")

	err = os.MkdirAll(directory, 0o700)
	if err != nil {
		return "", fmt.Errorf("create shared fake script directory: %w", err)
	}

	err = os.Chmod(directory, 0o700)
	if err != nil {
		return "", fmt.Errorf("restrict shared fake script directory: %w", err)
	}

	hash := sha256.Sum256([]byte(fakeScript))
	path := filepath.Join(directory, "fake-"+hex.EncodeToString(hash[:6]))

	if isSharedScript(path) {
		return path, nil
	}

	temporary, err := os.CreateTemp(directory, "fake-*")
	if err != nil {
		return "", fmt.Errorf("create shared fake script: %w", err)
	}

	_, err = temporary.WriteString(fakeScript)
	closeError := temporary.Close()
	if err != nil || closeError != nil {
		os.Remove(temporary.Name())

		return "", fmt.Errorf("write shared fake script: %w", errors.Join(err, closeError))
	}

	err = os.Chmod(temporary.Name(), 0o700)
	if err != nil {
		os.Remove(temporary.Name())

		return "", fmt.Errorf("make shared fake script executable: %w", err)
	}

	err = os.Rename(temporary.Name(), path)
	if err != nil {
		os.Remove(temporary.Name())

		return "", fmt.Errorf("install shared fake script: %w", err)
	}

	return path, nil
}

func isSharedScript(path string) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}

	content, err := os.ReadFile(path)
	if err != nil {
		return false
	}

	return string(content) == fakeScript
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

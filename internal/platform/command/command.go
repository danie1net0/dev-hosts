package command

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
)

const rootFilePermission = "0644"

var effectiveUserID = os.Geteuid

func attachStandardStreams(command *exec.Cmd) *exec.Cmd {
	command.Stdin = os.Stdin
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr

	return command
}

func rootCommand(name string, arguments ...string) *exec.Cmd {
	if effectiveUserID() != 0 {
		return exec.Command("sudo", append([]string{name}, arguments...)...)
	}

	return exec.Command(name, arguments...)
}

func Run(name string, arguments ...string) error {
	return attachStandardStreams(exec.Command(name, arguments...)).Run()
}

func RunSilently(name string, arguments ...string) error {
	return exec.Command(name, arguments...).Run()
}

func RunAsRoot(name string, arguments ...string) error {
	return attachStandardStreams(rootCommand(name, arguments...)).Run()
}

func RunAsRootWithEnvironment(environment []string, name string, arguments ...string) error {
	prefixed := make([]string, 0, len(environment)+1+len(arguments))
	prefixed = append(prefixed, environment...)
	prefixed = append(prefixed, name)
	prefixed = append(prefixed, arguments...)

	return RunAsRoot("env", prefixed...)
}

func Output(name string, arguments ...string) (string, error) {
	output, err := exec.Command(name, arguments...).Output()

	return string(output), err
}

func WriteFileAsRoot(path string, content []byte) error {
	command := rootCommand("tee", path)

	command.Stdin = bytes.NewReader(content)
	command.Stdout = io.Discard
	command.Stderr = os.Stderr

	if err := command.Run(); err != nil {
		return fmt.Errorf("write file: %w", err)
	}

	if err := RunAsRoot("chmod", rootFilePermission, path); err != nil {
		return fmt.Errorf("set file permission: %w", err)
	}

	return nil
}

func InstallDirectory(path string, permission string) error {
	return RunAsRoot("install", "-d", "-m", permission, path)
}

package packagemanager

import (
	"bytes"
	"io"
	"os"
	"os/exec"
)

type Manager interface {
	Name() string
	Install(packages ...string) error
	IsInstalled(packageName string) bool
	IsRootRequired() bool
}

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

func runCommand(name string, arguments ...string) error {
	return attachStandardStreams(exec.Command(name, arguments...)).Run()
}

func runCommandSilently(name string, arguments ...string) error {
	return exec.Command(name, arguments...).Run()
}

func runCommandAsRoot(name string, arguments ...string) error {
	return attachStandardStreams(rootCommand(name, arguments...)).Run()
}

func commandOutput(name string, arguments ...string) (string, error) {
	output, err := exec.Command(name, arguments...).Output()

	return string(output), err
}

func writeFileAsRoot(path string, content []byte) error {
	command := rootCommand("tee", path)

	command.Stdin = bytes.NewReader(content)
	command.Stdout = io.Discard
	command.Stderr = os.Stderr

	return command.Run()
}

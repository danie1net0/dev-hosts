package packagemanager

import (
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

func runCommand(name string, arguments ...string) error {
	return attachStandardStreams(exec.Command(name, arguments...)).Run()
}

func runCommandSilently(name string, arguments ...string) error {
	return exec.Command(name, arguments...).Run()
}

func runCommandAsRoot(name string, arguments ...string) error {
	if effectiveUserID() != 0 {
		return runCommand("sudo", append([]string{name}, arguments...)...)
	}

	return runCommand(name, arguments...)
}

func commandOutput(name string, arguments ...string) (string, error) {
	output, err := exec.Command(name, arguments...).Output()

	return string(output), err
}

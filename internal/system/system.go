package system

import (
	"os"
	"os/exec"
)

type PackageManager interface {
	Name() string
	Install(packages ...string) error
	IsInstalled(packageName string) bool
	IsRootRequired() bool
}

type OperatingSystem struct {
	Name           string
	PackageManager PackageManager
}

func NewOperatingSystem(name string, packageManager PackageManager) *OperatingSystem {
	return &OperatingSystem{
		Name:           name,
		PackageManager: packageManager,
	}
}

func (operatingSystem *OperatingSystem) Install(packages ...string) error {
	var missing []string

	for _, packageName := range packages {
		if operatingSystem.PackageManager.IsInstalled(packageName) {
			continue
		}

		missing = append(missing, packageName)
	}

	if len(missing) == 0 {
		return nil
	}

	return operatingSystem.PackageManager.Install(missing...)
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

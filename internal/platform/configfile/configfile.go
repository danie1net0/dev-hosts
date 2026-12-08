package configfile

import (
	"os"
	"strings"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command"
)

const filePermission = 0o644

func Write(path string, lines []string) error {
	return os.WriteFile(path, content(lines), filePermission)
}

func WriteAsRoot(path string, lines []string) error {
	return command.WriteFileAsRoot(path, content(lines))
}

func content(lines []string) []byte {
	return []byte(strings.Join(lines, "\n") + "\n")
}

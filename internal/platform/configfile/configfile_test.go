package configfile

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command/commandtest"
)

func TestWrite(test *testing.T) {
	test.Run("writes lines ending with newline", func(test *testing.T) {
		path := filepath.Join(test.TempDir(), "site.conf")

		err := Write(path, []string{"first", "", "last"})
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		content, err := os.ReadFile(path)
		if err != nil {
			test.Fatal(err)
		}

		if want := "first\n\nlast\n"; string(content) != want {
			test.Errorf("content = %q, want %q", content, want)
		}
	})

	test.Run("writes file readable by everyone", func(test *testing.T) {
		path := filepath.Join(test.TempDir(), "site.conf")

		err := Write(path, []string{"line"})
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		info, err := os.Stat(path)
		if err != nil {
			test.Fatal(err)
		}

		if info.Mode().Perm() != 0o644 {
			test.Errorf("permissions = %o, want 644", info.Mode().Perm())
		}
	})

	test.Run("replaces existing content", func(test *testing.T) {
		path := filepath.Join(test.TempDir(), "site.conf")

		err := os.WriteFile(path, []byte("old content that is longer\n"), 0o644)
		if err != nil {
			test.Fatal(err)
		}

		err = Write(path, []string{"new"})
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		content, err := os.ReadFile(path)
		if err != nil {
			test.Fatal(err)
		}

		if want := "new\n"; string(content) != want {
			test.Errorf("content = %q, want %q", content, want)
		}
	})

	test.Run("returns error when directory is missing", func(test *testing.T) {
		path := filepath.Join(test.TempDir(), "missing", "site.conf")

		if err := Write(path, []string{"line"}); !errors.Is(err, fs.ErrNotExist) {
			test.Errorf("error = %v, want %v", err, fs.ErrNotExist)
		}
	})
}

func TestWriteAsRoot(test *testing.T) {
	test.Run("writes lines ending with newline through tee", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		logPath, captureDirectory := commandtest.InstallFakeTee(test, "")

		err := WriteAsRoot("/etc/example/site.conf", []string{"first", "", "last"})
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got := commandtest.ReadCalls(test, logPath); len(got) != 1 || got[0] != "/etc/example/site.conf" {
			test.Errorf("tee calls = %v, want [/etc/example/site.conf]", got)
		}

		if got, want := commandtest.ReadCaptured(test, captureDirectory, "site.conf"), "first\n\nlast\n"; got != want {
			test.Errorf("written content = %q, want %q", got, want)
		}
	})

	test.Run("returns exit error when tee fails", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		commandtest.InstallFakeTee(test, "/etc/example/site.conf")

		var exitError *exec.ExitError
		if err := WriteAsRoot("/etc/example/site.conf", []string{"line"}); !errors.As(err, &exitError) {
			test.Errorf("error = %v, want *exec.ExitError", err)
		}
	})
}

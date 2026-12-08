package composer

import (
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
)

const installerContent = "<?php echo 'composer installer';"

type fakeDownloader struct {
	responses map[string][]byte
	failures  map[string]error
	urls      []string
}

func (downloader *fakeDownloader) Download(url string) ([]byte, error) {
	downloader.urls = append(downloader.urls, url)

	if err := downloader.failures[url]; err != nil {
		return nil, err
	}

	return downloader.responses[url], nil
}

type fakePHP struct {
	logPath       string
	installerPath string
}

func installFakePHP(test *testing.T, versionExitCode int, installExitCode int) *fakePHP {
	test.Helper()

	directory := test.TempDir()
	php := &fakePHP{
		logPath:       filepath.Join(directory, "calls.log"),
		installerPath: filepath.Join(directory, "installer.php"),
	}

	script := fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$*" >> '%s'
if [ "$1" = "-v" ]; then
  exit %d
fi
cp "$1" '%s'
exit %d
`, php.logPath, versionExitCode, php.installerPath, installExitCode)

	err := os.WriteFile(filepath.Join(directory, "php"), []byte(script), 0o755)
	if err != nil {
		test.Fatal(err)
	}

	test.Setenv("PATH", directory+string(os.PathListSeparator)+os.Getenv("PATH"))

	return php
}

func (php *fakePHP) calls(test *testing.T) []string {
	test.Helper()

	content, err := os.ReadFile(php.logPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		test.Fatal(err)
	}

	return strings.Split(strings.TrimSuffix(string(content), "\n"), "\n")
}

func checksumOf(content string) string {
	checksum := sha512.Sum384([]byte(content))

	return hex.EncodeToString(checksum[:])
}

func validDownloader() *fakeDownloader {
	return &fakeDownloader{
		responses: map[string][]byte{
			composerInstallerURL: []byte(installerContent),
			checksumURL:          []byte(checksumOf(installerContent)),
		},
	}
}

func isolateTemporaryDirectory(test *testing.T) string {
	test.Helper()

	temporaryDirectory := test.TempDir()
	test.Setenv("TMPDIR", temporaryDirectory)

	return temporaryDirectory
}

func assertDirectoryEmpty(test *testing.T, directory string) {
	test.Helper()

	entries, err := os.ReadDir(directory)
	if err != nil {
		test.Fatal(err)
	}

	if len(entries) != 0 {
		test.Errorf("directory %s has %d entries, want empty", directory, len(entries))
	}
}

func assertPathMissing(test *testing.T, path string) {
	test.Helper()

	_, err := os.Lstat(path)
	if !errors.Is(err, fs.ErrNotExist) {
		test.Errorf("path %s: %v, want missing", path, err)
	}
}

func errorMessage(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}

func TestComposerInstall(test *testing.T) {
	test.Run("installs verified installer into local bin", func(test *testing.T) {
		temporaryDirectory := isolateTemporaryDirectory(test)
		homeDirectory := test.TempDir()
		php := installFakePHP(test, 0, 0)
		downloader := validDownloader()

		err := NewComposer(homeDirectory, downloader).Install()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		calls := php.calls(test)
		if len(calls) != 2 || calls[0] != "-v" {
			test.Fatalf("php calls = %q, want version check and install", calls)
		}

		installArguments := strings.Fields(calls[1])
		installDirectory := filepath.Join(homeDirectory, ".local", "bin")

		if !strings.HasPrefix(installArguments[0], temporaryDirectory) || filepath.Base(installArguments[0]) != "composer-setup.php" {
			test.Errorf("installer path = %q, want composer-setup.php inside %q", installArguments[0], temporaryDirectory)
		}

		if want := []string{"--install-dir", installDirectory, "--filename", "composer"}; !reflect.DeepEqual(installArguments[1:], want) {
			test.Errorf("install arguments = %q, want %q", installArguments[1:], want)
		}

		installer, err := os.ReadFile(php.installerPath)
		if err != nil {
			test.Fatal(err)
		}

		if string(installer) != installerContent {
			test.Errorf("installer given to php = %q, want %q", installer, installerContent)
		}

		info, err := os.Stat(installDirectory)
		if err != nil || !info.IsDir() {
			test.Errorf("install directory %s: %v, want directory", installDirectory, err)
		}

		assertDirectoryEmpty(test, temporaryDirectory)
	})

	test.Run("downloads installer before its signature", func(test *testing.T) {
		isolateTemporaryDirectory(test)
		installFakePHP(test, 0, 0)
		downloader := validDownloader()

		err := NewComposer(test.TempDir(), downloader).Install()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if want := []string{composerInstallerURL, checksumURL}; !reflect.DeepEqual(downloader.urls, want) {
			test.Errorf("downloaded urls = %q, want %q", downloader.urls, want)
		}
	})

	test.Run("accepts signature with surrounding whitespace", func(test *testing.T) {
		isolateTemporaryDirectory(test)
		installFakePHP(test, 0, 0)
		downloader := validDownloader()
		downloader.responses[checksumURL] = []byte(checksumOf(installerContent) + "\n")

		err := NewComposer(test.TempDir(), downloader).Install()
		if err != nil {
			test.Errorf("unexpected error: %v", err)
		}
	})

	test.Run("does nothing when composer is already installed", func(test *testing.T) {
		homeDirectory := test.TempDir()
		destinationPath := filepath.Join(homeDirectory, ".local", "bin", "composer")
		php := installFakePHP(test, 0, 0)
		downloader := validDownloader()

		err := os.MkdirAll(filepath.Dir(destinationPath), 0o755)
		if err != nil {
			test.Fatal(err)
		}

		err = os.WriteFile(destinationPath, []byte("existing composer"), 0o755)
		if err != nil {
			test.Fatal(err)
		}

		err = NewComposer(homeDirectory, downloader).Install()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if len(downloader.urls) != 0 {
			test.Errorf("downloaded urls = %q, want none", downloader.urls)
		}

		if calls := php.calls(test); len(calls) != 0 {
			test.Errorf("php calls = %q, want none", calls)
		}
	})

	test.Run("returns error without downloading when installed check fails", func(test *testing.T) {
		homeDirectory := test.TempDir()
		downloader := validDownloader()

		err := os.WriteFile(filepath.Join(homeDirectory, ".local"), []byte("not a directory"), 0o644)
		if err != nil {
			test.Fatal(err)
		}

		err = NewComposer(homeDirectory, downloader).Install()

		if !errors.Is(err, syscall.ENOTDIR) {
			test.Errorf("error = %v, want %v", err, syscall.ENOTDIR)
		}

		if wantPrefix := "check composer is already installed: "; !strings.HasPrefix(errorMessage(err), wantPrefix) {
			test.Errorf("error = %q, want prefix %q", errorMessage(err), wantPrefix)
		}

		if len(downloader.urls) != 0 {
			test.Errorf("downloaded urls = %q, want none", downloader.urls)
		}
	})

	test.Run("returns error without downloading when php is missing", func(test *testing.T) {
		temporaryDirectory := isolateTemporaryDirectory(test)
		php := installFakePHP(test, 1, 0)
		downloader := validDownloader()

		err := NewComposer(test.TempDir(), downloader).Install()

		if wantErrorMessage := "php is not installed"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}

		if len(downloader.urls) != 0 {
			test.Errorf("downloaded urls = %q, want none", downloader.urls)
		}

		if want := []string{"-v"}; !reflect.DeepEqual(php.calls(test), want) {
			test.Errorf("php calls = %q, want %q", php.calls(test), want)
		}

		assertDirectoryEmpty(test, temporaryDirectory)
	})

	test.Run("rejects installer with wrong checksum", func(test *testing.T) {
		temporaryDirectory := isolateTemporaryDirectory(test)
		homeDirectory := test.TempDir()
		php := installFakePHP(test, 0, 0)
		downloader := validDownloader()
		downloader.responses[composerInstallerURL] = []byte("<?php echo 'tampered';")

		err := NewComposer(homeDirectory, downloader).Install()

		wantErrorMessage := "checksum mismatch: expected " + checksumOf(installerContent) + ", got " + checksumOf("<?php echo 'tampered';")
		if errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}

		if want := []string{"-v"}; !reflect.DeepEqual(php.calls(test), want) {
			test.Errorf("php calls = %q, want %q", php.calls(test), want)
		}

		assertPathMissing(test, filepath.Join(homeDirectory, ".local"))
		assertDirectoryEmpty(test, temporaryDirectory)
	})

	downloadErrorCases := []struct {
		name string
		url  string
	}{
		{name: "returns installer download error unchanged", url: composerInstallerURL},
		{name: "returns signature download error unchanged", url: checksumURL},
	}

	for _, downloadErrorCase := range downloadErrorCases {
		test.Run(downloadErrorCase.name, func(test *testing.T) {
			temporaryDirectory := isolateTemporaryDirectory(test)
			php := installFakePHP(test, 0, 0)
			downloadError := errors.New("download from " + downloadErrorCase.url + " with status 503 Service Unavailable")
			downloader := validDownloader()
			downloader.failures = map[string]error{downloadErrorCase.url: downloadError}

			err := NewComposer(test.TempDir(), downloader).Install()

			if err != downloadError {
				test.Errorf("error = %v, want %v", err, downloadError)
			}

			if want := []string{"-v"}; !reflect.DeepEqual(php.calls(test), want) {
				test.Errorf("php calls = %q, want %q", php.calls(test), want)
			}

			assertDirectoryEmpty(test, temporaryDirectory)
		})
	}

	test.Run("returns install error with context and removes temporary files", func(test *testing.T) {
		temporaryDirectory := isolateTemporaryDirectory(test)
		installFakePHP(test, 0, 1)

		err := NewComposer(test.TempDir(), validDownloader()).Install()

		if wantErrorMessage := "install composer: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}

		assertDirectoryEmpty(test, temporaryDirectory)
	})

	test.Run("returns destination directory error without installing", func(test *testing.T) {
		temporaryDirectory := isolateTemporaryDirectory(test)
		homeDirectory := test.TempDir()
		php := installFakePHP(test, 0, 0)
		localDirectory := filepath.Join(homeDirectory, ".local")

		err := os.Mkdir(localDirectory, 0o555)
		if err != nil {
			test.Fatal(err)
		}

		test.Cleanup(func() {
			if err := os.Chmod(localDirectory, 0o755); err != nil {
				test.Error(err)
			}
		})

		err = NewComposer(homeDirectory, validDownloader()).Install()

		if !errors.Is(err, fs.ErrPermission) {
			test.Errorf("error = %v, want %v", err, fs.ErrPermission)
		}

		if wantPrefix := "create destination directory: "; !strings.HasPrefix(errorMessage(err), wantPrefix) {
			test.Errorf("error = %q, want prefix %q", errorMessage(err), wantPrefix)
		}

		if want := []string{"-v"}; !reflect.DeepEqual(php.calls(test), want) {
			test.Errorf("php calls = %q, want %q", php.calls(test), want)
		}

		assertDirectoryEmpty(test, temporaryDirectory)
	})
}

func TestComposerBinaryDirectory(test *testing.T) {
	composer := NewComposer("/home/me", validDownloader())

	if got, want := composer.BinaryDirectory(), "/home/me/.local/bin"; got != want {
		test.Errorf("BinaryDirectory() = %q, want %q", got, want)
	}
}

func TestComposerIsInPath(test *testing.T) {
	testCases := []struct {
		name string
		path string
		want bool
	}{
		{name: "returns true when binary directory is in path", path: "/usr/bin:/home/me/.local/bin:/bin", want: true},
		{name: "returns true when binary directory is the only entry", path: "/home/me/.local/bin", want: true},
		{name: "returns true when path entry has trailing slash", path: "/usr/bin:/home/me/.local/bin/", want: true},
		{name: "returns false when binary directory is missing", path: "/usr/bin:/bin", want: false},
		{name: "returns false when path is empty", path: "", want: false},
		{name: "returns false when path entry only shares the prefix", path: "/home/me/.local/binaries:/home/me/.local", want: false},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Setenv("PATH", testCase.path)

			if got := NewComposer("/home/me", validDownloader()).IsInPath(); got != testCase.want {
				test.Errorf("IsInPath() = %v, want %v", got, testCase.want)
			}
		})
	}
}

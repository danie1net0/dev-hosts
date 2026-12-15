package packagemanager

import (
	"errors"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command/commandtest"
)

func errorMessage(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}

func TestAptName(test *testing.T) {
	if got := NewApt(nil).Name(); got != "apt" {
		test.Errorf("Name() = %q, want %q", got, "apt")
	}
}

func TestAptInstall(test *testing.T) {
	test.Run("runs apt-get install as root with every package", func(test *testing.T) {
		sudoLogPath := commandtest.InstallPassthroughSudo(test)
		logPath := commandtest.InstallFakeCommand(test, "apt-get", 0)

		err := NewApt(nil).Install("caddy", "mkcert")
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, logPath), []string{"-o DPkg::Lock::Timeout=60 install -y caddy mkcert"}; !reflect.DeepEqual(got, want) {
			test.Errorf("apt-get calls = %v, want %v", got, want)
		}

		wantSudoCalls := []string{"env DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=60 install -y caddy mkcert"}
		if got := commandtest.ReadCalls(test, sudoLogPath); !reflect.DeepEqual(got, wantSudoCalls) {
			test.Errorf("sudo calls = %v, want %v", got, wantSudoCalls)
		}
	})

	test.Run("returns exit error when apt-get fails", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		commandtest.InstallFakeCommand(test, "apt-get", 100)

		var exitError *exec.ExitError
		if err := NewApt(nil).Install("caddy"); !errors.As(err, &exitError) || exitError.ExitCode() != 100 {
			test.Errorf("error = %v, want exit status 100", err)
		}
	})
}

func TestAptUpdate(test *testing.T) {
	test.Run("runs noninteractive apt-get update as root with lock timeout", func(test *testing.T) {
		sudoLogPath := commandtest.InstallPassthroughSudo(test)
		logPath := commandtest.InstallFakeCommand(test, "apt-get", 0)

		if err := NewApt(nil).Update(); err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, logPath), []string{"-o DPkg::Lock::Timeout=60 update"}; !reflect.DeepEqual(got, want) {
			test.Errorf("apt-get calls = %v, want %v", got, want)
		}

		wantSudoCalls := []string{"env DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=60 update"}
		if got := commandtest.ReadCalls(test, sudoLogPath); !reflect.DeepEqual(got, wantSudoCalls) {
			test.Errorf("sudo calls = %v, want %v", got, wantSudoCalls)
		}
	})

	test.Run("returns exit error when apt-get fails", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		commandtest.InstallFakeCommand(test, "apt-get", 100)

		var exitError *exec.ExitError
		if err := NewApt(nil).Update(); !errors.As(err, &exitError) || exitError.ExitCode() != 100 {
			test.Errorf("error = %v, want exit status 100", err)
		}
	})
}

func TestAptIsInstalled(test *testing.T) {
	testCases := []struct {
		name     string
		output   string
		exitCode int
		want     bool
	}{
		{name: "returns true when package is installed", output: "install ok installed", want: true},
		{name: "returns true when installed package is on hold", output: "hold ok installed", want: true},
		{name: "returns true when installed package is marked for removal", output: "deinstall ok installed", want: true},
		{name: "returns false when only config files remain", output: "deinstall ok config-files", want: false},
		{name: "returns false when package is selected but not installed", output: "install ok not-installed", want: false},
		{name: "returns false when output is empty", output: "", want: false},
		{name: "returns false when dpkg-query does not know the package", exitCode: 1, want: false},
		{name: "returns false when dpkg-query fails with installed output", output: "install ok installed", exitCode: 1, want: false},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			logPath := commandtest.InstallFakeCommandWithOutput(test, "dpkg-query", testCase.output, testCase.exitCode)

			if got := NewApt(nil).IsInstalled("caddy"); got != testCase.want {
				test.Errorf("IsInstalled() = %v, want %v", got, testCase.want)
			}

			if got, want := commandtest.ReadCalls(test, logPath), []string{"-W -f=${Status} caddy"}; !reflect.DeepEqual(got, want) {
				test.Errorf("dpkg-query calls = %v, want %v", got, want)
			}
		})
	}

	test.Run("returns false when dpkg-query is missing", func(test *testing.T) {
		test.Setenv("PATH", test.TempDir())

		if NewApt(nil).IsInstalled("caddy") {
			test.Error("IsInstalled() = true, want false")
		}
	})
}

const repositoryKey = "-----BEGIN PGP PUBLIC KEY BLOCK-----\nfake\n-----END PGP PUBLIC KEY BLOCK-----\n"

const (
	keyPath    = "/etc/apt/keyrings/static-php86.asc"
	sourcePath = "/etc/apt/sources.list.d/static-php86.list"
)

type addRepositoryFakes struct {
	installLogPath   string
	teeLogPath       string
	captureDirectory string
	aptGetLogPath    string
}

type fakeDownloader struct {
	body []byte
	err  error
	urls []string
}

func (downloader *fakeDownloader) Download(url string) ([]byte, error) {
	downloader.urls = append(downloader.urls, url)

	return downloader.body, downloader.err
}

var repository = Repository{
	Name:      "static-php86",
	KeyURL:    "https://pkg.example.com/repository.key",
	URL:       "https://pkg.example.com/debian",
	Suite:     "php-zts",
	Component: "main",
}

func installAddRepositoryFakes(test *testing.T, installExitCode int, failingTeePath string, aptGetExitCode int) addRepositoryFakes {
	test.Helper()

	commandtest.InstallPassthroughSudo(test)
	teeLogPath, captureDirectory := commandtest.InstallFakeTee(test, failingTeePath)

	return addRepositoryFakes{
		installLogPath:   commandtest.InstallFakeCommand(test, "install", installExitCode),
		teeLogPath:       teeLogPath,
		captureDirectory: captureDirectory,
		aptGetLogPath:    commandtest.InstallFakeCommand(test, "apt-get", aptGetExitCode),
	}
}

func TestAptAddRepository(test *testing.T) {
	wantSourceLine := "deb [signed-by=" + keyPath + "] https://pkg.example.com/debian php-zts main\n"

	test.Run("downloads key, writes source and updates package list as root", func(test *testing.T) {
		fakes := installAddRepositoryFakes(test, 0, "", 0)
		downloader := &fakeDownloader{body: []byte(repositoryKey)}

		err := NewApt(downloader).AddRepository(repository)
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := downloader.urls, []string{repository.KeyURL}; !reflect.DeepEqual(got, want) {
			test.Errorf("downloaded urls = %v, want %v", got, want)
		}

		if got, want := commandtest.ReadCalls(test, fakes.installLogPath), []string{"-d -m 0755 /etc/apt/keyrings"}; !reflect.DeepEqual(got, want) {
			test.Errorf("install calls = %v, want %v", got, want)
		}

		if got, want := commandtest.ReadCalls(test, fakes.teeLogPath), []string{keyPath, sourcePath}; !reflect.DeepEqual(got, want) {
			test.Errorf("tee calls = %v, want %v", got, want)
		}

		if got := commandtest.ReadCaptured(test, fakes.captureDirectory, filepath.Base(keyPath)); got != repositoryKey {
			test.Errorf("written key = %q, want %q", got, repositoryKey)
		}

		if got := commandtest.ReadCaptured(test, fakes.captureDirectory, filepath.Base(sourcePath)); got != wantSourceLine {
			test.Errorf("written source = %q, want %q", got, wantSourceLine)
		}

		if got, want := commandtest.ReadCalls(test, fakes.aptGetLogPath), []string{"-o DPkg::Lock::Timeout=60 update"}; !reflect.DeepEqual(got, want) {
			test.Errorf("apt-get calls = %v, want %v", got, want)
		}
	})

	test.Run("returns download error unchanged without changing system", func(test *testing.T) {
		fakes := installAddRepositoryFakes(test, 0, "", 0)
		downloadError := errors.New("download from https://pkg.example.com/repository.key with status 404 Not Found")

		err := NewApt(&fakeDownloader{err: downloadError}).AddRepository(repository)

		if err != downloadError {
			test.Errorf("error = %v, want unchanged %v", err, downloadError)
		}

		commandtest.AssertNoCalls(test, fakes.installLogPath)
		commandtest.AssertNoCalls(test, fakes.teeLogPath)
		commandtest.AssertNoCalls(test, fakes.aptGetLogPath)
	})

	stepTestCases := []struct {
		name             string
		installExitCode  int
		failingTeePath   string
		aptGetExitCode   int
		wantTeeCalls     []string
		wantAptGetCalled bool
		wantErrorMessage string
	}{
		{
			name:             "returns keyring directory error without writing files",
			installExitCode:  1,
			wantErrorMessage: "create keyring directory: exit status 1",
		},
		{
			name:             "returns key write error without writing source",
			failingTeePath:   keyPath,
			wantTeeCalls:     []string{keyPath},
			wantErrorMessage: "write repository key: write file: exit status 1",
		},
		{
			name:             "returns source write error without updating package list",
			failingTeePath:   sourcePath,
			wantTeeCalls:     []string{keyPath, sourcePath},
			wantErrorMessage: "write repository line: write file: exit status 1",
		},
		{
			name:             "returns update error with context",
			aptGetExitCode:   100,
			wantTeeCalls:     []string{keyPath, sourcePath},
			wantAptGetCalled: true,
			wantErrorMessage: "update package list: exit status 100",
		},
	}

	for _, testCase := range stepTestCases {
		test.Run(testCase.name, func(test *testing.T) {
			fakes := installAddRepositoryFakes(test, testCase.installExitCode, testCase.failingTeePath, testCase.aptGetExitCode)

			err := NewApt(&fakeDownloader{body: []byte(repositoryKey)}).AddRepository(repository)

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}

			if testCase.wantTeeCalls == nil {
				commandtest.AssertNoCalls(test, fakes.teeLogPath)
			}

			if testCase.wantTeeCalls != nil && !reflect.DeepEqual(commandtest.ReadCalls(test, fakes.teeLogPath), testCase.wantTeeCalls) {
				test.Errorf("tee calls = %v, want %v", commandtest.ReadCalls(test, fakes.teeLogPath), testCase.wantTeeCalls)
			}

			if !testCase.wantAptGetCalled {
				commandtest.AssertNoCalls(test, fakes.aptGetLogPath)
			}
		})
	}
}

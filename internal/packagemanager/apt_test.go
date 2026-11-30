package packagemanager

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var _ Manager = (*Apt)(nil)

func TestAptName(test *testing.T) {
	if got := NewApt().Name(); got != "apt" {
		test.Errorf("Name() = %q, want %q", got, "apt")
	}
}

func TestAptIsRootRequired(test *testing.T) {
	if !NewApt().IsRootRequired() {
		test.Error("IsRootRequired() = false, want true")
	}
}

func TestAptInstall(test *testing.T) {
	test.Run("runs apt-get install through sudo when not root", func(test *testing.T) {
		stubEffectiveUserID(test, 1000)
		logPath := installFakeCommand(test, "sudo", 0)

		if err := NewApt().Install("caddy", "mkcert"); err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := readCalls(test, logPath), []string{"apt-get install -y caddy mkcert"}; !reflect.DeepEqual(got, want) {
			test.Errorf("sudo calls = %v, want %v", got, want)
		}
	})

	test.Run("runs apt-get install directly when root", func(test *testing.T) {
		stubEffectiveUserID(test, 0)
		installFakeCommand(test, "sudo", 1)
		logPath := installFakeCommand(test, "apt-get", 0)

		if err := NewApt().Install("caddy"); err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := readCalls(test, logPath), []string{"install -y caddy"}; !reflect.DeepEqual(got, want) {
			test.Errorf("apt-get calls = %v, want %v", got, want)
		}
	})

	test.Run("returns exit error when apt-get fails", func(test *testing.T) {
		stubEffectiveUserID(test, 0)
		installFakeCommand(test, "apt-get", 100)

		var exitError *exec.ExitError
		if err := NewApt().Install("caddy"); !errors.As(err, &exitError) || exitError.ExitCode() != 100 {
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
			logPath := installFakeCommandWithOutput(test, "dpkg-query", testCase.output, testCase.exitCode)

			if got := NewApt().IsInstalled("caddy"); got != testCase.want {
				test.Errorf("IsInstalled() = %v, want %v", got, testCase.want)
			}

			if got, want := readCalls(test, logPath), []string{"-W -f=${Status} caddy"}; !reflect.DeepEqual(got, want) {
				test.Errorf("dpkg-query calls = %v, want %v", got, want)
			}
		})
	}

	test.Run("returns false when dpkg-query is missing", func(test *testing.T) {
		test.Setenv("PATH", test.TempDir())

		if NewApt().IsInstalled("caddy") {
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

func newKeyServer(test *testing.T, handler http.HandlerFunc) *httptest.Server {
	test.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("/repository.key", handler)

	server := httptest.NewServer(mux)
	test.Cleanup(server.Close)

	return server
}

func serveRepositoryKey(writer http.ResponseWriter, request *http.Request) {
	io.WriteString(writer, repositoryKey)
}

func repositoryFor(server *httptest.Server) Repository {
	return Repository{
		Name:      "static-php86",
		KeyURL:    server.URL + "/repository.key",
		URL:       "https://pkg.example.com/debian",
		Suite:     "php-zts",
		Component: "main",
	}
}

func installAddRepositoryFakes(test *testing.T, installExitCode int, failingTeePath string, aptGetExitCode int) addRepositoryFakes {
	test.Helper()

	teeLogPath, captureDirectory := installFakeTee(test, failingTeePath)

	return addRepositoryFakes{
		installLogPath:   installFakeCommand(test, "install", installExitCode),
		teeLogPath:       teeLogPath,
		captureDirectory: captureDirectory,
		aptGetLogPath:    installFakeCommand(test, "apt-get", aptGetExitCode),
	}
}

func TestAptAddRepository(test *testing.T) {
	wantSourceLine := "deb [signed-by=" + keyPath + "] https://pkg.example.com/debian php-zts main\n"

	test.Run("downloads key, writes source and updates package list when root", func(test *testing.T) {
		stubEffectiveUserID(test, 0)
		installFakeCommand(test, "sudo", 1)
		fakes := installAddRepositoryFakes(test, 0, "", 0)
		server := newKeyServer(test, serveRepositoryKey)

		if err := NewApt().AddRepository(repositoryFor(server)); err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := readCalls(test, fakes.installLogPath), []string{"-d -m 0755 /etc/apt/keyrings"}; !reflect.DeepEqual(got, want) {
			test.Errorf("install calls = %v, want %v", got, want)
		}

		if got, want := readCalls(test, fakes.teeLogPath), []string{keyPath, sourcePath}; !reflect.DeepEqual(got, want) {
			test.Errorf("tee calls = %v, want %v", got, want)
		}

		if got := readCaptured(test, fakes.captureDirectory, filepath.Base(keyPath)); got != repositoryKey {
			test.Errorf("written key = %q, want %q", got, repositoryKey)
		}

		if got := readCaptured(test, fakes.captureDirectory, filepath.Base(sourcePath)); got != wantSourceLine {
			test.Errorf("written source = %q, want %q", got, wantSourceLine)
		}

		if got, want := readCalls(test, fakes.aptGetLogPath), []string{"update"}; !reflect.DeepEqual(got, want) {
			test.Errorf("apt-get calls = %v, want %v", got, want)
		}
	})

	test.Run("runs every system change through sudo when not root", func(test *testing.T) {
		stubEffectiveUserID(test, 1000)
		fakes := installAddRepositoryFakes(test, 0, "", 0)
		sudoLogPath := installPassthroughSudo(test)
		server := newKeyServer(test, serveRepositoryKey)

		if err := NewApt().AddRepository(repositoryFor(server)); err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		wantCalls := []string{
			"install -d -m 0755 /etc/apt/keyrings",
			"tee " + keyPath,
			"tee " + sourcePath,
			"apt-get update",
		}
		if got := readCalls(test, sudoLogPath); !reflect.DeepEqual(got, wantCalls) {
			test.Errorf("sudo calls = %v, want %v", got, wantCalls)
		}

		if got := readCaptured(test, fakes.captureDirectory, filepath.Base(sourcePath)); got != wantSourceLine {
			test.Errorf("written source = %q, want %q", got, wantSourceLine)
		}
	})

	downloadTestCases := []struct {
		name             string
		handler          http.HandlerFunc
		wantErrorMessage string
	}{
		{
			name: "returns status error without changing system when key is not found",
			handler: func(writer http.ResponseWriter, request *http.Request) {
				writer.WriteHeader(http.StatusNotFound)
			},
			wantErrorMessage: "download repository key with status 404",
		},
		{
			name: "returns read error without changing system when download is interrupted",
			handler: func(writer http.ResponseWriter, request *http.Request) {
				writer.Header().Set("Content-Length", "1000")
				io.WriteString(writer, repositoryKey)
			},
			wantErrorMessage: "read repository key: unexpected EOF",
		},
	}

	for _, testCase := range downloadTestCases {
		test.Run(testCase.name, func(test *testing.T) {
			stubEffectiveUserID(test, 0)
			fakes := installAddRepositoryFakes(test, 0, "", 0)
			server := newKeyServer(test, testCase.handler)

			err := NewApt().AddRepository(repositoryFor(server))

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}

			assertNoCalls(test, fakes.installLogPath)
			assertNoCalls(test, fakes.teeLogPath)
			assertNoCalls(test, fakes.aptGetLogPath)
		})
	}

	test.Run("returns request error without changing system when server is unreachable", func(test *testing.T) {
		stubEffectiveUserID(test, 0)
		fakes := installAddRepositoryFakes(test, 0, "", 0)
		server := httptest.NewServer(http.NotFoundHandler())
		server.Close()

		err := NewApt().AddRepository(repositoryFor(server))

		if !strings.HasPrefix(errorMessage(err), "download repository key: ") {
			test.Errorf("error = %q, want download repository key error", errorMessage(err))
		}

		assertNoCalls(test, fakes.installLogPath)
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
			wantErrorMessage: "write repository key: exit status 1",
		},
		{
			name:             "returns source write error without updating package list",
			failingTeePath:   sourcePath,
			wantTeeCalls:     []string{keyPath, sourcePath},
			wantErrorMessage: "write repository line: exit status 1",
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
			stubEffectiveUserID(test, 0)
			fakes := installAddRepositoryFakes(test, testCase.installExitCode, testCase.failingTeePath, testCase.aptGetExitCode)
			server := newKeyServer(test, serveRepositoryKey)

			err := NewApt().AddRepository(repositoryFor(server))

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}

			if testCase.wantTeeCalls == nil {
				assertNoCalls(test, fakes.teeLogPath)
			}

			if testCase.wantTeeCalls != nil && !reflect.DeepEqual(readCalls(test, fakes.teeLogPath), testCase.wantTeeCalls) {
				test.Errorf("tee calls = %v, want %v", readCalls(test, fakes.teeLogPath), testCase.wantTeeCalls)
			}

			if !testCase.wantAptGetCalled {
				assertNoCalls(test, fakes.aptGetLogPath)
			}
		})
	}
}

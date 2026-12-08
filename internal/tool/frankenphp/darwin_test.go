package frankenphp

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command/commandtest"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/packagemanager"
)

var _ Brew = (*packagemanager.Brew)(nil)

type fakeBrew struct {
	prefix                  string
	prefixError             error
	installed               bool
	trustError              error
	installWithoutLinkError error
	installError            error
	linkError               error
	stopError               error
	startError              error
	calls                   []string
}

func (brew *fakeBrew) IsInstalled(packageName string) bool {
	brew.calls = append(brew.calls, "is installed: "+packageName)

	return brew.installed
}

func (brew *fakeBrew) Trust(formulas ...string) error {
	brew.calls = append(brew.calls, "trust: "+strings.Join(formulas, " "))

	return brew.trustError
}

func (brew *fakeBrew) InstallWithoutLink(packages ...string) error {
	brew.calls = append(brew.calls, "install without link: "+strings.Join(packages, " "))

	return brew.installWithoutLinkError
}

func (brew *fakeBrew) Install(packages ...string) error {
	brew.calls = append(brew.calls, "install: "+strings.Join(packages, " "))

	return brew.installError
}

func (brew *fakeBrew) Link(formula string) error {
	brew.calls = append(brew.calls, "link: "+formula)

	return brew.linkError
}

func (brew *fakeBrew) Prefix() (string, error) {
	return brew.prefix, brew.prefixError
}

func (brew *fakeBrew) StopService(service string) error {
	brew.calls = append(brew.calls, "stop service: "+service)

	return brew.stopError
}

func (brew *fakeBrew) StartService(service string) error {
	brew.calls = append(brew.calls, "start service: "+service)

	return brew.startError
}

func newTestDarwin(test *testing.T, brew *fakeBrew) *Darwin {
	test.Helper()

	brew.prefix = test.TempDir()

	err := os.Mkdir(filepath.Join(brew.prefix, "etc"), 0o755)
	if err != nil {
		test.Fatal(err)
	}

	darwin, err := NewDarwin(brew, filepath.Join(test.TempDir(), ".config", "devhosts", "sites"))
	if err != nil {
		test.Fatal(err)
	}

	return darwin
}

func readFile(test *testing.T, path string) string {
	test.Helper()

	content, err := os.ReadFile(path)
	if err != nil {
		test.Fatal(err)
	}

	return string(content)
}

func assertNotExists(test *testing.T, path string) {
	test.Helper()

	_, err := os.Stat(path)
	if !errors.Is(err, fs.ErrNotExist) {
		test.Errorf("%s exists, want not created: %v", path, err)
	}
}

func errorMessage(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}

func TestNewDarwin(test *testing.T) {
	test.Run("builds caddyfile path inside brew prefix and keeps given sites directory", func(test *testing.T) {
		brew := &fakeBrew{prefix: "/opt/homebrew"}

		darwin, err := NewDarwin(brew, "/Users/me/.config/devhosts/sites")
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		want := Darwin{
			brew:           brew,
			caddyfilePath:  "/opt/homebrew/etc/Caddyfile",
			sitesDirectory: "/Users/me/.config/devhosts/sites",
		}
		if *darwin != want {
			test.Errorf("darwin = %+v, want %+v", *darwin, want)
		}
	})

	test.Run("returns prefix error without darwin", func(test *testing.T) {
		prefixError := errors.New("get brew prefix: exit status 1")

		darwin, err := NewDarwin(&fakeBrew{prefixError: prefixError}, "/sites")

		if !errors.Is(err, prefixError) {
			test.Errorf("error = %v, want %v", err, prefixError)
		}

		if darwin != nil {
			test.Errorf("darwin = %+v, want nil", darwin)
		}
	})
}

func TestDarwinInstall(test *testing.T) {
	trustError := errors.New("trust failed")
	installWithoutLinkError := errors.New("php-zts failed")
	installError := errors.New("frankenphp failed")
	linkError := errors.New("link failed")

	isInstalledCall := "is installed: dunglas/frankenphp/frankenphp"
	trustCall := "trust: shivammathur/php/php-zts dunglas/frankenphp/frankenphp"
	installWithoutLinkCall := "install without link: shivammathur/php/php-zts"
	installCall := "install: dunglas/frankenphp/frankenphp"
	linkCall := "link: shivammathur/php/php-zts"

	testCases := []struct {
		name             string
		brew             *fakeBrew
		phpInPath        bool
		wantCalls        []string
		wantError        error
		wantErrorMessage string
	}{
		{
			name:      "trusts formulas and installs php-zts without link before frankenphp",
			brew:      &fakeBrew{},
			phpInPath: true,
			wantCalls: []string{isInstalledCall, trustCall, installWithoutLinkCall, installCall},
		},
		{
			name:      "links php-zts after installing frankenphp when php is missing",
			brew:      &fakeBrew{},
			wantCalls: []string{isInstalledCall, trustCall, installWithoutLinkCall, installCall, linkCall},
		},
		{
			name:      "skips every step when frankenphp is installed and php is in path",
			brew:      &fakeBrew{installed: true},
			phpInPath: true,
			wantCalls: []string{isInstalledCall},
		},
		{
			name:      "links php-zts when frankenphp is already installed but php is missing",
			brew:      &fakeBrew{installed: true},
			wantCalls: []string{isInstalledCall, linkCall},
		},
		{
			name:             "returns link error with context",
			brew:             &fakeBrew{installed: true, linkError: linkError},
			wantCalls:        []string{isInstalledCall, linkCall},
			wantError:        linkError,
			wantErrorMessage: "link php-zts: link failed",
		},
		{
			name:             "returns trust error with context without installing or linking",
			brew:             &fakeBrew{trustError: trustError},
			wantCalls:        []string{isInstalledCall, trustCall},
			wantError:        trustError,
			wantErrorMessage: "trust formulas: trust failed",
		},
		{
			name:             "returns php-zts error with context without installing frankenphp or linking",
			brew:             &fakeBrew{installWithoutLinkError: installWithoutLinkError},
			wantCalls:        []string{isInstalledCall, trustCall, installWithoutLinkCall},
			wantError:        installWithoutLinkError,
			wantErrorMessage: "install php-zts: php-zts failed",
		},
		{
			name:             "returns frankenphp error without extra context and without linking",
			brew:             &fakeBrew{installError: installError},
			wantCalls:        []string{isInstalledCall, trustCall, installWithoutLinkCall, installCall},
			wantError:        installError,
			wantErrorMessage: "frankenphp failed",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Setenv("PATH", test.TempDir())

			if testCase.phpInPath {
				commandtest.InstallFakeCommand(test, "php", 0)
			}

			err := (&Darwin{brew: testCase.brew}).Install()

			if !errors.Is(err, testCase.wantError) {
				test.Errorf("error = %v, want %v", err, testCase.wantError)
			}

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}

			if !reflect.DeepEqual(testCase.brew.calls, testCase.wantCalls) {
				test.Errorf("calls = %q, want %q", testCase.brew.calls, testCase.wantCalls)
			}
		})
	}
}

func TestDarwinInstallNSS(test *testing.T) {
	installError := errors.New("nss failed")

	testCases := []struct {
		name             string
		brew             *fakeBrew
		wantCalls        []string
		wantError        error
		wantErrorMessage string
	}{
		{
			name:      "installs nss when missing",
			brew:      &fakeBrew{},
			wantCalls: []string{"is installed: nss", "install: nss"},
		},
		{
			name:      "skips nss install when already installed",
			brew:      &fakeBrew{installed: true},
			wantCalls: []string{"is installed: nss"},
		},
		{
			name:             "returns nss install error with context",
			brew:             &fakeBrew{installError: installError},
			wantCalls:        []string{"is installed: nss", "install: nss"},
			wantError:        installError,
			wantErrorMessage: "install nss: nss failed",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			err := (&Darwin{brew: testCase.brew}).installNSS()

			if !errors.Is(err, testCase.wantError) {
				test.Errorf("error = %v, want %v", err, testCase.wantError)
			}

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}

			if !reflect.DeepEqual(testCase.brew.calls, testCase.wantCalls) {
				test.Errorf("calls = %q, want %q", testCase.brew.calls, testCase.wantCalls)
			}
		})
	}
}

func TestDarwinMakeSitesDirectory(test *testing.T) {
	test.Run("creates nested sites directory", func(test *testing.T) {
		sitesDirectory := filepath.Join(test.TempDir(), ".config", "devhosts", "sites")

		err := (&Darwin{sitesDirectory: sitesDirectory}).makeSitesDirectory()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		info, err := os.Stat(sitesDirectory)
		if err != nil {
			test.Fatal(err)
		}

		if !info.IsDir() {
			test.Errorf("%s is not a directory", sitesDirectory)
		}

		if info.Mode().Perm() != 0o755 {
			test.Errorf("permissions = %o, want 755", info.Mode().Perm())
		}
	})

	test.Run("keeps existing sites directory and its sites", func(test *testing.T) {
		sitesDirectory := test.TempDir()
		sitePath := filepath.Join(sitesDirectory, "myapp.caddyfile")

		err := os.WriteFile(sitePath, []byte("http://myapp.test {}\n"), 0o644)
		if err != nil {
			test.Fatal(err)
		}

		err = (&Darwin{sitesDirectory: sitesDirectory}).makeSitesDirectory()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := readFile(test, sitePath), "http://myapp.test {}\n"; got != want {
			test.Errorf("site = %q, want %q", got, want)
		}
	})

	test.Run("returns error with context when a file blocks the path", func(test *testing.T) {
		blockingFile := filepath.Join(test.TempDir(), "devhosts")

		err := os.WriteFile(blockingFile, nil, 0o644)
		if err != nil {
			test.Fatal(err)
		}

		err = (&Darwin{sitesDirectory: filepath.Join(blockingFile, "sites")}).makeSitesDirectory()

		if !strings.HasPrefix(errorMessage(err), "create sites directory: ") {
			test.Errorf("error = %q, want create sites directory context", errorMessage(err))
		}
	})
}

func TestDarwinWriteCaddyfile(test *testing.T) {
	test.Run("writes global frankenphp block importing every site file", func(test *testing.T) {
		caddyfilePath := filepath.Join(test.TempDir(), "Caddyfile")
		darwin := &Darwin{caddyfilePath: caddyfilePath, sitesDirectory: "/Users/me/.config/devhosts/sites"}

		err := darwin.writeCaddyfile()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		want := "{\n" +
			"\tfrankenphp\n" +
			"}\n" +
			"\n" +
			"import \"/Users/me/.config/devhosts/sites/*.caddyfile\"\n"
		if got := readFile(test, caddyfilePath); got != want {
			test.Errorf("caddyfile = %q, want %q", got, want)
		}
	})

	test.Run("quotes sites directory with spaces", func(test *testing.T) {
		caddyfilePath := filepath.Join(test.TempDir(), "Caddyfile")
		darwin := &Darwin{caddyfilePath: caddyfilePath, sitesDirectory: "/Users/John Doe/.config/devhosts/sites"}

		err := darwin.writeCaddyfile()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		want := `import "/Users/John Doe/.config/devhosts/sites/*.caddyfile"`
		if got := readFile(test, caddyfilePath); !strings.Contains(got, want) {
			test.Errorf("caddyfile = %q, want line %q", got, want)
		}
	})

	test.Run("overwrites existing caddyfile", func(test *testing.T) {
		caddyfilePath := filepath.Join(test.TempDir(), "Caddyfile")

		err := os.WriteFile(caddyfilePath, []byte("old config that is much longer than the new one\n"), 0o644)
		if err != nil {
			test.Fatal(err)
		}

		err = (&Darwin{caddyfilePath: caddyfilePath, sitesDirectory: "/sites"}).writeCaddyfile()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		want := "{\n\tfrankenphp\n}\n\nimport \"/sites/*.caddyfile\"\n"
		if got := readFile(test, caddyfilePath); got != want {
			test.Errorf("caddyfile = %q, want %q", got, want)
		}
	})

	test.Run("returns error with context when directory is missing", func(test *testing.T) {
		caddyfilePath := filepath.Join(test.TempDir(), "missing", "Caddyfile")

		err := (&Darwin{caddyfilePath: caddyfilePath, sitesDirectory: "/sites"}).writeCaddyfile()

		if !errors.Is(err, fs.ErrNotExist) {
			test.Errorf("error = %v, want %v", err, fs.ErrNotExist)
		}

		if !strings.HasPrefix(errorMessage(err), "write caddyfile: ") {
			test.Errorf("error = %q, want write caddyfile context", errorMessage(err))
		}
	})
}

func TestDarwinValidateCaddyfile(test *testing.T) {
	test.Run("validates caddyfile with frankenphp", func(test *testing.T) {
		frankenphpLogPath := commandtest.InstallFakeCommand(test, "frankenphp", 0)

		err := (&Darwin{caddyfilePath: "/opt/homebrew/etc/Caddyfile"}).validateCaddyfile()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		want := []string{"validate --config /opt/homebrew/etc/Caddyfile"}
		if got := commandtest.ReadCalls(test, frankenphpLogPath); !reflect.DeepEqual(got, want) {
			test.Errorf("frankenphp calls = %q, want %q", got, want)
		}
	})

	test.Run("returns validation error with context", func(test *testing.T) {
		commandtest.InstallFakeCommand(test, "frankenphp", 1)

		err := (&Darwin{caddyfilePath: "/opt/homebrew/etc/Caddyfile"}).validateCaddyfile()

		if wantErrorMessage := "validate caddyfile: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})
}

func TestDarwinServiceSteps(test *testing.T) {
	serviceError := errors.New("exit status 1")

	testCases := []struct {
		name             string
		step             func(darwin *Darwin) error
		brew             *fakeBrew
		wantCalls        []string
		wantError        error
		wantErrorMessage string
	}{
		{
			name:      "stops frankenphp brew service",
			step:      (*Darwin).stopFrankenPHP,
			brew:      &fakeBrew{},
			wantCalls: []string{"stop service: dunglas/frankenphp/frankenphp"},
		},
		{
			name:             "returns stop error with context",
			step:             (*Darwin).stopFrankenPHP,
			brew:             &fakeBrew{stopError: serviceError},
			wantCalls:        []string{"stop service: dunglas/frankenphp/frankenphp"},
			wantError:        serviceError,
			wantErrorMessage: "stop frankenphp: exit status 1",
		},
		{
			name:      "starts frankenphp brew service",
			step:      (*Darwin).startFrankenPHP,
			brew:      &fakeBrew{},
			wantCalls: []string{"start service: dunglas/frankenphp/frankenphp"},
		},
		{
			name:             "returns start error with context",
			step:             (*Darwin).startFrankenPHP,
			brew:             &fakeBrew{startError: serviceError},
			wantCalls:        []string{"start service: dunglas/frankenphp/frankenphp"},
			wantError:        serviceError,
			wantErrorMessage: "start frankenphp: exit status 1",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			err := testCase.step(&Darwin{brew: testCase.brew})

			if !errors.Is(err, testCase.wantError) {
				test.Errorf("error = %v, want %v", err, testCase.wantError)
			}

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}

			if !reflect.DeepEqual(testCase.brew.calls, testCase.wantCalls) {
				test.Errorf("calls = %q, want %q", testCase.brew.calls, testCase.wantCalls)
			}
		})
	}
}

func TestDarwinConfigure(test *testing.T) {
	test.Run("runs every step before port check in order", func(test *testing.T) {
		brew := &fakeBrew{stopError: errors.New("stop before port check")}
		darwin := newTestDarwin(test, brew)
		frankenphpLogPath := commandtest.InstallFakeCommand(test, "frankenphp", 0)

		err := darwin.Configure()

		if wantErrorMessage := "stop frankenphp: stop before port check"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}

		wantCalls := []string{"is installed: nss", "install: nss", "stop service: dunglas/frankenphp/frankenphp"}
		if !reflect.DeepEqual(brew.calls, wantCalls) {
			test.Errorf("brew calls = %q, want %q", brew.calls, wantCalls)
		}

		if _, err := os.Stat(darwin.sitesDirectory); err != nil {
			test.Errorf("sites directory missing: %v", err)
		}

		wantImport := `import "` + darwin.sitesDirectory + `/*.caddyfile"`
		if got := readFile(test, darwin.caddyfilePath); !strings.Contains(got, wantImport) {
			test.Errorf("caddyfile = %q, want line %q", got, wantImport)
		}

		wantValidation := []string{"validate --config " + darwin.caddyfilePath}
		if got := commandtest.ReadCalls(test, frankenphpLogPath); !reflect.DeepEqual(got, wantValidation) {
			test.Errorf("frankenphp calls = %q, want %q", got, wantValidation)
		}
	})

	test.Run("stops at nss error without touching anything else", func(test *testing.T) {
		installError := errors.New("nss failed")
		brew := &fakeBrew{installError: installError}
		darwin := newTestDarwin(test, brew)
		frankenphpLogPath := commandtest.InstallFakeCommand(test, "frankenphp", 0)

		if err := darwin.Configure(); !errors.Is(err, installError) {
			test.Errorf("error = %v, want %v", err, installError)
		}

		assertNotExists(test, darwin.sitesDirectory)
		assertNotExists(test, darwin.caddyfilePath)
		commandtest.AssertNoCalls(test, frankenphpLogPath)

		if want := []string{"is installed: nss", "install: nss"}; !reflect.DeepEqual(brew.calls, want) {
			test.Errorf("brew calls = %q, want %q", brew.calls, want)
		}
	})

	test.Run("creates sites directory before failing to write caddyfile", func(test *testing.T) {
		brew := &fakeBrew{installed: true}
		darwin := newTestDarwin(test, brew)
		frankenphpLogPath := commandtest.InstallFakeCommand(test, "frankenphp", 0)

		err := os.Remove(filepath.Dir(darwin.caddyfilePath))
		if err != nil {
			test.Fatal(err)
		}

		err = darwin.Configure()

		if !strings.HasPrefix(errorMessage(err), "write caddyfile: ") {
			test.Errorf("error = %q, want write caddyfile context", errorMessage(err))
		}

		if _, err := os.Stat(darwin.sitesDirectory); err != nil {
			test.Errorf("sites directory missing: %v", err)
		}

		commandtest.AssertNoCalls(test, frankenphpLogPath)

		if want := []string{"is installed: nss"}; !reflect.DeepEqual(brew.calls, want) {
			test.Errorf("brew calls = %q, want %q", brew.calls, want)
		}
	})

	test.Run("stops at invalid caddyfile without touching the running service", func(test *testing.T) {
		brew := &fakeBrew{installed: true}
		darwin := newTestDarwin(test, brew)
		commandtest.InstallFakeCommand(test, "frankenphp", 1)

		err := darwin.Configure()

		if wantErrorMessage := "validate caddyfile: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}

		if want := []string{"is installed: nss"}; !reflect.DeepEqual(brew.calls, want) {
			test.Errorf("brew calls = %q, want %q", brew.calls, want)
		}
	})
}

func TestDarwinReload(test *testing.T) {
	test.Run("reloads frankenphp with main caddyfile", func(test *testing.T) {
		frankenphpLogPath := commandtest.InstallFakeCommand(test, "frankenphp", 0)

		err := (&Darwin{caddyfilePath: "/opt/homebrew/etc/Caddyfile"}).Reload()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		want := []string{"reload --config /opt/homebrew/etc/Caddyfile"}
		if got := commandtest.ReadCalls(test, frankenphpLogPath); !reflect.DeepEqual(got, want) {
			test.Errorf("frankenphp calls = %q, want %q", got, want)
		}
	})

	test.Run("returns reload error with context", func(test *testing.T) {
		commandtest.InstallFakeCommand(test, "frankenphp", 1)

		err := (&Darwin{caddyfilePath: "/opt/homebrew/etc/Caddyfile"}).Reload()

		if wantErrorMessage := "reload frankenphp: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})
}

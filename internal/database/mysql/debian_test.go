package mysql

import (
	"errors"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command/commandtest"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/httpclient"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/packagemanager"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/system"
)

var _ Apt = (*packagemanager.Apt)(nil)

var _ Systemd = (*system.Systemd)(nil)

var _ HTTPClient = (*httpclient.Client)(nil)

const (
	mariaDBInstalledCall  = "is installed: mariadb-server"
	mySQLInstalledCall    = "is installed: mysql-server"
	updateCall            = "update"
	addRepositoryCall     = "add repository: mysql-devhosts"
	installCall           = "install: mysql-server"
	ubuntuPackagesURL     = "https://repo.mysql.com/apt/ubuntu/dists/noble/mysql-8.4-lts/binary-amd64/Packages.gz"
	madisonCall           = "madison mysql-server"
	madisonOutput         = " mysql-server | 8.0.43-0ubuntu0.24.04.1 | http://archive.ubuntu.com/ubuntu noble-updates/main amd64 Packages\n"
	alterRootCall         = "-u root -e " + passwordlessRootStatement
	verifyRootAccessCall  = "-u root -e SELECT 1;"
	mySQLAdminPingCall    = "ping --silent"
	loopbackConfig        = "[mysqld]\nbind-address=127.0.0.1\nmysqlx-bind-address=127.0.0.1\n"
	unsupportedSystemText = "mysql is not supported on this system. you can install mariadb instead"
)

type fakeApt struct {
	installed          map[string]bool
	updateError        error
	addRepositoryError error
	installError       error
	repositories       []packagemanager.Repository
	calls              []string
}

func (apt *fakeApt) IsInstalled(packageName string) bool {
	apt.calls = append(apt.calls, "is installed: "+packageName)

	return apt.installed[packageName]
}

func (apt *fakeApt) Install(packages ...string) error {
	apt.calls = append(apt.calls, "install: "+strings.Join(packages, " "))

	return apt.installError
}

func (apt *fakeApt) AddRepository(repository packagemanager.Repository) error {
	apt.calls = append(apt.calls, "add repository: "+repository.Name)
	apt.repositories = append(apt.repositories, repository)

	return apt.addRepositoryError
}

func (apt *fakeApt) Update() error {
	apt.calls = append(apt.calls, updateCall)

	return apt.updateError
}

type fakeSystemd struct {
	enableError  error
	restartError error
	calls        []string
}

func (systemd *fakeSystemd) EnableService(service string) error {
	systemd.calls = append(systemd.calls, "enable: "+service)

	return systemd.enableError
}

func (systemd *fakeSystemd) RestartService(service string) error {
	systemd.calls = append(systemd.calls, "restart: "+service)

	return systemd.restartError
}

type fakeHTTPClient struct {
	exists      bool
	existsError error
	urls        []string
}

func (client *fakeHTTPClient) Exists(url string) (bool, error) {
	client.urls = append(client.urls, url)

	return client.exists, client.existsError
}

func errorMessage(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}

func newUbuntuDebian(apt *fakeApt, systemd *fakeSystemd, client *fakeHTTPClient) *Debian {
	return &Debian{
		repositoryURL: "https://repo.mysql.com/apt/ubuntu",
		codename:      "noble",
		architecture:  "amd64",
		apt:           apt,
		systemd:       systemd,
		httpClient:    client,
	}
}

func TestNewDebian(test *testing.T) {
	testCases := []struct {
		name              string
		osRelease         system.OSRelease
		wantRepositoryURL string
		wantCodename      string
	}{
		{
			name:              "uses ubuntu repository for ubuntu",
			osRelease:         system.OSRelease{ID: "ubuntu", IDLike: []string{"debian"}, VersionCodename: "noble", UbuntuCodename: "noble"},
			wantRepositoryURL: "https://repo.mysql.com/apt/ubuntu",
			wantCodename:      "noble",
		},
		{
			name:              "uses ubuntu repository for pop os",
			osRelease:         system.OSRelease{ID: "pop", IDLike: []string{"ubuntu", "debian"}, VersionCodename: "resolute", UbuntuCodename: "resolute"},
			wantRepositoryURL: "https://repo.mysql.com/apt/ubuntu",
			wantCodename:      "resolute",
		},
		{
			name:              "prefers ubuntu codename over version codename for linux mint",
			osRelease:         system.OSRelease{ID: "linuxmint", IDLike: []string{"ubuntu", "debian"}, VersionCodename: "zara", UbuntuCodename: "noble"},
			wantRepositoryURL: "https://repo.mysql.com/apt/ubuntu",
			wantCodename:      "noble",
		},
		{
			name:              "falls back to version codename for ubuntu family",
			osRelease:         system.OSRelease{ID: "ubuntu", VersionCodename: "noble"},
			wantRepositoryURL: "https://repo.mysql.com/apt/ubuntu",
			wantCodename:      "noble",
		},
		{
			name:              "uses debian repository for debian without id like",
			osRelease:         system.OSRelease{ID: "debian", VersionCodename: "trixie"},
			wantRepositoryURL: "https://repo.mysql.com/apt/debian",
			wantCodename:      "trixie",
		},
		{
			name:              "prefers debian codename over version codename for lmde",
			osRelease:         system.OSRelease{ID: "linuxmint", IDLike: []string{"debian"}, VersionCodename: "faye", DebianCodename: "bookworm"},
			wantRepositoryURL: "https://repo.mysql.com/apt/debian",
			wantCodename:      "bookworm",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			apt := &fakeApt{}
			systemd := &fakeSystemd{}
			client := &fakeHTTPClient{}

			debian, err := NewDebian(&testCase.osRelease, apt, systemd, client)
			if err != nil {
				test.Fatalf("unexpected error: %v", err)
			}

			want := Debian{
				repositoryURL: testCase.wantRepositoryURL,
				codename:      testCase.wantCodename,
				architecture:  runtime.GOARCH,
				apt:           apt,
				systemd:       systemd,
				httpClient:    client,
			}
			if *debian != want {
				test.Errorf("debian = %+v, want %+v", *debian, want)
			}
		})
	}
}

func TestNewDebianErrors(test *testing.T) {
	testCases := []struct {
		name             string
		osRelease        system.OSRelease
		wantErrorMessage string
	}{
		{
			name:             "rejects system outside debian family",
			osRelease:        system.OSRelease{ID: "arch"},
			wantErrorMessage: "unknown os-release arch",
		},
		{
			name:             "rejects ubuntu family without codename",
			osRelease:        system.OSRelease{ID: "ubuntu", IDLike: []string{"debian"}, DebianCodename: "trixie"},
			wantErrorMessage: "ubuntu codename not found for ubuntu",
		},
		{
			name:             "rejects debian family without codename",
			osRelease:        system.OSRelease{ID: "debian", UbuntuCodename: "noble"},
			wantErrorMessage: "debian codename not found for debian",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			debian, err := NewDebian(&testCase.osRelease, &fakeApt{}, &fakeSystemd{}, &fakeHTTPClient{})

			if debian != nil {
				test.Errorf("debian = %+v, want nil", *debian)
			}

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}
		})
	}

	test.Run("rejects missing os-release", func(test *testing.T) {
		debian, err := NewDebian(nil, &fakeApt{}, &fakeSystemd{}, &fakeHTTPClient{})

		if debian != nil {
			test.Errorf("debian = %+v, want nil", *debian)
		}

		if wantErrorMessage := "os-release is required"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})
}

func TestDebianInstallMySQLWhenMissing(test *testing.T) {
	updateError := errors.New("update failed")
	existsError := errors.New("head failed")
	addRepositoryError := errors.New("repository failed")
	installError := errors.New("install failed")

	testCases := []struct {
		name             string
		apt              *fakeApt
		client           *fakeHTTPClient
		madisonOutput    string
		madisonExitCode  int
		wantCalls        []string
		wantURLs         []string
		wantMadison      bool
		wantError        error
		wantErrorMessage string
	}{
		{
			name:      "adds external repository before updating package list",
			apt:       &fakeApt{},
			client:    &fakeHTTPClient{exists: true},
			wantCalls: []string{mariaDBInstalledCall, mySQLInstalledCall, addRepositoryCall, installCall},
			wantURLs:  []string{ubuntuPackagesURL},
		},
		{
			name:          "installs from distro without adding repository when external is unavailable",
			apt:           &fakeApt{},
			client:        &fakeHTTPClient{},
			madisonOutput: madisonOutput,
			wantCalls:     []string{mariaDBInstalledCall, mySQLInstalledCall, updateCall, installCall},
			wantURLs:      []string{ubuntuPackagesURL},
			wantMadison:   true,
		},
		{
			name:        "skips installation when mysql is already installed",
			apt:         &fakeApt{installed: map[string]bool{"mysql-server": true}},
			client:      &fakeHTTPClient{},
			wantCalls:   []string{mariaDBInstalledCall, mySQLInstalledCall},
			wantMadison: false,
		},
		{
			name:             "rejects installation when mariadb is installed",
			apt:              &fakeApt{installed: map[string]bool{"mariadb-server": true, "mysql-server": true}},
			client:           &fakeHTTPClient{},
			wantCalls:        []string{mariaDBInstalledCall},
			wantErrorMessage: "mariadb is already installed",
		},
		{
			name:             "rejects installation when no source has mysql",
			apt:              &fakeApt{},
			client:           &fakeHTTPClient{},
			wantCalls:        []string{mariaDBInstalledCall, mySQLInstalledCall, updateCall},
			wantURLs:         []string{ubuntuPackagesURL},
			wantMadison:      true,
			wantErrorMessage: unsupportedSystemText,
		},
		{
			name:             "returns external repository error unchanged before touching apt",
			apt:              &fakeApt{},
			client:           &fakeHTTPClient{existsError: existsError},
			madisonOutput:    madisonOutput,
			wantCalls:        []string{mariaDBInstalledCall, mySQLInstalledCall},
			wantURLs:         []string{ubuntuPackagesURL},
			wantError:        existsError,
			wantErrorMessage: "head failed",
		},
		{
			name:             "returns update error with context before checking distro",
			apt:              &fakeApt{updateError: updateError},
			client:           &fakeHTTPClient{},
			madisonOutput:    madisonOutput,
			wantCalls:        []string{mariaDBInstalledCall, mySQLInstalledCall, updateCall},
			wantURLs:         []string{ubuntuPackagesURL},
			wantError:        updateError,
			wantErrorMessage: "update package list: update failed",
		},
		{
			name:             "returns apt cache error with context",
			apt:              &fakeApt{},
			client:           &fakeHTTPClient{},
			madisonExitCode:  1,
			wantCalls:        []string{mariaDBInstalledCall, mySQLInstalledCall, updateCall},
			wantURLs:         []string{ubuntuPackagesURL},
			wantMadison:      true,
			wantErrorMessage: "verify mysql apt availability: exit status 1",
		},
		{
			name:             "returns repository error with context without installing",
			apt:              &fakeApt{addRepositoryError: addRepositoryError},
			client:           &fakeHTTPClient{exists: true},
			wantCalls:        []string{mariaDBInstalledCall, mySQLInstalledCall, addRepositoryCall},
			wantURLs:         []string{ubuntuPackagesURL},
			wantError:        addRepositoryError,
			wantErrorMessage: "add mysql repository: repository failed",
		},
		{
			name:             "returns install error with context from external repository",
			apt:              &fakeApt{installError: installError},
			client:           &fakeHTTPClient{exists: true},
			wantCalls:        []string{mariaDBInstalledCall, mySQLInstalledCall, addRepositoryCall, installCall},
			wantURLs:         []string{ubuntuPackagesURL},
			wantError:        installError,
			wantErrorMessage: "install mysql server: install failed",
		},
		{
			name:             "returns install error with context from distro",
			apt:              &fakeApt{installError: installError},
			client:           &fakeHTTPClient{},
			madisonOutput:    madisonOutput,
			wantCalls:        []string{mariaDBInstalledCall, mySQLInstalledCall, updateCall, installCall},
			wantURLs:         []string{ubuntuPackagesURL},
			wantMadison:      true,
			wantError:        installError,
			wantErrorMessage: "install mysql server: install failed",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			madisonLogPath := commandtest.InstallFakeCommandWithOutput(test, "apt-cache", testCase.madisonOutput, testCase.madisonExitCode)

			err := newUbuntuDebian(testCase.apt, &fakeSystemd{}, testCase.client).installWhenMissing()

			if testCase.wantError != nil && !errors.Is(err, testCase.wantError) {
				test.Errorf("error = %v, want %v", err, testCase.wantError)
			}

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}

			if !reflect.DeepEqual(testCase.apt.calls, testCase.wantCalls) {
				test.Errorf("apt calls = %q, want %q", testCase.apt.calls, testCase.wantCalls)
			}

			if !reflect.DeepEqual(testCase.client.urls, testCase.wantURLs) {
				test.Errorf("checked urls = %q, want %q", testCase.client.urls, testCase.wantURLs)
			}

			if !testCase.wantMadison {
				commandtest.AssertNoCalls(test, madisonLogPath)

				return
			}

			if got, want := commandtest.ReadCalls(test, madisonLogPath), []string{madisonCall}; !reflect.DeepEqual(got, want) {
				test.Errorf("apt-cache calls = %q, want %q", got, want)
			}
		})
	}

	test.Run("adds mysql lts repository for detected codename", func(test *testing.T) {
		commandtest.InstallFakeCommand(test, "apt-cache", 0)
		apt := &fakeApt{}
		debian := &Debian{
			repositoryURL: "https://repo.mysql.com/apt/debian",
			codename:      "bookworm",
			architecture:  "amd64",
			apt:           apt,
			systemd:       &fakeSystemd{},
			httpClient:    &fakeHTTPClient{exists: true},
		}

		err := debian.installWhenMissing()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		wantRepositories := []packagemanager.Repository{
			{
				Name:      "mysql-devhosts",
				KeyURL:    repositoryKeyURL,
				URL:       "https://repo.mysql.com/apt/debian",
				Suite:     "bookworm",
				Component: "mysql-8.4-lts",
			},
		}
		if !reflect.DeepEqual(apt.repositories, wantRepositories) {
			test.Errorf("repositories = %+v, want %+v", apt.repositories, wantRepositories)
		}
	})

	test.Run("checks external repository index for debian architecture", func(test *testing.T) {
		commandtest.InstallFakeCommand(test, "apt-cache", 0)
		client := &fakeHTTPClient{}
		debian := &Debian{
			repositoryURL: "https://repo.mysql.com/apt/debian",
			codename:      "bookworm",
			architecture:  "arm64",
			apt:           &fakeApt{},
			systemd:       &fakeSystemd{},
			httpClient:    client,
		}

		err := debian.installWhenMissing()

		if errorMessage(err) != unsupportedSystemText {
			test.Errorf("error = %q, want %q", errorMessage(err), unsupportedSystemText)
		}

		wantURLs := []string{"https://repo.mysql.com/apt/debian/dists/bookworm/mysql-8.4-lts/binary-arm64/Packages.gz"}
		if !reflect.DeepEqual(client.urls, wantURLs) {
			test.Errorf("checked urls = %q, want %q", client.urls, wantURLs)
		}
	})
}

func TestDebianEnableMySQL(test *testing.T) {
	test.Run("enables mysql service", func(test *testing.T) {
		systemd := &fakeSystemd{}

		err := (&Debian{systemd: systemd}).enableMySQL()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if want := []string{"enable: mysql"}; !reflect.DeepEqual(systemd.calls, want) {
			test.Errorf("systemd calls = %q, want %q", systemd.calls, want)
		}
	})

	test.Run("returns enable error with context", func(test *testing.T) {
		enableError := errors.New("exit status 1")

		err := (&Debian{systemd: &fakeSystemd{enableError: enableError}}).enableMySQL()

		if !errors.Is(err, enableError) {
			test.Errorf("error = %v, want %v", err, enableError)
		}

		if wantErrorMessage := "enable mysql server: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})
}

func TestDebianRestartMySQL(test *testing.T) {
	test.Run("restarts mysql service", func(test *testing.T) {
		systemd := &fakeSystemd{}

		err := (&Debian{systemd: systemd}).restartMySQL()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if want := []string{"restart: mysql"}; !reflect.DeepEqual(systemd.calls, want) {
			test.Errorf("systemd calls = %q, want %q", systemd.calls, want)
		}
	})

	test.Run("returns restart error with context", func(test *testing.T) {
		restartError := errors.New("exit status 1")

		err := (&Debian{systemd: &fakeSystemd{restartError: restartError}}).restartMySQL()

		if !errors.Is(err, restartError) {
			test.Errorf("error = %v, want %v", err, restartError)
		}

		if wantErrorMessage := "restart mysql server: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})
}

func TestAllowPasswordlessRoot(test *testing.T) {
	test.Run("sets empty root password as root", func(test *testing.T) {
		sudoLogPath := commandtest.InstallPassthroughSudo(test)
		mySQLLogPath := commandtest.InstallFakeCommand(test, "mysql", 0)

		err := allowPasswordlessRoot()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, sudoLogPath), []string{"mysql " + alterRootCall}; !reflect.DeepEqual(got, want) {
			test.Errorf("sudo calls = %q, want %q", got, want)
		}

		if got, want := commandtest.ReadCalls(test, mySQLLogPath), []string{alterRootCall}; !reflect.DeepEqual(got, want) {
			test.Errorf("mysql calls = %q, want %q", got, want)
		}
	})

	test.Run("returns mysql error with context", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		commandtest.InstallFakeCommand(test, "mysql", 1)

		err := allowPasswordlessRoot()

		if wantErrorMessage := "configure mysql root user: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})
}

func TestVerifyRootAccess(test *testing.T) {
	test.Run("connects as root without sudo", func(test *testing.T) {
		sudoLogPath := commandtest.InstallPassthroughSudo(test)
		mySQLLogPath := commandtest.InstallFakeCommand(test, "mysql", 0)

		err := verifyRootAccess()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, mySQLLogPath), []string{verifyRootAccessCall}; !reflect.DeepEqual(got, want) {
			test.Errorf("mysql calls = %q, want %q", got, want)
		}

		commandtest.AssertNoCalls(test, sudoLogPath)
	})

	test.Run("returns mysql error with context", func(test *testing.T) {
		commandtest.InstallFakeCommand(test, "mysql", 1)

		err := verifyRootAccess()

		if wantErrorMessage := "verify mysql root access: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})
}

func TestDebianInstall(test *testing.T) {
	test.Run("restricts to loopback, restarts, waits and configures root when mysql is installed", func(test *testing.T) {
		commandtest.InstallFakeCommand(test, "apt-cache", 0)
		commandtest.InstallPassthroughSudo(test)
		teeLogPath, captureDirectory := commandtest.InstallFakeTee(test, "")
		mySQLAdminLogPath := commandtest.InstallFakeCommand(test, "mysqladmin", 0)
		mySQLLogPath := commandtest.InstallFakeCommand(test, "mysql", 0)
		apt := &fakeApt{installed: map[string]bool{"mysql-server": true}}
		systemd := &fakeSystemd{}

		err := newUbuntuDebian(apt, systemd, &fakeHTTPClient{}).Install()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, teeLogPath), []string{customMySQLConfigPath}; !reflect.DeepEqual(got, want) {
			test.Errorf("tee calls = %q, want %q", got, want)
		}

		if got := commandtest.ReadCaptured(test, captureDirectory, filepath.Base(customMySQLConfigPath)); got != loopbackConfig {
			test.Errorf("written config = %q, want %q", got, loopbackConfig)
		}

		if want := []string{"enable: mysql", "restart: mysql"}; !reflect.DeepEqual(systemd.calls, want) {
			test.Errorf("systemd calls = %q, want %q", systemd.calls, want)
		}

		if got, want := commandtest.ReadCalls(test, mySQLAdminLogPath), []string{mySQLAdminPingCall}; !reflect.DeepEqual(got, want) {
			test.Errorf("mysqladmin calls = %q, want %q", got, want)
		}

		if got, want := commandtest.ReadCalls(test, mySQLLogPath), []string{alterRootCall, verifyRootAccessCall}; !reflect.DeepEqual(got, want) {
			test.Errorf("mysql calls = %q, want %q", got, want)
		}
	})

	test.Run("stops before writing config when installation fails", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		teeLogPath, _ := commandtest.InstallFakeTee(test, "")
		mySQLAdminLogPath := commandtest.InstallFakeCommand(test, "mysqladmin", 0)
		mySQLLogPath := commandtest.InstallFakeCommand(test, "mysql", 0)
		systemd := &fakeSystemd{}
		apt := &fakeApt{installed: map[string]bool{"mariadb-server": true}}

		err := newUbuntuDebian(apt, systemd, &fakeHTTPClient{}).Install()

		if wantErrorMessage := "mariadb is already installed"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}

		if len(systemd.calls) != 0 {
			test.Errorf("systemd calls = %q, want none", systemd.calls)
		}

		commandtest.AssertNoCalls(test, teeLogPath)
		commandtest.AssertNoCalls(test, mySQLAdminLogPath)
		commandtest.AssertNoCalls(test, mySQLLogPath)
	})

	test.Run("stops before enabling when config write fails", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		commandtest.InstallFakeTee(test, customMySQLConfigPath)
		mySQLAdminLogPath := commandtest.InstallFakeCommand(test, "mysqladmin", 0)
		mySQLLogPath := commandtest.InstallFakeCommand(test, "mysql", 0)
		apt := &fakeApt{installed: map[string]bool{"mysql-server": true}}
		systemd := &fakeSystemd{}

		err := newUbuntuDebian(apt, systemd, &fakeHTTPClient{}).Install()

		if wantErrorMessage := "write mysql bind config: write file: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}

		if len(systemd.calls) != 0 {
			test.Errorf("systemd calls = %q, want none", systemd.calls)
		}

		commandtest.AssertNoCalls(test, mySQLAdminLogPath)
		commandtest.AssertNoCalls(test, mySQLLogPath)
	})

	test.Run("stops before restarting when enable fails", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		commandtest.InstallFakeTee(test, "")
		mySQLAdminLogPath := commandtest.InstallFakeCommand(test, "mysqladmin", 0)
		mySQLLogPath := commandtest.InstallFakeCommand(test, "mysql", 0)
		apt := &fakeApt{installed: map[string]bool{"mysql-server": true}}
		systemd := &fakeSystemd{enableError: errors.New("exit status 1")}

		err := newUbuntuDebian(apt, systemd, &fakeHTTPClient{}).Install()

		if wantErrorMessage := "enable mysql server: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}

		if want := []string{"enable: mysql"}; !reflect.DeepEqual(systemd.calls, want) {
			test.Errorf("systemd calls = %q, want %q", systemd.calls, want)
		}

		commandtest.AssertNoCalls(test, mySQLAdminLogPath)
		commandtest.AssertNoCalls(test, mySQLLogPath)
	})

	test.Run("stops before waiting when restart fails", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		commandtest.InstallFakeTee(test, "")
		mySQLAdminLogPath := commandtest.InstallFakeCommand(test, "mysqladmin", 0)
		mySQLLogPath := commandtest.InstallFakeCommand(test, "mysql", 0)
		apt := &fakeApt{installed: map[string]bool{"mysql-server": true}}
		systemd := &fakeSystemd{restartError: errors.New("exit status 1")}

		err := newUbuntuDebian(apt, systemd, &fakeHTTPClient{}).Install()

		if wantErrorMessage := "restart mysql server: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}

		commandtest.AssertNoCalls(test, mySQLAdminLogPath)
		commandtest.AssertNoCalls(test, mySQLLogPath)
	})

	test.Run("stops before verifying access when root configuration fails", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		commandtest.InstallFakeTee(test, "")
		commandtest.InstallFakeCommand(test, "mysqladmin", 0)
		mySQLLogPath := commandtest.InstallFakeCommandFailingOn(test, "mysql", alterRootCall)
		apt := &fakeApt{installed: map[string]bool{"mysql-server": true}}

		err := newUbuntuDebian(apt, &fakeSystemd{}, &fakeHTTPClient{}).Install()

		if wantErrorMessage := "configure mysql root user: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}

		if got, want := commandtest.ReadCalls(test, mySQLLogPath), []string{alterRootCall}; !reflect.DeepEqual(got, want) {
			test.Errorf("mysql calls = %q, want %q", got, want)
		}
	})
}

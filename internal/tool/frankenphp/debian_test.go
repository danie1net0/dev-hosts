package frankenphp

import (
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command/commandtest"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/packagemanager"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/system"
)

var _ Apt = (*packagemanager.Apt)(nil)

var _ Systemd = (*system.Systemd)(nil)

type fakeApt struct {
	installed          bool
	addRepositoryError error
	installError       error
	repositories       []packagemanager.Repository
	calls              []string
}

func (apt *fakeApt) IsInstalled(packageName string) bool {
	apt.calls = append(apt.calls, "is installed: "+packageName)

	return apt.installed
}

func (apt *fakeApt) AddRepository(repository packagemanager.Repository) error {
	apt.calls = append(apt.calls, "add repository: "+repository.Name)
	apt.repositories = append(apt.repositories, repository)

	return apt.addRepositoryError
}

func (apt *fakeApt) Install(packages ...string) error {
	apt.calls = append(apt.calls, "install: "+strings.Join(packages, " "))

	return apt.installError
}

type fakeSystemd struct {
	startError        error
	stopError         error
	daemonReloadError error
	calls             []string
}

func (systemd *fakeSystemd) StartService(service string) error {
	systemd.calls = append(systemd.calls, "start: "+service)

	return systemd.startError
}

func (systemd *fakeSystemd) StopService(service string) error {
	systemd.calls = append(systemd.calls, "stop: "+service)

	return systemd.stopError
}

func (systemd *fakeSystemd) DaemonReload() error {
	systemd.calls = append(systemd.calls, "daemon reload")

	return systemd.daemonReloadError
}

func newTestDebian(test *testing.T, apt *fakeApt, systemd *fakeSystemd) *Debian {
	test.Helper()

	return NewDebian(apt, systemd, filepath.Join(test.TempDir(), ".config", "devhosts", "sites"))
}

func wantSystemdConfig(test *testing.T) string {
	test.Helper()

	currentUser, err := user.Current()
	if err != nil {
		test.Fatal(err)
	}

	group, err := user.LookupGroupId(currentUser.Gid)
	if err != nil {
		test.Fatal(err)
	}

	return "[Service]\n" +
		"User=" + currentUser.Username + "\n" +
		"Group=" + group.Name + "\n" +
		"ProtectHome=false\n" +
		"ExecStartPre=\n" +
		"ExecStartPre=/usr/bin/frankenphp validate --config /etc/devhosts/Caddyfile\n" +
		"ExecStart=\n" +
		"ExecStart=/usr/bin/frankenphp run --environ --config /etc/devhosts/Caddyfile\n" +
		"ExecReload=\n" +
		"ExecReload=/usr/bin/frankenphp reload --config /etc/devhosts/Caddyfile --force\n"
}

func TestNewDebian(test *testing.T) {
	apt := &fakeApt{}
	systemd := &fakeSystemd{}

	debian := NewDebian(apt, systemd, "/home/me/.config/devhosts/sites")

	want := Debian{
		apt:            apt,
		systemd:        systemd,
		sitesDirectory: "/home/me/.config/devhosts/sites",
	}
	if *debian != want {
		test.Errorf("debian = %+v, want %+v", *debian, want)
	}
}

func TestDebianInstall(test *testing.T) {
	addRepositoryError := errors.New("repository failed")
	installError := errors.New("frankenphp failed")

	isInstalledCall := "is installed: frankenphp"
	addRepositoryCall := "add repository: static-php86"
	installCall := "install: frankenphp"

	testCases := []struct {
		name             string
		apt              *fakeApt
		wantCalls        []string
		wantError        error
		wantErrorMessage string
	}{
		{
			name:      "adds static php repository before installing frankenphp",
			apt:       &fakeApt{},
			wantCalls: []string{isInstalledCall, addRepositoryCall, installCall},
		},
		{
			name:      "skips every step when frankenphp is already installed",
			apt:       &fakeApt{installed: true},
			wantCalls: []string{isInstalledCall},
		},
		{
			name:             "returns repository error with context without installing",
			apt:              &fakeApt{addRepositoryError: addRepositoryError},
			wantCalls:        []string{isInstalledCall, addRepositoryCall},
			wantError:        addRepositoryError,
			wantErrorMessage: "add static php repository: repository failed",
		},
		{
			name:             "returns frankenphp error without extra context",
			apt:              &fakeApt{installError: installError},
			wantCalls:        []string{isInstalledCall, addRepositoryCall, installCall},
			wantError:        installError,
			wantErrorMessage: "frankenphp failed",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			err := (&Debian{apt: testCase.apt}).Install()

			if !errors.Is(err, testCase.wantError) {
				test.Errorf("error = %v, want %v", err, testCase.wantError)
			}

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}

			if !reflect.DeepEqual(testCase.apt.calls, testCase.wantCalls) {
				test.Errorf("calls = %q, want %q", testCase.apt.calls, testCase.wantCalls)
			}
		})
	}

	test.Run("uses php 8.6 static php repository", func(test *testing.T) {
		apt := &fakeApt{}

		err := (&Debian{apt: apt}).Install()

		if err != nil {
			test.Fatalf("error = %v, want nil", err)
		}

		wantRepositories := []packagemanager.Repository{
			{
				Name:      "static-php86",
				KeyURL:    "https://pkg.henderkes.com/api/packages/86/debian/repository.key",
				URL:       "https://pkg.henderkes.com/api/packages/86/debian",
				Suite:     "php-zts",
				Component: "main",
			},
		}
		if !reflect.DeepEqual(apt.repositories, wantRepositories) {
			test.Errorf("repositories = %+v, want %+v", apt.repositories, wantRepositories)
		}
	})
}

func TestDebianInstallNSS(test *testing.T) {
	installError := errors.New("nss failed")

	testCases := []struct {
		name             string
		apt              *fakeApt
		wantCalls        []string
		wantError        error
		wantErrorMessage string
	}{
		{
			name:      "installs libnss3-tools when missing",
			apt:       &fakeApt{},
			wantCalls: []string{"is installed: libnss3-tools", "install: libnss3-tools"},
		},
		{
			name:      "skips libnss3-tools install when already installed",
			apt:       &fakeApt{installed: true},
			wantCalls: []string{"is installed: libnss3-tools"},
		},
		{
			name:             "returns libnss3-tools install error with context",
			apt:              &fakeApt{installError: installError},
			wantCalls:        []string{"is installed: libnss3-tools", "install: libnss3-tools"},
			wantError:        installError,
			wantErrorMessage: "install libnss3-tools: nss failed",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			err := (&Debian{apt: testCase.apt}).installNSS()

			if !errors.Is(err, testCase.wantError) {
				test.Errorf("error = %v, want %v", err, testCase.wantError)
			}

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}

			if !reflect.DeepEqual(testCase.apt.calls, testCase.wantCalls) {
				test.Errorf("calls = %q, want %q", testCase.apt.calls, testCase.wantCalls)
			}
		})
	}
}

func TestDebianWriteCaddyfile(test *testing.T) {
	test.Run("writes caddyfile as root inside devhosts config directory", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		installLogPath := commandtest.InstallFakeCommand(test, "install", 0)
		teeLogPath, captureDirectory := commandtest.InstallFakeTee(test, "")

		err := (&Debian{sitesDirectory: "/home/me/.config/devhosts/sites"}).writeCaddyfile()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, installLogPath), []string{"-d -m 0755 /etc/devhosts"}; !reflect.DeepEqual(got, want) {
			test.Errorf("install calls = %v, want %v", got, want)
		}

		if got, want := commandtest.ReadCalls(test, teeLogPath), []string{"/etc/devhosts/Caddyfile"}; !reflect.DeepEqual(got, want) {
			test.Errorf("tee calls = %v, want %v", got, want)
		}

		want := "{\n" +
			"\tfrankenphp\n" +
			"}\n" +
			"\n" +
			"import \"/home/me/.config/devhosts/sites/*.caddyfile\"\n"
		if got := commandtest.ReadCaptured(test, captureDirectory, "Caddyfile"); got != want {
			test.Errorf("caddyfile = %q, want %q", got, want)
		}
	})

	test.Run("returns directory error without writing caddyfile", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		commandtest.InstallFakeCommand(test, "install", 1)
		teeLogPath, _ := commandtest.InstallFakeTee(test, "")

		err := (&Debian{sitesDirectory: "/sites"}).writeCaddyfile()

		if wantErrorMessage := "install directory for /etc/devhosts: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}

		commandtest.AssertNoCalls(test, teeLogPath)
	})

	test.Run("returns write error with file path", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		commandtest.InstallFakeCommand(test, "install", 0)
		commandtest.InstallFakeTee(test, "/etc/devhosts/Caddyfile")

		err := (&Debian{sitesDirectory: "/sites"}).writeCaddyfile()

		if wantErrorMessage := "write config file /etc/devhosts/Caddyfile: write file: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})
}

func TestDebianValidateCaddyfile(test *testing.T) {
	test.Run("validates devhosts caddyfile with frankenphp", func(test *testing.T) {
		frankenphpLogPath := commandtest.InstallFakeCommand(test, "frankenphp", 0)

		err := (&Debian{}).validateCaddyfile()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		want := []string{"validate --config /etc/devhosts/Caddyfile"}
		if got := commandtest.ReadCalls(test, frankenphpLogPath); !reflect.DeepEqual(got, want) {
			test.Errorf("frankenphp calls = %q, want %q", got, want)
		}
	})

	test.Run("returns validation error with context", func(test *testing.T) {
		commandtest.InstallFakeCommand(test, "frankenphp", 1)

		err := (&Debian{}).validateCaddyfile()

		if wantErrorMessage := "validate caddyfile: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})
}

func TestDebianWriteSystemdConfig(test *testing.T) {
	test.Run("writes drop-in running frankenphp as current user with devhosts caddyfile", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		installLogPath := commandtest.InstallFakeCommand(test, "install", 0)
		teeLogPath, captureDirectory := commandtest.InstallFakeTee(test, "")

		err := (&Debian{}).writeSystemdConfig()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, installLogPath), []string{"-d -m 0755 /etc/systemd/system/frankenphp.service.d"}; !reflect.DeepEqual(got, want) {
			test.Errorf("install calls = %v, want %v", got, want)
		}

		if got, want := commandtest.ReadCalls(test, teeLogPath), []string{"/etc/systemd/system/frankenphp.service.d/devhosts.conf"}; !reflect.DeepEqual(got, want) {
			test.Errorf("tee calls = %v, want %v", got, want)
		}

		if got, want := commandtest.ReadCaptured(test, captureDirectory, "devhosts.conf"), wantSystemdConfig(test); got != want {
			test.Errorf("systemd config = %q, want %q", got, want)
		}
	})

	test.Run("returns directory error without writing drop-in", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		commandtest.InstallFakeCommand(test, "install", 1)
		teeLogPath, _ := commandtest.InstallFakeTee(test, "")

		err := (&Debian{}).writeSystemdConfig()

		wantErrorMessage := "install directory for /etc/systemd/system/frankenphp.service.d: exit status 1"
		if errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}

		commandtest.AssertNoCalls(test, teeLogPath)
	})

	test.Run("returns write error with context", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		commandtest.InstallFakeCommand(test, "install", 0)
		commandtest.InstallFakeTee(test, "/etc/systemd/system/frankenphp.service.d/devhosts.conf")

		err := (&Debian{}).writeSystemdConfig()

		if wantErrorMessage := "write frankenphp systemd config: write file: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})
}

func TestDebianSystemdSteps(test *testing.T) {
	systemdError := errors.New("exit status 1")

	testCases := []struct {
		name             string
		step             func(debian *Debian) error
		systemd          *fakeSystemd
		wantCalls        []string
		wantError        error
		wantErrorMessage string
	}{
		{
			name:      "reloads systemd unit files",
			step:      (*Debian).daemonReload,
			systemd:   &fakeSystemd{},
			wantCalls: []string{"daemon reload"},
		},
		{
			name:             "returns daemon reload error with context",
			step:             (*Debian).daemonReload,
			systemd:          &fakeSystemd{daemonReloadError: systemdError},
			wantCalls:        []string{"daemon reload"},
			wantError:        systemdError,
			wantErrorMessage: "daemon reload: exit status 1",
		},
		{
			name:      "stops frankenphp systemd service",
			step:      (*Debian).stopFrankenPHP,
			systemd:   &fakeSystemd{},
			wantCalls: []string{"stop: frankenphp"},
		},
		{
			name:             "returns stop error with context",
			step:             (*Debian).stopFrankenPHP,
			systemd:          &fakeSystemd{stopError: systemdError},
			wantCalls:        []string{"stop: frankenphp"},
			wantError:        systemdError,
			wantErrorMessage: "stop frankenphp: exit status 1",
		},
		{
			name:      "starts frankenphp systemd service",
			step:      (*Debian).startFrankenPHP,
			systemd:   &fakeSystemd{},
			wantCalls: []string{"start: frankenphp"},
		},
		{
			name:             "returns start error with context",
			step:             (*Debian).startFrankenPHP,
			systemd:          &fakeSystemd{startError: systemdError},
			wantCalls:        []string{"start: frankenphp"},
			wantError:        systemdError,
			wantErrorMessage: "start frankenphp: exit status 1",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			err := testCase.step(&Debian{systemd: testCase.systemd})

			if !errors.Is(err, testCase.wantError) {
				test.Errorf("error = %v, want %v", err, testCase.wantError)
			}

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}

			if !reflect.DeepEqual(testCase.systemd.calls, testCase.wantCalls) {
				test.Errorf("systemd calls = %q, want %q", testCase.systemd.calls, testCase.wantCalls)
			}
		})
	}
}

func TestDebianConfigure(test *testing.T) {
	caddyfileDirectoryCall := "-d -m 0755 /etc/devhosts"
	systemdDirectoryCall := "-d -m 0755 /etc/systemd/system/frankenphp.service.d"
	caddyfileWrite := "/etc/devhosts/Caddyfile"
	systemdConfigWrite := "/etc/systemd/system/frankenphp.service.d/devhosts.conf"

	test.Run("runs every step before port check in order", func(test *testing.T) {
		apt := &fakeApt{}
		systemd := &fakeSystemd{stopError: errors.New("stop before port check")}
		debian := newTestDebian(test, apt, systemd)
		commandtest.InstallPassthroughSudo(test)
		installLogPath := commandtest.InstallFakeCommand(test, "install", 0)
		teeLogPath, _ := commandtest.InstallFakeTee(test, "")
		frankenphpLogPath := commandtest.InstallFakeCommand(test, "frankenphp", 0)

		err := debian.Configure()

		if wantErrorMessage := "stop frankenphp: stop before port check"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}

		if want := []string{"is installed: libnss3-tools", "install: libnss3-tools"}; !reflect.DeepEqual(apt.calls, want) {
			test.Errorf("apt calls = %q, want %q", apt.calls, want)
		}

		if _, err := os.Stat(debian.sitesDirectory); err != nil {
			test.Errorf("sites directory missing: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, installLogPath), []string{caddyfileDirectoryCall, systemdDirectoryCall}; !reflect.DeepEqual(got, want) {
			test.Errorf("install calls = %v, want %v", got, want)
		}

		if got, want := commandtest.ReadCalls(test, teeLogPath), []string{caddyfileWrite, systemdConfigWrite}; !reflect.DeepEqual(got, want) {
			test.Errorf("tee calls = %v, want %v", got, want)
		}

		if got, want := commandtest.ReadCalls(test, frankenphpLogPath), []string{"validate --config /etc/devhosts/Caddyfile"}; !reflect.DeepEqual(got, want) {
			test.Errorf("frankenphp calls = %q, want %q", got, want)
		}

		if want := []string{"daemon reload", "stop: frankenphp"}; !reflect.DeepEqual(systemd.calls, want) {
			test.Errorf("systemd calls = %q, want %q", systemd.calls, want)
		}
	})

	test.Run("stops at nss error without touching anything else", func(test *testing.T) {
		installError := errors.New("nss failed")
		systemd := &fakeSystemd{}
		debian := newTestDebian(test, &fakeApt{installError: installError}, systemd)
		commandtest.InstallPassthroughSudo(test)
		installLogPath := commandtest.InstallFakeCommand(test, "install", 0)
		teeLogPath, _ := commandtest.InstallFakeTee(test, "")

		if err := debian.Configure(); !errors.Is(err, installError) {
			test.Errorf("error = %v, want %v", err, installError)
		}

		assertNotExists(test, debian.sitesDirectory)
		commandtest.AssertNoCalls(test, installLogPath)
		commandtest.AssertNoCalls(test, teeLogPath)

		if len(systemd.calls) != 0 {
			test.Errorf("systemd calls = %q, want none", systemd.calls)
		}
	})

	test.Run("stops at invalid caddyfile without touching systemd", func(test *testing.T) {
		systemd := &fakeSystemd{}
		debian := newTestDebian(test, &fakeApt{installed: true}, systemd)
		commandtest.InstallPassthroughSudo(test)
		installLogPath := commandtest.InstallFakeCommand(test, "install", 0)
		teeLogPath, _ := commandtest.InstallFakeTee(test, "")
		commandtest.InstallFakeCommand(test, "frankenphp", 1)

		err := debian.Configure()

		if wantErrorMessage := "validate caddyfile: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}

		if got, want := commandtest.ReadCalls(test, installLogPath), []string{caddyfileDirectoryCall}; !reflect.DeepEqual(got, want) {
			test.Errorf("install calls = %v, want %v", got, want)
		}

		if got, want := commandtest.ReadCalls(test, teeLogPath), []string{caddyfileWrite}; !reflect.DeepEqual(got, want) {
			test.Errorf("tee calls = %v, want %v", got, want)
		}

		if len(systemd.calls) != 0 {
			test.Errorf("systemd calls = %q, want none", systemd.calls)
		}
	})

	test.Run("stops at daemon reload error without stopping frankenphp", func(test *testing.T) {
		systemd := &fakeSystemd{daemonReloadError: errors.New("exit status 1")}
		debian := newTestDebian(test, &fakeApt{installed: true}, systemd)
		commandtest.InstallPassthroughSudo(test)
		commandtest.InstallFakeCommand(test, "install", 0)
		commandtest.InstallFakeTee(test, "")
		commandtest.InstallFakeCommand(test, "frankenphp", 0)

		err := debian.Configure()

		if wantErrorMessage := "daemon reload: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}

		if want := []string{"daemon reload"}; !reflect.DeepEqual(systemd.calls, want) {
			test.Errorf("systemd calls = %q, want %q", systemd.calls, want)
		}
	})
}

func TestDebianReload(test *testing.T) {
	test.Run("reloads frankenphp with devhosts caddyfile without sudo", func(test *testing.T) {
		sudoLogPath := commandtest.InstallFakeCommand(test, "sudo", 0)
		frankenphpLogPath := commandtest.InstallFakeCommand(test, "frankenphp", 0)

		err := (&Debian{}).Reload()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		want := []string{"reload --config /etc/devhosts/Caddyfile"}
		if got := commandtest.ReadCalls(test, frankenphpLogPath); !reflect.DeepEqual(got, want) {
			test.Errorf("frankenphp calls = %q, want %q", got, want)
		}

		commandtest.AssertNoCalls(test, sudoLogPath)
	})

	test.Run("returns reload error with context", func(test *testing.T) {
		commandtest.InstallFakeCommand(test, "frankenphp", 1)

		err := (&Debian{}).Reload()

		if wantErrorMessage := "reload frankenphp: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})
}

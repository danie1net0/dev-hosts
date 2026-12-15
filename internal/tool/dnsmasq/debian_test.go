package dnsmasq

import (
	"errors"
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
	installed    bool
	installError error
	calls        []string
}

func (apt *fakeApt) IsInstalled(packageName string) bool {
	apt.calls = append(apt.calls, "is installed: "+packageName)

	return apt.installed
}

func (apt *fakeApt) Install(packages ...string) error {
	apt.calls = append(apt.calls, "install: "+strings.Join(packages, " "))

	return apt.installError
}

type fakeSystemd struct {
	restartError error
	unmaskError  error
	enableError  error
	calls        []string
}

func (systemd *fakeSystemd) RestartService(service string) error {
	systemd.calls = append(systemd.calls, "restart: "+service)

	return systemd.restartError
}

func (systemd *fakeSystemd) UnmaskService(service string) error {
	systemd.calls = append(systemd.calls, "unmask: "+service)

	return systemd.unmaskError
}

func (systemd *fakeSystemd) EnableService(service string) error {
	systemd.calls = append(systemd.calls, "enable: "+service)

	return systemd.enableError
}

func errorMessage(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}

func TestDebianInstallPackages(test *testing.T) {
	installError := errors.New("apt failed")

	packageSteps := []struct {
		packageName string
		install     func(debian *Debian) error
	}{
		{packageName: "dnsmasq", install: (*Debian).installDnsmasq},
		{packageName: "systemd-resolved", install: (*Debian).installResolved},
	}

	for _, packageStep := range packageSteps {
		isInstalledCall := "is installed: " + packageStep.packageName
		installCall := "install: " + packageStep.packageName

		testCases := []struct {
			name             string
			apt              *fakeApt
			wantCalls        []string
			wantError        error
			wantErrorMessage string
		}{
			{
				name:      "installs " + packageStep.packageName + " when missing",
				apt:       &fakeApt{},
				wantCalls: []string{isInstalledCall, installCall},
			},
			{
				name:      "skips install when " + packageStep.packageName + " is installed",
				apt:       &fakeApt{installed: true},
				wantCalls: []string{isInstalledCall},
			},
			{
				name:             "returns " + packageStep.packageName + " install error with context",
				apt:              &fakeApt{installError: installError},
				wantCalls:        []string{isInstalledCall, installCall},
				wantError:        installError,
				wantErrorMessage: "install " + packageStep.packageName + ": apt failed",
			},
		}

		for _, testCase := range testCases {
			test.Run(testCase.name, func(test *testing.T) {
				err := packageStep.install(NewDebian(testCase.apt, &fakeSystemd{}))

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
}

func TestDebianEnableResolved(test *testing.T) {
	unmaskError := errors.New("unmask failed")
	enableError := errors.New("enable failed")

	testCases := []struct {
		name             string
		systemd          *fakeSystemd
		wantCalls        []string
		wantError        error
		wantErrorMessage string
	}{
		{
			name:      "unmasks systemd-resolved before enabling it",
			systemd:   &fakeSystemd{},
			wantCalls: []string{"unmask: systemd-resolved", "enable: systemd-resolved"},
		},
		{
			name:             "returns unmask error without enabling",
			systemd:          &fakeSystemd{unmaskError: unmaskError},
			wantCalls:        []string{"unmask: systemd-resolved"},
			wantError:        unmaskError,
			wantErrorMessage: "unmask systemd-resolved: unmask failed",
		},
		{
			name:             "returns enable error with context",
			systemd:          &fakeSystemd{enableError: enableError},
			wantCalls:        []string{"unmask: systemd-resolved", "enable: systemd-resolved"},
			wantError:        enableError,
			wantErrorMessage: "enable systemd-resolved: enable failed",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			err := (&Debian{systemd: testCase.systemd}).enableResolved()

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

func TestWriteDnsmasqConfig(test *testing.T) {
	test.Run("writes dnsmasq config and validates only that file", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		installLogPath := commandtest.InstallFakeCommand(test, "install", 0)
		teeLogPath, captureDirectory := commandtest.InstallFakeTee(test, "")
		dnsmasqLogPath := commandtest.InstallFakeCommand(test, "dnsmasq", 0)

		err := (&Debian{}).writeDnsmasqConfig()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, installLogPath), []string{"-d -m 0755 /etc/dnsmasq.d"}; !reflect.DeepEqual(got, want) {
			test.Errorf("install calls = %v, want %v", got, want)
		}

		if got, want := commandtest.ReadCalls(test, teeLogPath), []string{"/etc/dnsmasq.d/devhosts.conf"}; !reflect.DeepEqual(got, want) {
			test.Errorf("tee calls = %v, want %v", got, want)
		}

		wantContent := "port=5300\n" +
			"listen-address=127.0.0.1\n" +
			"bind-interfaces\n" +
			"no-resolv\n" +
			"address=/.test/127.0.0.1\n"
		if got := commandtest.ReadCaptured(test, captureDirectory, "devhosts.conf"); got != wantContent {
			test.Errorf("written config = %q, want %q", got, wantContent)
		}

		if got, want := commandtest.ReadCalls(test, dnsmasqLogPath), []string{"--test --conf-file=/etc/dnsmasq.d/devhosts.conf"}; !reflect.DeepEqual(got, want) {
			test.Errorf("dnsmasq calls = %v, want %v", got, want)
		}
	})

	testCases := []struct {
		name              string
		installExitCode   int
		failingTeePath    string
		dnsmasqExitCode   int
		wantTeeCalled     bool
		wantDnsmasqCalled bool
		wantErrorMessage  string
	}{
		{
			name:             "returns directory error without writing config",
			installExitCode:  1,
			wantErrorMessage: "install directory for /etc/dnsmasq.d/devhosts.conf: exit status 1",
		},
		{
			name:             "returns write error without validating config",
			failingTeePath:   "/etc/dnsmasq.d/devhosts.conf",
			wantTeeCalled:    true,
			wantErrorMessage: "write config file /etc/dnsmasq.d/devhosts.conf: write file: exit status 1",
		},
		{
			name:              "returns validation error with context",
			dnsmasqExitCode:   1,
			wantTeeCalled:     true,
			wantDnsmasqCalled: true,
			wantErrorMessage:  "validate dnsmasq config: exit status 1",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			commandtest.InstallPassthroughSudo(test)
			commandtest.InstallFakeCommand(test, "install", testCase.installExitCode)
			teeLogPath, _ := commandtest.InstallFakeTee(test, testCase.failingTeePath)
			dnsmasqLogPath := commandtest.InstallFakeCommand(test, "dnsmasq", testCase.dnsmasqExitCode)

			err := (&Debian{}).writeDnsmasqConfig()

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}

			if !testCase.wantTeeCalled {
				commandtest.AssertNoCalls(test, teeLogPath)
			}

			if !testCase.wantDnsmasqCalled {
				commandtest.AssertNoCalls(test, dnsmasqLogPath)
			}
		})
	}
}

func TestWriteResolvedConfig(test *testing.T) {
	test.Run("routes test domain to dnsmasq port through resolved config", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		installLogPath := commandtest.InstallFakeCommand(test, "install", 0)
		teeLogPath, captureDirectory := commandtest.InstallFakeTee(test, "")

		err := (&Debian{}).writeResolvedConfig()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, installLogPath), []string{"-d -m 0755 /etc/systemd/resolved.conf.d"}; !reflect.DeepEqual(got, want) {
			test.Errorf("install calls = %v, want %v", got, want)
		}

		if got, want := commandtest.ReadCalls(test, teeLogPath), []string{"/etc/systemd/resolved.conf.d/devhosts.conf"}; !reflect.DeepEqual(got, want) {
			test.Errorf("tee calls = %v, want %v", got, want)
		}

		wantContent := "[Resolve]\n" +
			"DNS=127.0.0.1:5300\n" +
			"Domains=~test\n"
		if got := commandtest.ReadCaptured(test, captureDirectory, "devhosts.conf"); got != wantContent {
			test.Errorf("written config = %q, want %q", got, wantContent)
		}
	})

	test.Run("returns write error with file path", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		commandtest.InstallFakeCommand(test, "install", 0)
		commandtest.InstallFakeTee(test, "/etc/systemd/resolved.conf.d/devhosts.conf")

		err := (&Debian{}).writeResolvedConfig()

		wantErrorMessage := "write config file /etc/systemd/resolved.conf.d/devhosts.conf: write file: exit status 1"
		if errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})
}

func TestDebianRestartServices(test *testing.T) {
	restartError := errors.New("exit status 1")

	testCases := []struct {
		name             string
		restart          func(debian *Debian) error
		wantCall         string
		wantErrorMessage string
	}{
		{
			name:             "restarts dnsmasq",
			restart:          (*Debian).restartDnsmasq,
			wantCall:         "restart: dnsmasq",
			wantErrorMessage: "restart dnsmasq: exit status 1",
		},
		{
			name:             "restarts systemd-resolved",
			restart:          (*Debian).restartResolved,
			wantCall:         "restart: systemd-resolved",
			wantErrorMessage: "restart systemd-resolved: exit status 1",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			systemd := &fakeSystemd{}

			err := testCase.restart(&Debian{systemd: systemd})
			if err != nil {
				test.Fatalf("unexpected error: %v", err)
			}

			if want := []string{testCase.wantCall}; !reflect.DeepEqual(systemd.calls, want) {
				test.Errorf("systemd calls = %q, want %q", systemd.calls, want)
			}
		})

		test.Run(testCase.name+" returns error with context", func(test *testing.T) {
			err := testCase.restart(&Debian{systemd: &fakeSystemd{restartError: restartError}})

			if !errors.Is(err, restartError) {
				test.Errorf("error = %v, want %v", err, restartError)
			}

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}
		})
	}
}

func TestVerifyDNSResolution(test *testing.T) {
	test.Run("queries test host through resolved", func(test *testing.T) {
		logPath := commandtest.InstallFakeCommand(test, "resolvectl", 0)

		err := verifyDNSResolution()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, logPath), []string{"query devhosts.test"}; !reflect.DeepEqual(got, want) {
			test.Errorf("resolvectl calls = %v, want %v", got, want)
		}
	})

	test.Run("returns query error with context", func(test *testing.T) {
		commandtest.InstallFakeCommand(test, "resolvectl", 1)

		err := verifyDNSResolution()

		if wantErrorMessage := "resolvectl query devhosts.test: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})
}

func TestDebianConfigure(test *testing.T) {
	test.Run("installs dnsmasq first and stops at install error without touching services", func(test *testing.T) {
		installError := errors.New("apt failed")
		apt := &fakeApt{installError: installError}
		systemd := &fakeSystemd{}

		err := NewDebian(apt, systemd).Configure()

		if !errors.Is(err, installError) {
			test.Errorf("error = %v, want %v", err, installError)
		}

		if want := []string{"is installed: dnsmasq", "install: dnsmasq"}; !reflect.DeepEqual(apt.calls, want) {
			test.Errorf("apt calls = %q, want %q", apt.calls, want)
		}

		if len(systemd.calls) != 0 {
			test.Errorf("systemd calls = %q, want none", systemd.calls)
		}
	})

	test.Run("stops at enable error without writing configs", func(test *testing.T) {
		systemd := &fakeSystemd{enableError: errors.New("exit status 1")}
		commandtest.InstallPassthroughSudo(test)
		installLogPath := commandtest.InstallFakeCommand(test, "install", 0)
		teeLogPath, _ := commandtest.InstallFakeTee(test, "")

		err := NewDebian(&fakeApt{installed: true}, systemd).Configure()

		if wantErrorMessage := "enable systemd-resolved: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}

		commandtest.AssertNoCalls(test, installLogPath)
		commandtest.AssertNoCalls(test, teeLogPath)

		if want := []string{"unmask: systemd-resolved", "enable: systemd-resolved"}; !reflect.DeepEqual(systemd.calls, want) {
			test.Errorf("systemd calls = %q, want %q", systemd.calls, want)
		}
	})
}

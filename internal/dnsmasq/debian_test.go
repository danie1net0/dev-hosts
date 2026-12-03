package dnsmasq

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/command/commandtest"
	"gitlab.com/danie1net0/dev-hosts/internal/packagemanager"
)

var _ Apt = (*packagemanager.Apt)(nil)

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
				err := packageStep.install(NewDebian(testCase.apt))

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

func TestEnableResolved(test *testing.T) {
	testCases := []struct {
		name             string
		failingArguments string
		wantCalls        []string
		wantErrorMessage string
	}{
		{
			name:      "unmasks systemd-resolved before enabling and starting it",
			wantCalls: []string{"unmask systemd-resolved", "enable --now systemd-resolved"},
		},
		{
			name:             "returns unmask error without enabling",
			failingArguments: "unmask systemd-resolved",
			wantCalls:        []string{"unmask systemd-resolved"},
			wantErrorMessage: "unmask systemd-resolved: exit status 1",
		},
		{
			name:             "returns enable error with context",
			failingArguments: "enable --now systemd-resolved",
			wantCalls:        []string{"unmask systemd-resolved", "enable --now systemd-resolved"},
			wantErrorMessage: "enable systemd-resolved: exit status 1",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			commandtest.InstallPassthroughSudo(test)
			systemctlLogPath := commandtest.InstallFakeCommandFailingOn(test, "systemctl", testCase.failingArguments)

			err := enableResolved()

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}

			if got := commandtest.ReadCalls(test, systemctlLogPath); !reflect.DeepEqual(got, testCase.wantCalls) {
				test.Errorf("systemctl calls = %v, want %v", got, testCase.wantCalls)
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
			wantErrorMessage: "write config file /etc/dnsmasq.d/devhosts.conf: exit status 1",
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

		wantErrorMessage := "write config file /etc/systemd/resolved.conf.d/devhosts.conf: exit status 1"
		if errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})
}

func TestRestartServices(test *testing.T) {
	testCases := []struct {
		name             string
		restart          func() error
		wantArguments    string
		wantErrorMessage string
	}{
		{
			name:             "restarts dnsmasq",
			restart:          restartDnsmasq,
			wantArguments:    "restart dnsmasq",
			wantErrorMessage: "restart dnsmasq: exit status 1",
		},
		{
			name:             "restarts systemd-resolved",
			restart:          restartResolved,
			wantArguments:    "restart systemd-resolved",
			wantErrorMessage: "restart systemd-resolved: exit status 1",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			commandtest.InstallPassthroughSudo(test)
			systemctlLogPath := commandtest.InstallFakeCommand(test, "systemctl", 0)

			err := testCase.restart()
			if err != nil {
				test.Fatalf("unexpected error: %v", err)
			}

			if got, want := commandtest.ReadCalls(test, systemctlLogPath), []string{testCase.wantArguments}; !reflect.DeepEqual(got, want) {
				test.Errorf("systemctl calls = %v, want %v", got, want)
			}

		})

		test.Run(testCase.name+" returns error with context", func(test *testing.T) {
			commandtest.InstallPassthroughSudo(test)
			commandtest.InstallFakeCommand(test, "systemctl", 1)

			err := testCase.restart()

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
		commandtest.InstallPassthroughSudo(test)
		systemctlLogPath := commandtest.InstallFakeCommand(test, "systemctl", 0)

		err := NewDebian(apt).Configure()

		if !errors.Is(err, installError) {
			test.Errorf("error = %v, want %v", err, installError)
		}

		if want := []string{"is installed: dnsmasq", "install: dnsmasq"}; !reflect.DeepEqual(apt.calls, want) {
			test.Errorf("apt calls = %q, want %q", apt.calls, want)
		}

		commandtest.AssertNoCalls(test, systemctlLogPath)
	})

	test.Run("stops at enable error without writing configs", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		commandtest.InstallFakeCommandFailingOn(test, "systemctl", "enable --now systemd-resolved")
		installLogPath := commandtest.InstallFakeCommand(test, "install", 0)
		teeLogPath, _ := commandtest.InstallFakeTee(test, "")

		err := NewDebian(&fakeApt{installed: true}).Configure()

		if wantErrorMessage := "enable systemd-resolved: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}

		commandtest.AssertNoCalls(test, installLogPath)
		commandtest.AssertNoCalls(test, teeLogPath)
	})
}

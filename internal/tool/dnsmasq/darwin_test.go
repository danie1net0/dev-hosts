package dnsmasq

import (
	"errors"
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
	prefix            string
	prefixError       error
	installed         bool
	installError      error
	calls             []string
	restartError      error
	restartedServices []string
}

func (brew *fakeBrew) IsInstalled(packageName string) bool {
	brew.calls = append(brew.calls, "is installed: "+packageName)

	return brew.installed
}

func (brew *fakeBrew) Install(packages ...string) error {
	brew.calls = append(brew.calls, "install: "+strings.Join(packages, " "))

	return brew.installError
}

func (brew *fakeBrew) Prefix() (string, error) {
	return brew.prefix, brew.prefixError
}

func (brew *fakeBrew) RestartService(service string) error {
	brew.restartedServices = append(brew.restartedServices, service)

	return brew.restartError
}

func newTestDarwin(test *testing.T) *Darwin {
	test.Helper()

	darwin, err := NewDarwin(&fakeBrew{prefix: test.TempDir()})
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

func TestNewDarwin(test *testing.T) {
	test.Run("builds dnsmasq paths inside brew prefix", func(test *testing.T) {
		brew := &fakeBrew{prefix: "/opt/homebrew"}

		darwin, err := NewDarwin(brew)
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		want := Darwin{
			brew:                   brew,
			dnsmasqConfigDirectory: "/opt/homebrew/etc/dnsmasq.d",
			dnsmasqConfigPath:      "/opt/homebrew/etc/dnsmasq.d/devhosts.conf",
			mainConfigPath:         "/opt/homebrew/etc/dnsmasq.conf",
		}
		if *darwin != want {
			test.Errorf("darwin = %+v, want %+v", *darwin, want)
		}
	})

	test.Run("returns prefix error without darwin", func(test *testing.T) {
		prefixError := errors.New("get brew prefix: exit status 1")

		darwin, err := NewDarwin(&fakeBrew{prefixError: prefixError})

		if !errors.Is(err, prefixError) {
			test.Errorf("error = %v, want %v", err, prefixError)
		}

		if darwin != nil {
			test.Errorf("darwin = %+v, want nil", darwin)
		}
	})
}

func TestDarwinInstallDnsmasq(test *testing.T) {
	installError := errors.New("brew failed")

	testCases := []struct {
		name             string
		brew             *fakeBrew
		wantCalls        []string
		wantError        error
		wantErrorMessage string
	}{
		{
			name:      "installs dnsmasq when missing",
			brew:      &fakeBrew{},
			wantCalls: []string{"is installed: dnsmasq", "install: dnsmasq"},
		},
		{
			name:      "skips install when dnsmasq is installed",
			brew:      &fakeBrew{installed: true},
			wantCalls: []string{"is installed: dnsmasq"},
		},
		{
			name:             "returns install error with context",
			brew:             &fakeBrew{installError: installError},
			wantCalls:        []string{"is installed: dnsmasq", "install: dnsmasq"},
			wantError:        installError,
			wantErrorMessage: "install dnsmasq: brew failed",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			err := (&Darwin{brew: testCase.brew}).installDnsmasq()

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

func TestDarwinWriteDnsmasqConfig(test *testing.T) {
	test.Run("creates config directory, writes config and validates like brew service", func(test *testing.T) {
		darwin := newTestDarwin(test)
		dnsmasqLogPath := commandtest.InstallFakeCommand(test, "dnsmasq", 0)

		err := darwin.writeDnsmasqConfig()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		wantContent := "port=5300\n" +
			"listen-address=127.0.0.1\n" +
			"bind-interfaces\n" +
			"no-resolv\n" +
			"address=/.test/127.0.0.1\n"
		if got := readFile(test, darwin.dnsmasqConfigPath); got != wantContent {
			test.Errorf("written config = %q, want %q", got, wantContent)
		}

		info, err := os.Stat(darwin.dnsmasqConfigPath)
		if err != nil {
			test.Fatal(err)
		}

		if info.Mode().Perm()&0o111 != 0 {
			test.Errorf("config permission = %v, want not executable", info.Mode().Perm())
		}

		want := []string{"--test --conf-file=" + darwin.mainConfigPath + " --conf-dir=" + darwin.dnsmasqConfigDirectory + ",*.conf"}
		if got := commandtest.ReadCalls(test, dnsmasqLogPath); !reflect.DeepEqual(got, want) {
			test.Errorf("dnsmasq calls = %v, want %v", got, want)
		}
	})

	test.Run("replaces existing dnsmasq config", func(test *testing.T) {
		darwin := newTestDarwin(test)
		commandtest.InstallFakeCommand(test, "dnsmasq", 0)

		err := os.MkdirAll(darwin.dnsmasqConfigDirectory, 0o755)
		if err != nil {
			test.Fatal(err)
		}

		err = os.WriteFile(darwin.dnsmasqConfigPath, []byte("port=53\nold line that is longer than new config\n"), 0o644)
		if err != nil {
			test.Fatal(err)
		}

		err = darwin.writeDnsmasqConfig()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got := readFile(test, darwin.dnsmasqConfigPath); !strings.HasPrefix(got, "port=5300\n") || strings.Contains(got, "old line") {
			test.Errorf("written config = %q, want only new config", got)
		}
	})

	test.Run("returns directory error without writing config", func(test *testing.T) {
		darwin := newTestDarwin(test)
		dnsmasqLogPath := commandtest.InstallFakeCommand(test, "dnsmasq", 0)

		err := os.MkdirAll(filepath.Dir(darwin.dnsmasqConfigDirectory), 0o755)
		if err != nil {
			test.Fatal(err)
		}

		err = os.WriteFile(darwin.dnsmasqConfigDirectory, nil, 0o644)
		if err != nil {
			test.Fatal(err)
		}

		err = darwin.writeDnsmasqConfig()

		wantPrefix := "create " + darwin.dnsmasqConfigDirectory + ": "
		if !strings.HasPrefix(errorMessage(err), wantPrefix) {
			test.Errorf("error = %q, want prefix %q", errorMessage(err), wantPrefix)
		}

		commandtest.AssertNoCalls(test, dnsmasqLogPath)
	})

	test.Run("returns write error without validating config", func(test *testing.T) {
		darwin := newTestDarwin(test)
		dnsmasqLogPath := commandtest.InstallFakeCommand(test, "dnsmasq", 0)

		err := os.MkdirAll(darwin.dnsmasqConfigPath, 0o755)
		if err != nil {
			test.Fatal(err)
		}

		err = darwin.writeDnsmasqConfig()

		wantPrefix := "write " + darwin.dnsmasqConfigPath + ": "
		if !strings.HasPrefix(errorMessage(err), wantPrefix) {
			test.Errorf("error = %q, want prefix %q", errorMessage(err), wantPrefix)
		}

		commandtest.AssertNoCalls(test, dnsmasqLogPath)
	})

	test.Run("returns validation error with context", func(test *testing.T) {
		darwin := newTestDarwin(test)
		commandtest.InstallFakeCommand(test, "dnsmasq", 1)

		err := darwin.writeDnsmasqConfig()

		if wantErrorMessage := "validate dnsmasq config: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})
}

func TestDarwinWriteResolverConfig(test *testing.T) {
	test.Run("routes test domain to dnsmasq port through resolver file", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		installLogPath := commandtest.InstallFakeCommand(test, "install", 0)
		teeLogPath, captureDirectory := commandtest.InstallFakeTee(test, "")

		err := (&Darwin{}).writeResolverConfig()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := commandtest.ReadCalls(test, installLogPath), []string{"-d -m 0755 /etc/resolver"}; !reflect.DeepEqual(got, want) {
			test.Errorf("install calls = %v, want %v", got, want)
		}

		if got, want := commandtest.ReadCalls(test, teeLogPath), []string{"/etc/resolver/test"}; !reflect.DeepEqual(got, want) {
			test.Errorf("tee calls = %v, want %v", got, want)
		}

		wantContent := "nameserver 127.0.0.1\n" +
			"port 5300\n"
		if got := commandtest.ReadCaptured(test, captureDirectory, "test"); got != wantContent {
			test.Errorf("written resolver = %q, want %q", got, wantContent)
		}
	})

	test.Run("returns directory error without writing resolver", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		commandtest.InstallFakeCommand(test, "install", 1)
		teeLogPath, _ := commandtest.InstallFakeTee(test, "")

		err := (&Darwin{}).writeResolverConfig()

		if wantErrorMessage := "install directory for /etc/resolver/test: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}

		commandtest.AssertNoCalls(test, teeLogPath)
	})

	test.Run("returns write error with file path", func(test *testing.T) {
		commandtest.InstallPassthroughSudo(test)
		commandtest.InstallFakeCommand(test, "install", 0)
		commandtest.InstallFakeTee(test, "/etc/resolver/test")

		err := (&Darwin{}).writeResolverConfig()

		if wantErrorMessage := "write config file /etc/resolver/test: write file: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})
}

func TestDarwinRestartDnsmasq(test *testing.T) {
	test.Run("restarts dnsmasq brew service", func(test *testing.T) {
		brew := &fakeBrew{}

		err := (&Darwin{brew: brew}).restartDnsmasq()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if want := []string{"dnsmasq"}; !reflect.DeepEqual(brew.restartedServices, want) {
			test.Errorf("restarted services = %v, want %v", brew.restartedServices, want)
		}
	})

	test.Run("returns restart error with context", func(test *testing.T) {
		restartError := errors.New("exit status 1")

		err := (&Darwin{brew: &fakeBrew{restartError: restartError}}).restartDnsmasq()

		if !errors.Is(err, restartError) {
			test.Errorf("error = %v, want %v", err, restartError)
		}

		if wantErrorMessage := "restart dnsmasq: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})
}

func TestDarwinConfigure(test *testing.T) {
	test.Run("runs every step before resolution check in order", func(test *testing.T) {
		darwin := newTestDarwin(test)
		brew := &fakeBrew{restartError: errors.New("stop before resolution check")}
		darwin.brew = brew
		dnsmasqLogPath := commandtest.InstallFakeCommand(test, "dnsmasq", 0)
		commandtest.InstallPassthroughSudo(test)
		commandtest.InstallFakeCommand(test, "install", 0)
		teeLogPath, _ := commandtest.InstallFakeTee(test, "")

		err := darwin.Configure()

		if wantErrorMessage := "restart dnsmasq: stop before resolution check"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}

		if got := readFile(test, darwin.dnsmasqConfigPath); !strings.HasPrefix(got, "port=5300\n") {
			test.Errorf("dnsmasq config = %q, want devhosts config", got)
		}

		if calls := commandtest.ReadCalls(test, dnsmasqLogPath); len(calls) != 1 || !strings.HasPrefix(calls[0], "--test ") {
			test.Errorf("dnsmasq calls = %v, want one validation", calls)
		}

		if got, want := commandtest.ReadCalls(test, teeLogPath), []string{"/etc/resolver/test"}; !reflect.DeepEqual(got, want) {
			test.Errorf("tee calls = %v, want %v", got, want)
		}

		if want := []string{"dnsmasq"}; !reflect.DeepEqual(brew.restartedServices, want) {
			test.Errorf("restarted services = %v, want %v", brew.restartedServices, want)
		}

		if want := []string{"is installed: dnsmasq", "install: dnsmasq"}; !reflect.DeepEqual(brew.calls, want) {
			test.Errorf("brew calls = %q, want %q", brew.calls, want)
		}
	})

	test.Run("stops at install error without touching anything else", func(test *testing.T) {
		darwin := newTestDarwin(test)
		installError := errors.New("brew failed")
		brew := &fakeBrew{installError: installError}
		darwin.brew = brew
		dnsmasqLogPath := commandtest.InstallFakeCommand(test, "dnsmasq", 0)
		commandtest.InstallPassthroughSudo(test)
		teeLogPath, _ := commandtest.InstallFakeTee(test, "")

		if err := darwin.Configure(); !errors.Is(err, installError) {
			test.Errorf("error = %v, want %v", err, installError)
		}

		if _, err := os.Stat(darwin.dnsmasqConfigPath); !errors.Is(err, os.ErrNotExist) {
			test.Errorf("dnsmasq config exists, want not written: %v", err)
		}

		commandtest.AssertNoCalls(test, dnsmasqLogPath)
		commandtest.AssertNoCalls(test, teeLogPath)

		if len(brew.restartedServices) != 0 {
			test.Errorf("restarted services = %v, want none", brew.restartedServices)
		}
	})

	test.Run("stops at directory error without touching anything else", func(test *testing.T) {
		darwin := newTestDarwin(test)
		brew := &fakeBrew{}
		darwin.brew = brew
		dnsmasqLogPath := commandtest.InstallFakeCommand(test, "dnsmasq", 0)
		commandtest.InstallPassthroughSudo(test)
		teeLogPath, _ := commandtest.InstallFakeTee(test, "")

		err := os.MkdirAll(filepath.Dir(darwin.dnsmasqConfigDirectory), 0o755)
		if err != nil {
			test.Fatal(err)
		}

		err = os.WriteFile(darwin.dnsmasqConfigDirectory, nil, 0o644)
		if err != nil {
			test.Fatal(err)
		}

		err = darwin.Configure()

		wantPrefix := "create " + darwin.dnsmasqConfigDirectory + ": "
		if !strings.HasPrefix(errorMessage(err), wantPrefix) {
			test.Errorf("error = %q, want prefix %q", errorMessage(err), wantPrefix)
		}

		commandtest.AssertNoCalls(test, dnsmasqLogPath)
		commandtest.AssertNoCalls(test, teeLogPath)

		if len(brew.restartedServices) != 0 {
			test.Errorf("restarted services = %v, want none", brew.restartedServices)
		}
	})

	test.Run("stops at validation error without touching resolver or service", func(test *testing.T) {
		darwin := newTestDarwin(test)
		brew := &fakeBrew{}
		darwin.brew = brew
		commandtest.InstallFakeCommand(test, "dnsmasq", 1)
		commandtest.InstallPassthroughSudo(test)
		installLogPath := commandtest.InstallFakeCommand(test, "install", 0)
		teeLogPath, _ := commandtest.InstallFakeTee(test, "")

		err := darwin.Configure()

		if wantErrorMessage := "validate dnsmasq config: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}

		commandtest.AssertNoCalls(test, installLogPath)
		commandtest.AssertNoCalls(test, teeLogPath)

		if len(brew.restartedServices) != 0 {
			test.Errorf("restarted services = %v, want none", brew.restartedServices)
		}
	})
}

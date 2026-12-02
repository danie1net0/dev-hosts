package dnsmasq

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/command/commandtest"
	"gitlab.com/danie1net0/dev-hosts/internal/packagemanager"
)

var _ Brew = (*packagemanager.Brew)(nil)

type fakeBrew struct {
	prefix            string
	prefixError       error
	restartError      error
	restartedServices []string
}

func (brew *fakeBrew) Prefix() (string, error) {
	return brew.prefix, brew.prefixError
}

func (brew *fakeBrew) RestartService(service string) error {
	brew.restartedServices = append(brew.restartedServices, service)

	return brew.restartError
}

func newTestDarwin(test *testing.T, mainConfigContent string) *Darwin {
	test.Helper()

	prefix := test.TempDir()

	err := os.MkdirAll(filepath.Join(prefix, "etc"), 0o755)
	if err != nil {
		test.Fatal(err)
	}

	darwin, err := NewDarwin(&fakeBrew{prefix: prefix})
	if err != nil {
		test.Fatal(err)
	}

	err = os.WriteFile(darwin.mainConfigPath, []byte(mainConfigContent), 0o644)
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

func TestDarwinEnableConfigDirectory(test *testing.T) {
	testCases := []struct {
		name        string
		content     string
		wantContent func(configDirectoryLine string) string
	}{
		{
			name:    "appends conf-dir line to config ending with newline",
			content: "# dnsmasq config\n",
			wantContent: func(configDirectoryLine string) string {
				return "# dnsmasq config\n" + configDirectoryLine + "\n"
			},
		},
		{
			name:    "adds missing newline before conf-dir line",
			content: "port=53",
			wantContent: func(configDirectoryLine string) string {
				return "port=53\n" + configDirectoryLine + "\n"
			},
		},
		{
			name:    "writes only conf-dir line to empty config",
			content: "",
			wantContent: func(configDirectoryLine string) string {
				return configDirectoryLine + "\n"
			},
		},
		{
			name:    "appends conf-dir line when only commented line exists",
			content: "#conf-dir=/opt/homebrew/etc/dnsmasq.d/,*.conf\n",
			wantContent: func(configDirectoryLine string) string {
				return "#conf-dir=/opt/homebrew/etc/dnsmasq.d/,*.conf\n" + configDirectoryLine + "\n"
			},
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			darwin := newTestDarwin(test, testCase.content)
			configDirectoryLine := "conf-dir=" + darwin.dnsmasqConfigDirectory + "/,*.conf"

			err := darwin.enableConfigDirectory()
			if err != nil {
				test.Fatalf("unexpected error: %v", err)
			}

			want := testCase.wantContent(configDirectoryLine)
			if got := readFile(test, darwin.mainConfigPath); got != want {
				test.Errorf("main config = %q, want %q", got, want)
			}

			info, err := os.Stat(darwin.dnsmasqConfigDirectory)
			if err != nil || !info.IsDir() {
				test.Errorf("config directory %s was not created: %v", darwin.dnsmasqConfigDirectory, err)
			}
		})
	}

	test.Run("keeps config unchanged when conf-dir line already exists", func(test *testing.T) {
		darwin := newTestDarwin(test, "")
		content := "port=53\n  conf-dir=" + darwin.dnsmasqConfigDirectory + "/,*.conf  \n"

		err := os.WriteFile(darwin.mainConfigPath, []byte(content), 0o644)
		if err != nil {
			test.Fatal(err)
		}

		err = darwin.enableConfigDirectory()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got := readFile(test, darwin.mainConfigPath); got != content {
			test.Errorf("main config = %q, want unchanged %q", got, content)
		}
	})

	test.Run("does not duplicate conf-dir line when run twice", func(test *testing.T) {
		darwin := newTestDarwin(test, "# dnsmasq config\n")

		for range 2 {
			err := darwin.enableConfigDirectory()
			if err != nil {
				test.Fatalf("unexpected error: %v", err)
			}
		}

		if count := strings.Count(readFile(test, darwin.mainConfigPath), "conf-dir="); count != 1 {
			test.Errorf("conf-dir lines = %d, want 1", count)
		}
	})

	test.Run("returns read error when main config is missing", func(test *testing.T) {
		darwin := newTestDarwin(test, "")

		err := os.Remove(darwin.mainConfigPath)
		if err != nil {
			test.Fatal(err)
		}

		err = darwin.enableConfigDirectory()

		if !errors.Is(err, os.ErrNotExist) {
			test.Errorf("error = %v, want %v", err, os.ErrNotExist)
		}

		wantPrefix := "read " + darwin.mainConfigPath + ": "
		if !strings.HasPrefix(errorMessage(err), wantPrefix) {
			test.Errorf("error = %q, want prefix %q", errorMessage(err), wantPrefix)
		}
	})

	test.Run("returns directory error when config directory path is a file", func(test *testing.T) {
		darwin := newTestDarwin(test, "")

		err := os.WriteFile(darwin.dnsmasqConfigDirectory, nil, 0o644)
		if err != nil {
			test.Fatal(err)
		}

		err = darwin.enableConfigDirectory()

		wantPrefix := "create " + darwin.dnsmasqConfigDirectory + ": "
		if !strings.HasPrefix(errorMessage(err), wantPrefix) {
			test.Errorf("error = %q, want prefix %q", errorMessage(err), wantPrefix)
		}
	})

	test.Run("returns write error when main config is read only", func(test *testing.T) {
		darwin := newTestDarwin(test, "# dnsmasq config\n")

		err := os.Chmod(darwin.mainConfigPath, 0o444)
		if err != nil {
			test.Fatal(err)
		}

		err = darwin.enableConfigDirectory()

		if !errors.Is(err, os.ErrPermission) {
			test.Errorf("error = %v, want %v", err, os.ErrPermission)
		}

		wantPrefix := "write " + darwin.mainConfigPath + ": "
		if !strings.HasPrefix(errorMessage(err), wantPrefix) {
			test.Errorf("error = %q, want prefix %q", errorMessage(err), wantPrefix)
		}
	})
}

func TestDarwinWriteDnsmasqConfig(test *testing.T) {
	test.Run("writes dnsmasq config and validates main config", func(test *testing.T) {
		darwin := newTestDarwin(test, "")
		dnsmasqLogPath := commandtest.InstallFakeCommand(test, "dnsmasq", 0)

		err := os.MkdirAll(darwin.dnsmasqConfigDirectory, 0o755)
		if err != nil {
			test.Fatal(err)
		}

		err = darwin.writeDnsmasqConfig()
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

		want := []string{"--test --conf-file=" + darwin.mainConfigPath}
		if got := commandtest.ReadCalls(test, dnsmasqLogPath); !reflect.DeepEqual(got, want) {
			test.Errorf("dnsmasq calls = %v, want %v", got, want)
		}
	})

	test.Run("replaces existing dnsmasq config", func(test *testing.T) {
		darwin := newTestDarwin(test, "")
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

	test.Run("returns write error without validating config", func(test *testing.T) {
		darwin := newTestDarwin(test, "")
		dnsmasqLogPath := commandtest.InstallFakeCommand(test, "dnsmasq", 0)

		err := darwin.writeDnsmasqConfig()

		if !errors.Is(err, os.ErrNotExist) {
			test.Errorf("error = %v, want %v", err, os.ErrNotExist)
		}

		wantPrefix := "write " + darwin.dnsmasqConfigPath + ": "
		if !strings.HasPrefix(errorMessage(err), wantPrefix) {
			test.Errorf("error = %q, want prefix %q", errorMessage(err), wantPrefix)
		}

		commandtest.AssertNoCalls(test, dnsmasqLogPath)
	})

	test.Run("returns validation error with context", func(test *testing.T) {
		darwin := newTestDarwin(test, "")
		commandtest.InstallFakeCommand(test, "dnsmasq", 1)

		err := os.MkdirAll(darwin.dnsmasqConfigDirectory, 0o755)
		if err != nil {
			test.Fatal(err)
		}

		err = darwin.writeDnsmasqConfig()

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

		if wantErrorMessage := "write config file /etc/resolver/test: exit status 1"; errorMessage(err) != wantErrorMessage {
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
		darwin := newTestDarwin(test, "")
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

		wantMainConfig := "conf-dir=" + darwin.dnsmasqConfigDirectory + "/,*.conf\n"
		if got := readFile(test, darwin.mainConfigPath); got != wantMainConfig {
			test.Errorf("main config = %q, want %q", got, wantMainConfig)
		}

		if got := readFile(test, darwin.dnsmasqConfigPath); !strings.HasPrefix(got, "port=5300\n") {
			test.Errorf("dnsmasq config = %q, want devhosts config", got)
		}

		if got, want := commandtest.ReadCalls(test, dnsmasqLogPath), []string{"--test --conf-file=" + darwin.mainConfigPath}; !reflect.DeepEqual(got, want) {
			test.Errorf("dnsmasq calls = %v, want %v", got, want)
		}

		if got, want := commandtest.ReadCalls(test, teeLogPath), []string{"/etc/resolver/test"}; !reflect.DeepEqual(got, want) {
			test.Errorf("tee calls = %v, want %v", got, want)
		}

		if want := []string{"dnsmasq"}; !reflect.DeepEqual(brew.restartedServices, want) {
			test.Errorf("restarted services = %v, want %v", brew.restartedServices, want)
		}
	})

	test.Run("stops at read error without writing anything", func(test *testing.T) {
		darwin := newTestDarwin(test, "")
		brew := &fakeBrew{}
		darwin.brew = brew
		dnsmasqLogPath := commandtest.InstallFakeCommand(test, "dnsmasq", 0)
		commandtest.InstallPassthroughSudo(test)
		teeLogPath, _ := commandtest.InstallFakeTee(test, "")

		err := os.Remove(darwin.mainConfigPath)
		if err != nil {
			test.Fatal(err)
		}

		if err := darwin.Configure(); !errors.Is(err, os.ErrNotExist) {
			test.Errorf("error = %v, want %v", err, os.ErrNotExist)
		}

		commandtest.AssertNoCalls(test, dnsmasqLogPath)
		commandtest.AssertNoCalls(test, teeLogPath)

		if len(brew.restartedServices) != 0 {
			test.Errorf("restarted services = %v, want none", brew.restartedServices)
		}
	})

	test.Run("stops at validation error without touching resolver or service", func(test *testing.T) {
		darwin := newTestDarwin(test, "")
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

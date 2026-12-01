package dnsmasq

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/packagemanager"
)

var _ Brew = (*packagemanager.Brew)(nil)

type fakeBrew struct {
	prefix      string
	prefixError error
}

func (brew *fakeBrew) Prefix() (string, error) {
	return brew.prefix, brew.prefixError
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
		darwin, err := NewDarwin(&fakeBrew{prefix: "/opt/homebrew"})
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		want := Darwin{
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

func TestDarwinConfigure(test *testing.T) {
	test.Run("enables config directory", func(test *testing.T) {
		darwin := newTestDarwin(test, "")

		err := darwin.Configure()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		want := "conf-dir=" + darwin.dnsmasqConfigDirectory + "/,*.conf\n"
		if got := readFile(test, darwin.mainConfigPath); got != want {
			test.Errorf("main config = %q, want %q", got, want)
		}
	})

	test.Run("returns step error", func(test *testing.T) {
		darwin := newTestDarwin(test, "")

		err := os.Remove(darwin.mainConfigPath)
		if err != nil {
			test.Fatal(err)
		}

		if err := darwin.Configure(); !errors.Is(err, os.ErrNotExist) {
			test.Errorf("error = %v, want %v", err, os.ErrNotExist)
		}
	})
}

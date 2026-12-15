package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command/commandtest"
	"gitlab.com/danie1net0/dev-hosts/internal/setup"
	"gitlab.com/danie1net0/dev-hosts/internal/site"
	"gitlab.com/danie1net0/dev-hosts/internal/tool/frankenphp"
)

type fakeSitesProvider struct {
	sitesDirectory string
	webServer      setup.WebServer
	webServerError error
	webServerCalls int
}

func (provider *fakeSitesProvider) Registry() *site.Registry {
	return site.NewRegistry(provider.sitesDirectory)
}

func (provider *fakeSitesProvider) SitesDirectory() string {
	return provider.sitesDirectory
}

func (provider *fakeSitesProvider) WebServer() (setup.WebServer, error) {
	provider.webServerCalls++

	if provider.webServerError != nil {
		return nil, provider.webServerError
	}

	return provider.webServer, nil
}

func executeSites(provider sitesProvider, arguments ...string) commandResult {
	return executeCommand(newSitesCommand(provider), arguments...)
}

func linkProvider(test *testing.T, webServer *fakeWebServer) *fakeSitesProvider {
	test.Helper()

	sitesDirectory := filepath.Join(test.TempDir(), "sites")

	err := os.MkdirAll(sitesDirectory, 0o755)
	if err != nil {
		test.Fatal(err)
	}

	return &fakeSitesProvider{sitesDirectory: sitesDirectory, webServer: webServer}
}

func unusedSitesProvider(test *testing.T) *fakeSitesProvider {
	test.Helper()

	provider := &fakeSitesProvider{sitesDirectory: filepath.Join(test.TempDir(), "sites")}

	test.Cleanup(func() {
		if provider.webServerCalls != 0 {
			test.Errorf("WebServer calls = %d, want 0", provider.webServerCalls)
		}
	})

	return provider
}

func projectDirectory(test *testing.T, name string) string {
	test.Helper()

	directory := filepath.Join(test.TempDir(), name)

	err := os.MkdirAll(directory, 0o755)
	if err != nil {
		test.Fatal(err)
	}

	test.Chdir(directory)

	return directory
}

func TestSitesCommand(test *testing.T) {
	test.Run("shows help with subcommands without detecting operating system", func(test *testing.T) {
		result := executeSites(unusedSitesProvider(test), "sites")

		if result.err != nil {
			test.Errorf("error = %v, want nil", result.err)
		}

		for _, want := range []string{"devhosts sites [command]", "link", "list", "unlink"} {
			if !strings.Contains(result.output, want) {
				test.Errorf("output = %q, want %q", result.output, want)
			}
		}
	})

	test.Run("returns error for unknown subcommand", func(test *testing.T) {
		result := executeSites(unusedSitesProvider(test), "sites", "lnik")

		if wantErrorMessage := `unknown command "lnik" for "devhosts sites"`; errorMessage(result.err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(result.err), wantErrorMessage)
		}
	})
}

func TestSiteName(test *testing.T) {
	testCases := []struct {
		name             string
		arguments        []string
		currentDirectory string
		want             string
	}{
		{name: "uses given name", arguments: []string{"shop"}, currentDirectory: "/projects/my-project", want: "shop"},
		{name: "uses current directory name without arguments", arguments: nil, currentDirectory: "/projects/My Project", want: "My Project"},
		{name: "keeps given name as typed", arguments: []string{"My_App"}, currentDirectory: "/projects/shop", want: "My_App"},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			if got := siteName(testCase.arguments, testCase.currentDirectory); got != testCase.want {
				test.Errorf("site name = %q, want %q", got, testCase.want)
			}
		})
	}
}

func writeSite(test *testing.T, sitesDirectory string, fileName string, content string) {
	test.Helper()

	err := os.MkdirAll(sitesDirectory, 0o755)
	if err != nil {
		test.Fatal(err)
	}

	err = os.WriteFile(filepath.Join(sitesDirectory, fileName), []byte(content), 0o644)
	if err != nil {
		test.Fatal(err)
	}
}

func TestDefaultSitesProvider(test *testing.T) {
	test.Run("is built from environment", func(test *testing.T) {
		want := defaultSitesProvider{httpClient: testClient, paths: testPaths}

		if got := newSitesProvider(testEnvironment); got != want {
			test.Errorf("provider = %+v, want %+v", got, want)
		}
	})

	test.Run("exposes sites directory", func(test *testing.T) {
		provider := defaultSitesProvider{paths: testPaths}

		if got := provider.SitesDirectory(); got != testPaths.sitesDirectory {
			test.Errorf("sites directory = %q, want %q", got, testPaths.sitesDirectory)
		}
	})

	test.Run("reads registry from sites directory", func(test *testing.T) {
		sitesDirectory := filepath.Join(test.TempDir(), "sites")
		writeSite(test, sitesDirectory, "shop.caddyfile", "http://shop.test {\n\troot * \"/projects/shop\"\n}\n")
		provider := defaultSitesProvider{paths: globalPaths{sitesDirectory: sitesDirectory}}

		sites, err := provider.Registry().Sites()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if len(sites) != 1 || sites[0].Name() != "shop" {
			test.Errorf("sites = %+v, want shop", sites)
		}
	})

	test.Run("builds web server for detected operating system", func(test *testing.T) {
		commandtest.InstallFakeCommandWithOutput(test, "brew", "/opt/homebrew\n", 0)
		provider := defaultSitesProvider{httpClient: testClient, paths: testPaths}

		webServer, err := provider.WebServer()

		wantWebServer, wantError := frankenphp.New(detectedOperatingSystem(test), testClient, testPaths.sitesDirectory)
		if errorMessage(err) != errorMessage(wantError) {
			test.Errorf("error = %q, want %q", errorMessage(err), errorMessage(wantError))
		}

		if reflect.TypeOf(webServer) != reflect.TypeOf(wantWebServer) {
			test.Errorf("web server = %T, want %T", webServer, wantWebServer)
		}
	})
}

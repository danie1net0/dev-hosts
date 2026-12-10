package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/setup"
)

func linkDependencies(test *testing.T, webServer *fakeWebServer) commandDependencies {
	test.Helper()

	sitesDirectory := filepath.Join(test.TempDir(), "sites")

	err := os.MkdirAll(sitesDirectory, 0o755)
	if err != nil {
		test.Fatal(err)
	}

	dependencies := dependenciesWith(debianOperatingSystem(), setup.Services{WebServer: webServer, DNSMasq: &fakeDNSMasq{}, Composer: &fakeComposer{}})
	dependencies.paths = globalPaths{sitesDirectory: sitesDirectory}

	return dependencies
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
		result := executeCommand(unusedDependencies(test), "sites")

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
		result := executeCommand(unusedDependencies(test), "sites", "lnik")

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

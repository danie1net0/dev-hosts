package cli

import (
	"errors"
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

	dependencies := dependenciesWith(debianOperatingSystem(), setup.Services{WebServer: webServer, DNSMasq: &fakeDNSMasq{}})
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

		for _, want := range []string{"devhosts sites [command]", "link", "list"} {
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

func TestSitesLinkCommand(test *testing.T) {
	test.Run("links current directory using its name as default", func(test *testing.T) {
		webServer := &fakeWebServer{}
		dependencies := linkDependencies(test, webServer)
		directory := projectDirectory(test, "My Project")

		result := executeCommand(dependencies, "sites", "link")

		if result.err != nil {
			test.Fatalf("error = %v, want nil", result.err)
		}

		content, err := os.ReadFile(filepath.Join(dependencies.paths.sitesDirectory, "my-project.caddyfile"))
		if err != nil {
			test.Fatalf("site caddyfile missing: %v", err)
		}

		if !strings.HasPrefix(string(content), "http://my-project.test {\n") {
			test.Errorf("caddyfile = %q, want my-project.test site", content)
		}

		if !strings.Contains(string(content), `root * "`+directory+`"`) {
			test.Errorf("caddyfile = %q, want root %q", content, directory)
		}

		if webServer.reloadCalls != 1 {
			test.Errorf("reload calls = %d, want 1", webServer.reloadCalls)
		}

		if want := "Linking site...\nLinked http://my-project.test -> " + directory + "\n"; result.output != want {
			test.Errorf("output = %q, want %q", result.output, want)
		}
	})

	test.Run("shows public directory as served path", func(test *testing.T) {
		dependencies := linkDependencies(test, &fakeWebServer{})
		directory := projectDirectory(test, "shop")

		err := os.MkdirAll(filepath.Join(directory, "public"), 0o755)
		if err != nil {
			test.Fatal(err)
		}

		err = os.WriteFile(filepath.Join(directory, "public", "index.php"), []byte("<?php"), 0o644)
		if err != nil {
			test.Fatal(err)
		}

		result := executeCommand(dependencies, "sites", "link")

		if result.err != nil {
			test.Fatalf("error = %v, want nil", result.err)
		}

		if want := "Linked http://shop.test -> " + filepath.Join(directory, "public") + "\n"; !strings.HasSuffix(result.output, want) {
			test.Errorf("output = %q, want suffix %q", result.output, want)
		}
	})

	test.Run("links current directory with given name", func(test *testing.T) {
		webServer := &fakeWebServer{}
		dependencies := linkDependencies(test, webServer)
		projectDirectory(test, "my-project")

		result := executeCommand(dependencies, "sites", "link", "shop")

		if result.err != nil {
			test.Fatalf("error = %v, want nil", result.err)
		}

		if _, err := os.Stat(filepath.Join(dependencies.paths.sitesDirectory, "shop.caddyfile")); err != nil {
			test.Errorf("shop caddyfile missing: %v", err)
		}

		if _, err := os.Stat(filepath.Join(dependencies.paths.sitesDirectory, "my-project.caddyfile")); !os.IsNotExist(err) {
			test.Errorf("directory name caddyfile exists, want only given name: %v", err)
		}

		if want := "Linked http://shop.test -> "; !strings.Contains(result.output, want) {
			test.Errorf("output = %q, want %q", result.output, want)
		}
	})

	test.Run("returns error without reloading when name is already linked", func(test *testing.T) {
		webServer := &fakeWebServer{}
		dependencies := linkDependencies(test, webServer)
		projectDirectory(test, "shop")

		err := os.WriteFile(filepath.Join(dependencies.paths.sitesDirectory, "shop.caddyfile"), []byte("http://shop.test {}\n"), 0o644)
		if err != nil {
			test.Fatal(err)
		}

		result := executeCommand(dependencies, "sites", "link")

		if wantErrorMessage := "DNS name shop is already in use"; errorMessage(result.err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(result.err), wantErrorMessage)
		}

		if webServer.reloadCalls != 0 {
			test.Errorf("reload calls = %d, want 0", webServer.reloadCalls)
		}

		if result.output != "" {
			test.Errorf("output = %q, want empty", result.output)
		}
	})

	test.Run("does not report success when reload fails", func(test *testing.T) {
		dependencies := linkDependencies(test, &fakeWebServer{reloadError: errors.New("exit status 1")})
		projectDirectory(test, "shop")

		result := executeCommand(dependencies, "sites", "link")

		if wantErrorMessage := "reload web server: exit status 1"; errorMessage(result.err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(result.err), wantErrorMessage)
		}

		if strings.Contains(result.output, "Linked") {
			test.Errorf("output = %q, want no success message", result.output)
		}
	})

	test.Run("rejects more than one name without detecting operating system", func(test *testing.T) {
		result := executeCommand(unusedDependencies(test), "sites", "link", "shop", "store")

		if wantErrorMessage := "accepts at most 1 arg(s), received 2"; errorMessage(result.err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(result.err), wantErrorMessage)
		}
	})

	test.Run("shows help without detecting operating system", func(test *testing.T) {
		result := executeCommand(unusedDependencies(test), "sites", "link", "--help")

		if result.err != nil {
			test.Errorf("error = %v, want nil", result.err)
		}

		if !strings.Contains(result.output, "devhosts sites link [name]") {
			test.Errorf("output = %q, want link usage", result.output)
		}
	})
}

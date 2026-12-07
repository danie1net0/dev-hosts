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

func listDependencies(test *testing.T) commandDependencies {
	test.Helper()

	dependencies := unusedDependencies(test)
	dependencies.paths = globalPaths{sitesDirectory: filepath.Join(test.TempDir(), "sites")}

	return dependencies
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

func TestSitesListCommand(test *testing.T) {
	test.Run("shows linked sites in table without detecting operating system", func(test *testing.T) {
		dependencies := listDependencies(test)
		writeSite(test, dependencies.paths.sitesDirectory, "shop.caddyfile", "http://shop.test {\n\troot * \"/projects/shop/public\"\n\tphp_server\n}\n")
		writeSite(test, dependencies.paths.sitesDirectory, "blog.caddyfile", "https://blog.test {\n\troot * \"/projects/My Blog\"\n\tphp_server\n}\n")

		result := executeCommand(dependencies, "sites", "list")

		if result.err != nil {
			test.Fatalf("error = %v, want nil", result.err)
		}

		want := "NAME  URL                PATH                   HTTPS\n" +
			"blog  https://blog.test  /projects/My Blog      yes\n" +
			"shop  http://shop.test   /projects/shop/public  no\n"
		if result.output != want {
			test.Errorf("output = %q, want %q", result.output, want)
		}
	})

	test.Run("lists site linked by link command", func(test *testing.T) {
		dependencies := linkDependencies(test, &fakeWebServer{})
		directory := projectDirectory(test, "My Project")

		linkResult := executeCommand(dependencies, "sites", "link")
		if linkResult.err != nil {
			test.Fatalf("link error = %v, want nil", linkResult.err)
		}

		result := executeCommand(dependencies, "sites", "list")

		if result.err != nil {
			test.Fatalf("error = %v, want nil", result.err)
		}

		if want := "my-project  http://my-project.test  " + directory + "  no\n"; !strings.HasSuffix(result.output, want) {
			test.Errorf("output = %q, want suffix %q", result.output, want)
		}
	})

	test.Run("shows message when sites directory does not exist", func(test *testing.T) {
		result := executeCommand(listDependencies(test), "sites", "list")

		if result.err != nil {
			test.Errorf("error = %v, want nil", result.err)
		}

		if want := "No sites linked with devhosts\n"; result.output != want {
			test.Errorf("output = %q, want %q", result.output, want)
		}
	})

	test.Run("shows message when sites directory has no site", func(test *testing.T) {
		dependencies := listDependencies(test)
		writeSite(test, dependencies.paths.sitesDirectory, "notes.txt", "not a site")

		result := executeCommand(dependencies, "sites", "list")

		if result.err != nil {
			test.Errorf("error = %v, want nil", result.err)
		}

		if want := "No sites linked with devhosts\n"; result.output != want {
			test.Errorf("output = %q, want %q", result.output, want)
		}
	})

	test.Run("returns error without table when site file is invalid", func(test *testing.T) {
		dependencies := listDependencies(test)
		writeSite(test, dependencies.paths.sitesDirectory, "shop.caddyfile", "shop.test {\n}\n")

		result := executeCommand(dependencies, "sites", "list")

		if wantErrorMessage := "read site shop.caddyfile: invalid address"; errorMessage(result.err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(result.err), wantErrorMessage)
		}

		if result.output != "" {
			test.Errorf("output = %q, want empty", result.output)
		}
	})

	test.Run("rejects arguments", func(test *testing.T) {
		result := executeCommand(listDependencies(test), "sites", "list", "shop")

		if wantErrorMessage := `unknown command "shop" for "devhosts sites list"`; errorMessage(result.err) != wantErrorMessage {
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

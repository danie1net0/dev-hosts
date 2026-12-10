package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/system"
	"gitlab.com/danie1net0/dev-hosts/internal/setup"
)

const shopCaddyfile = "http://shop.test {\n\troot * \"/projects/shop\"\n\tphp_server\n}\n"

func assertSiteFileMissing(test *testing.T, path string) {
	test.Helper()

	_, err := os.Lstat(path)
	if !errors.Is(err, fs.ErrNotExist) {
		test.Errorf("file %s: %v, want missing file", path, err)
	}
}

func assertSiteFileExists(test *testing.T, path string) {
	test.Helper()

	_, err := os.Lstat(path)
	if err != nil {
		test.Errorf("file %s: %v, want existing file", path, err)
	}
}

func TestSitesUnlinkCommand(test *testing.T) {
	test.Run("unlinks site with given name", func(test *testing.T) {
		webServer := &fakeWebServer{}
		dependencies := linkDependencies(test, webServer)
		shopPath := filepath.Join(dependencies.paths.sitesDirectory, "shop.caddyfile")
		writeSite(test, dependencies.paths.sitesDirectory, "shop.caddyfile", shopCaddyfile)

		result := executeCommand(dependencies, "sites", "unlink", "shop")

		if result.err != nil {
			test.Fatalf("error = %v, want nil", result.err)
		}

		assertSiteFileMissing(test, shopPath)

		if webServer.reloadCalls != 1 {
			test.Errorf("reload calls = %d, want 1", webServer.reloadCalls)
		}

		if want := "Unlinking site...\nUnlinked http://shop.test\n"; result.output != want {
			test.Errorf("output = %q, want %q", result.output, want)
		}
	})

	test.Run("unlinks current directory using its name as default", func(test *testing.T) {
		dependencies := linkDependencies(test, &fakeWebServer{})
		projectDirectory(test, "My Project")
		projectPath := filepath.Join(dependencies.paths.sitesDirectory, "my-project.caddyfile")
		writeSite(test, dependencies.paths.sitesDirectory, "my-project.caddyfile", "http://my-project.test {\n\troot * \"/projects/my-project\"\n}\n")

		result := executeCommand(dependencies, "sites", "unlink")

		if result.err != nil {
			test.Fatalf("error = %v, want nil", result.err)
		}

		assertSiteFileMissing(test, projectPath)

		if want := "Unlinked http://my-project.test\n"; !strings.HasSuffix(result.output, want) {
			test.Errorf("output = %q, want suffix %q", result.output, want)
		}
	})

	test.Run("unlinks site linked by link command", func(test *testing.T) {
		dependencies := linkDependencies(test, &fakeWebServer{})
		projectDirectory(test, "My Project")

		linkResult := executeCommand(dependencies, "sites", "link")
		if linkResult.err != nil {
			test.Fatalf("link error = %v, want nil", linkResult.err)
		}

		result := executeCommand(dependencies, "sites", "unlink", "My Project")

		if result.err != nil {
			test.Fatalf("error = %v, want nil", result.err)
		}

		listResult := executeCommand(dependencies, "sites", "list")

		if want := "No sites linked with devhosts\n"; listResult.output != want {
			test.Errorf("list output = %q, want %q", listResult.output, want)
		}
	})

	test.Run("returns error without reloading when site is not linked", func(test *testing.T) {
		webServer := &fakeWebServer{}
		dependencies := linkDependencies(test, webServer)

		result := executeCommand(dependencies, "sites", "unlink", "shop")

		if wantErrorMessage := "site shop is not linked"; errorMessage(result.err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(result.err), wantErrorMessage)
		}

		if webServer.reloadCalls != 0 {
			test.Errorf("reload calls = %d, want 0", webServer.reloadCalls)
		}

		if strings.Contains(result.output, "Unlinked") {
			test.Errorf("output = %q, want no success message", result.output)
		}
	})

	test.Run("does not report success when reload fails", func(test *testing.T) {
		dependencies := linkDependencies(test, &fakeWebServer{reloadError: errors.New("exit status 1")})
		writeSite(test, dependencies.paths.sitesDirectory, "shop.caddyfile", shopCaddyfile)

		result := executeCommand(dependencies, "sites", "unlink", "shop")

		if wantErrorMessage := "exit status 1"; errorMessage(result.err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(result.err), wantErrorMessage)
		}

		if strings.Contains(result.output, "Unlinked") {
			test.Errorf("output = %q, want no success message", result.output)
		}
	})

	test.Run("keeps site when operating system detection fails", func(test *testing.T) {
		dependencies := linkDependencies(test, &fakeWebServer{})
		dependencies.detect = func() (*system.OperatingSystem, error) {
			return nil, errors.New("windows is not supported yet")
		}
		shopPath := filepath.Join(dependencies.paths.sitesDirectory, "shop.caddyfile")
		writeSite(test, dependencies.paths.sitesDirectory, "shop.caddyfile", shopCaddyfile)

		result := executeCommand(dependencies, "sites", "unlink", "shop")

		if wantErrorMessage := "windows is not supported yet"; errorMessage(result.err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(result.err), wantErrorMessage)
		}

		assertSiteFileExists(test, shopPath)

		if result.output != "" {
			test.Errorf("output = %q, want empty", result.output)
		}
	})

	test.Run("keeps site when services cannot be created", func(test *testing.T) {
		dependencies := linkDependencies(test, &fakeWebServer{})
		dependencies.newServices = func(*system.OperatingSystem) (setup.Services, error) {
			return setup.Services{}, errors.New("services are not supported on arch")
		}
		shopPath := filepath.Join(dependencies.paths.sitesDirectory, "shop.caddyfile")
		writeSite(test, dependencies.paths.sitesDirectory, "shop.caddyfile", shopCaddyfile)

		result := executeCommand(dependencies, "sites", "unlink", "shop")

		if wantErrorMessage := "services are not supported on arch"; errorMessage(result.err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(result.err), wantErrorMessage)
		}

		assertSiteFileExists(test, shopPath)
	})

	test.Run("rejects more than one name without detecting operating system", func(test *testing.T) {
		result := executeCommand(unusedDependencies(test), "sites", "unlink", "shop", "store")

		if wantErrorMessage := "accepts at most 1 arg(s), received 2"; errorMessage(result.err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(result.err), wantErrorMessage)
		}
	})

	test.Run("shows help without detecting operating system", func(test *testing.T) {
		result := executeCommand(unusedDependencies(test), "sites", "unlink", "--help")

		if result.err != nil {
			test.Errorf("error = %v, want nil", result.err)
		}

		if !strings.Contains(result.output, "devhosts sites unlink [name]") {
			test.Errorf("output = %q, want unlink usage", result.output)
		}
	})
}

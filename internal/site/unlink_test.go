package site

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const shopCaddyfile = "http://shop.test {\n\troot * \"/projects/shop\"\n\tphp_server\n}\n"

func assertFileExists(test *testing.T, path string) {
	test.Helper()

	_, err := os.Lstat(path)
	if err != nil {
		test.Errorf("file %s: %v, want existing file", path, err)
	}
}

func assertFileMissing(test *testing.T, path string) {
	test.Helper()

	_, err := os.Lstat(path)
	if !errors.Is(err, fs.ErrNotExist) {
		test.Errorf("file %s: %v, want missing file", path, err)
	}
}

func TestRegistryUnlink(test *testing.T) {
	test.Run("removes caddyfile and reloads web server", func(test *testing.T) {
		sitesDirectory := test.TempDir()
		shopPath := filepath.Join(sitesDirectory, "shop.caddyfile")
		blogPath := filepath.Join(sitesDirectory, "blog.caddyfile")
		writeFile(test, shopPath, shopCaddyfile)
		writeFile(test, blogPath, "http://blog.test {\n\troot * \"/projects/blog\"\n\tphp_server\n}\n")
		webServer := &fakeWebServer{}

		unlinkedSite, err := NewRegistry(sitesDirectory).Unlink("shop", webServer)
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if unlinkedSite.Name() != "shop" || unlinkedSite.URL() != "http://shop.test" || unlinkedSite.Path() != "/projects/shop" {
			test.Errorf("unlinked site = %s %s %s, want shop http://shop.test /projects/shop", unlinkedSite.Name(), unlinkedSite.URL(), unlinkedSite.Path())
		}

		assertFileMissing(test, shopPath)
		assertFileExists(test, blogPath)

		if webServer.reloadCalls != 1 {
			test.Errorf("reload calls = %d, want 1", webServer.reloadCalls)
		}
	})

	test.Run("reloads web server after removing caddyfile", func(test *testing.T) {
		sitesDirectory := test.TempDir()
		shopPath := filepath.Join(sitesDirectory, "shop.caddyfile")
		writeFile(test, shopPath, shopCaddyfile)
		webServer := &fakeWebServer{}
		webServer.onReload = func() {
			assertFileMissing(test, shopPath)
		}

		_, err := NewRegistry(sitesDirectory).Unlink("shop", webServer)
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}
	})

	test.Run("unlinks site written by link using original name", func(test *testing.T) {
		sitesDirectory := test.TempDir()
		projectDirectory := makeDirectory(test, filepath.Join(test.TempDir(), "Açaí Shop"))

		linkedSite, err := NewSite("Açaí Shop", projectDirectory, sitesDirectory, HTTP, &fakeWebServer{})
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		err = linkedSite.Link()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		_, err = NewRegistry(sitesDirectory).Unlink("Açaí Shop", &fakeWebServer{})
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		assertFileMissing(test, filepath.Join(sitesDirectory, "acai-shop.caddyfile"))
	})

	test.Run("normalizes name before finding site", func(test *testing.T) {
		sitesDirectory := test.TempDir()
		shopPath := filepath.Join(sitesDirectory, "shop.caddyfile")
		writeFile(test, shopPath, shopCaddyfile)

		_, err := NewRegistry(sitesDirectory).Unlink("SHOP", &fakeWebServer{})
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		assertFileMissing(test, shopPath)
	})

	test.Run("does not remove caddyfile outside sites directory", func(test *testing.T) {
		rootDirectory := test.TempDir()
		sitesDirectory := makeDirectory(test, filepath.Join(rootDirectory, "sites"))
		outsidePath := filepath.Join(rootDirectory, "outside.caddyfile")
		writeFile(test, outsidePath, shopCaddyfile)
		webServer := &fakeWebServer{}

		_, err := NewRegistry(sitesDirectory).Unlink("../outside", webServer)

		if wantErrorMessage := "site outside is not linked"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}

		assertFileExists(test, outsidePath)

		if webServer.reloadCalls != 0 {
			test.Errorf("reload calls = %d, want 0", webServer.reloadCalls)
		}
	})

	test.Run("returns reload error unchanged after removing caddyfile", func(test *testing.T) {
		sitesDirectory := test.TempDir()
		shopPath := filepath.Join(sitesDirectory, "shop.caddyfile")
		writeFile(test, shopPath, shopCaddyfile)
		reloadError := errors.New("reload frankenphp: exit status 1")

		unlinkedSite, err := NewRegistry(sitesDirectory).Unlink("shop", &fakeWebServer{reloadError: reloadError})

		if unlinkedSite != nil {
			test.Errorf("unlinked site = %+v, want nil", unlinkedSite)
		}

		if err != reloadError {
			test.Errorf("error = %v, want %v", err, reloadError)
		}

		assertFileMissing(test, shopPath)
	})

	test.Run("returns remove error with normalized name without reloading", func(test *testing.T) {
		sitesDirectory := test.TempDir()
		shopPath := filepath.Join(sitesDirectory, "shop.caddyfile")
		writeFile(test, shopPath, shopCaddyfile)

		err := os.Chmod(sitesDirectory, 0o555)
		if err != nil {
			test.Fatal(err)
		}

		test.Cleanup(func() {
			if err := os.Chmod(sitesDirectory, 0o755); err != nil {
				test.Error(err)
			}
		})

		webServer := &fakeWebServer{}

		_, err = NewRegistry(sitesDirectory).Unlink("Shop", webServer)

		if !errors.Is(err, fs.ErrPermission) {
			test.Errorf("error = %v, want %v", err, fs.ErrPermission)
		}

		if wantPrefix := "unlink site shop: "; !strings.HasPrefix(errorMessage(err), wantPrefix) {
			test.Errorf("error = %q, want prefix %q", errorMessage(err), wantPrefix)
		}

		assertFileExists(test, shopPath)

		if webServer.reloadCalls != 0 {
			test.Errorf("reload calls = %d, want 0", webServer.reloadCalls)
		}
	})

	errorCases := []struct {
		name             string
		siteName         string
		files            map[string]string
		missingDirectory bool
		wantErrorMessage string
	}{
		{
			name:             "returns error for empty name",
			siteName:         "",
			wantErrorMessage: "normalize site name: site name cannot be empty",
		},
		{
			name:             "returns error when name has no valid characters",
			siteName:         "!!!",
			wantErrorMessage: "normalize site name: site name has no valid characters",
		},
		{
			name:             "returns error when site is not linked",
			siteName:         "shop",
			files:            map[string]string{"blog.caddyfile": "http://blog.test {\n\troot * \"/projects/blog\"\n}\n"},
			wantErrorMessage: "site shop is not linked",
		},
		{
			name:             "returns error with normalized name when site is not linked",
			siteName:         "My Shop",
			wantErrorMessage: "site my-shop is not linked",
		},
		{
			name:             "returns error when sites directory does not exist",
			siteName:         "shop",
			missingDirectory: true,
			wantErrorMessage: "site shop is not linked",
		},
		{
			name:             "returns error for invalid caddyfile",
			siteName:         "shop",
			files:            map[string]string{"shop.caddyfile": "shop.test\n"},
			wantErrorMessage: "read site shop.caddyfile: invalid address",
		},
	}

	for _, errorCase := range errorCases {
		test.Run(errorCase.name, func(test *testing.T) {
			sitesDirectory := test.TempDir()

			for fileName, content := range errorCase.files {
				writeFile(test, filepath.Join(sitesDirectory, fileName), content)
			}

			if errorCase.missingDirectory {
				sitesDirectory = filepath.Join(sitesDirectory, "missing")
			}

			webServer := &fakeWebServer{}

			unlinkedSite, err := NewRegistry(sitesDirectory).Unlink(errorCase.siteName, webServer)

			if unlinkedSite != nil {
				test.Errorf("unlinked site = %+v, want nil", unlinkedSite)
			}

			if errorMessage(err) != errorCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), errorCase.wantErrorMessage)
			}

			for fileName := range errorCase.files {
				assertFileExists(test, filepath.Join(sitesDirectory, fileName))
			}

			if webServer.reloadCalls != 0 {
				test.Errorf("reload calls = %d, want 0", webServer.reloadCalls)
			}
		})
	}
}

package site

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSiteLink(test *testing.T) {
	test.Run("writes site caddyfile before reloading web server", func(test *testing.T) {
		sitesDirectory := test.TempDir()
		projectDirectory := test.TempDir()
		caddyfilePath := filepath.Join(sitesDirectory, "shop.caddyfile")
		webServer := &fakeWebServer{}
		webServer.onReload = func() {
			if _, err := os.Stat(caddyfilePath); err != nil {
				test.Errorf("caddyfile missing when web server reloads: %v", err)
			}
		}

		site, err := NewSite("shop", projectDirectory, sitesDirectory, HTTP, webServer)
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		err = site.Link()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		want := "http://shop.test {\n" +
			"\troot * \"" + projectDirectory + "\"\n" +
			"\tphp_server\n" +
			"}\n"
		if got := readFile(test, caddyfilePath); got != want {
			test.Errorf("caddyfile = %q, want %q", got, want)
		}

		info, err := os.Stat(caddyfilePath)
		if err != nil {
			test.Fatal(err)
		}

		if info.Mode().Perm() != 0o644 {
			test.Errorf("permissions = %o, want 644", info.Mode().Perm())
		}

		if webServer.reloadCalls != 1 {
			test.Errorf("reload calls = %d, want 1", webServer.reloadCalls)
		}
	})

	test.Run("quotes document root with spaces", func(test *testing.T) {
		sitesDirectory := test.TempDir()
		projectDirectory := makeDirectory(test, filepath.Join(test.TempDir(), "My Project"))

		site, err := NewSite("shop", projectDirectory, sitesDirectory, HTTP, &fakeWebServer{})
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		err = site.Link()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		want := "\troot * \"" + projectDirectory + "\"\n"
		if got := readFile(test, filepath.Join(sitesDirectory, "shop.caddyfile")); !strings.Contains(got, want) {
			test.Errorf("caddyfile = %q, want line %q", got, want)
		}
	})

	test.Run("returns write error without reloading web server", func(test *testing.T) {
		sitesDirectory := filepath.Join(test.TempDir(), "missing")
		webServer := &fakeWebServer{}

		site, err := NewSite("shop", test.TempDir(), sitesDirectory, HTTP, webServer)
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		err = site.Link()

		if !errors.Is(err, fs.ErrNotExist) {
			test.Errorf("error = %v, want %v", err, fs.ErrNotExist)
		}

		if !strings.HasPrefix(errorMessage(err), "create shop.caddyfile: ") {
			test.Errorf("error = %q, want create shop.caddyfile context", errorMessage(err))
		}

		if webServer.reloadCalls != 0 {
			test.Errorf("reload calls = %d, want 0", webServer.reloadCalls)
		}
	})

	test.Run("returns reload error unchanged", func(test *testing.T) {
		reloadError := errors.New("exit status 1")

		site, err := NewSite("shop", test.TempDir(), test.TempDir(), HTTP, &fakeWebServer{reloadError: reloadError})
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		err = site.Link()

		if err != reloadError {
			test.Errorf("error = %v, want %v", err, reloadError)
		}
	})
}

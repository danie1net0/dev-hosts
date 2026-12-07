package site

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestRegistrySites(test *testing.T) {
	test.Run("reads sites from caddyfiles in name order", func(test *testing.T) {
		sitesDirectory := test.TempDir()
		writeFile(test, filepath.Join(sitesDirectory, "shop.caddyfile"), "http://shop.test {\n\troot * \"/projects/shop/public\"\n\tphp_server\n}\n")
		writeFile(test, filepath.Join(sitesDirectory, "blog.caddyfile"), "https://blog.test {\n\troot * \"/projects/My Blog\"\n\tphp_server\n}\n")

		sites, err := NewRegistry(sitesDirectory).Sites()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		want := []struct {
			name     string
			url      string
			path     string
			useHTTPS bool
		}{
			{name: "blog", url: "https://blog.test", path: "/projects/My Blog", useHTTPS: true},
			{name: "shop", url: "http://shop.test", path: "/projects/shop/public", useHTTPS: false},
		}

		if len(sites) != len(want) {
			test.Fatalf("sites = %d, want %d", len(sites), len(want))
		}

		for index, wantSite := range want {
			linkedSite := sites[index]

			if linkedSite.Name() != wantSite.name {
				test.Errorf("sites[%d] name = %q, want %q", index, linkedSite.Name(), wantSite.name)
			}

			if linkedSite.URL() != wantSite.url {
				test.Errorf("sites[%d] url = %q, want %q", index, linkedSite.URL(), wantSite.url)
			}

			if linkedSite.Path() != wantSite.path {
				test.Errorf("sites[%d] path = %q, want %q", index, linkedSite.Path(), wantSite.path)
			}

			if linkedSite.UseHTTPS() != wantSite.useHTTPS {
				test.Errorf("sites[%d] use https = %t, want %t", index, linkedSite.UseHTTPS(), wantSite.useHTTPS)
			}
		}
	})

	test.Run("reads site written by link", func(test *testing.T) {
		sitesDirectory := test.TempDir()
		projectDirectory := makeDirectory(test, filepath.Join(test.TempDir(), "My Project"))

		linkedSite, err := NewSite("My Project", projectDirectory, sitesDirectory, HTTP, &fakeWebServer{})
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		err = linkedSite.Link()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		sites, err := NewRegistry(sitesDirectory).Sites()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if len(sites) != 1 {
			test.Fatalf("sites = %d, want 1", len(sites))
		}

		if sites[0].Name() != linkedSite.Name() || sites[0].URL() != linkedSite.URL() || sites[0].Path() != linkedSite.Path() {
			test.Errorf("read site = %s %s %s, want %s %s %s", sites[0].Name(), sites[0].URL(), sites[0].Path(), linkedSite.Name(), linkedSite.URL(), linkedSite.Path())
		}

		if want := filepath.Join(sitesDirectory, "my-project.caddyfile"); sites[0].caddyfilePath() != want {
			test.Errorf("caddyfile path = %q, want %q", sites[0].caddyfilePath(), want)
		}

		if want := filepath.Join(sitesDirectory, "my-project.caddyfile"); sites[0].caddyfileData.FilePath != want {
			test.Errorf("caddyfile data path = %q, want %q", sites[0].caddyfileData.FilePath, want)
		}

		if sites[0].caddyfileData.FileName != "my-project.caddyfile" {
			test.Errorf("caddyfile data name = %q, want %q", sites[0].caddyfileData.FileName, "my-project.caddyfile")
		}
	})

	test.Run("finds document root after other directives", func(test *testing.T) {
		sitesDirectory := test.TempDir()
		writeFile(test, filepath.Join(sitesDirectory, "shop.caddyfile"), "https://shop.test {\n\ttls internal\n\troot * \"/projects/shop\"\n\tphp_server\n}\n")

		sites, err := NewRegistry(sitesDirectory).Sites()
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if len(sites) != 1 || sites[0].Path() != "/projects/shop" {
			test.Errorf("sites = %+v, want shop with /projects/shop", sites)
		}
	})

	test.Run("returns no sites when directory does not exist", func(test *testing.T) {
		sites, err := NewRegistry(filepath.Join(test.TempDir(), "missing")).Sites()

		if err != nil {
			test.Errorf("error = %v, want nil", err)
		}

		if len(sites) != 0 {
			test.Errorf("sites = %d, want 0", len(sites))
		}
	})

	test.Run("ignores other files and directories", func(test *testing.T) {
		sitesDirectory := test.TempDir()
		writeFile(test, filepath.Join(sitesDirectory, "notes.txt"), "not a site")
		writeFile(test, filepath.Join(sitesDirectory, "shop.caddyfile.bak"), "not a site")
		makeDirectory(test, filepath.Join(sitesDirectory, "backup.caddyfile"))

		sites, err := NewRegistry(sitesDirectory).Sites()

		if err != nil {
			test.Errorf("error = %v, want nil", err)
		}

		if len(sites) != 0 {
			test.Errorf("sites = %d, want 0", len(sites))
		}
	})

	test.Run("returns error when sites directory is a file", func(test *testing.T) {
		sitesDirectory := filepath.Join(test.TempDir(), "sites")
		writeFile(test, sitesDirectory, "")

		sites, err := NewRegistry(sitesDirectory).Sites()

		if !errors.Is(err, syscall.ENOTDIR) {
			test.Errorf("error = %v, want %v", err, syscall.ENOTDIR)
		}

		if !strings.HasPrefix(errorMessage(err), "read sites directory: ") {
			test.Errorf("error = %q, want read sites directory context", errorMessage(err))
		}

		if sites != nil {
			test.Errorf("sites = %+v, want nil", sites)
		}
	})

	test.Run("returns error when caddyfile is a broken link", func(test *testing.T) {
		sitesDirectory := test.TempDir()

		err := os.Symlink(filepath.Join(sitesDirectory, "missing-target"), filepath.Join(sitesDirectory, "shop.caddyfile"))
		if err != nil {
			test.Fatal(err)
		}

		_, err = NewRegistry(sitesDirectory).Sites()

		if !errors.Is(err, fs.ErrNotExist) {
			test.Errorf("error = %v, want %v", err, fs.ErrNotExist)
		}

		if !strings.HasPrefix(errorMessage(err), "read site shop.caddyfile: ") {
			test.Errorf("error = %q, want read site context", errorMessage(err))
		}
	})

	errorCases := []struct {
		name             string
		content          string
		wantErrorMessage string
	}{
		{name: "empty file", content: "", wantErrorMessage: "read site shop.caddyfile: invalid address"},
		{name: "address without block", content: "http://shop.test\n\troot * \"/projects/shop\"\n", wantErrorMessage: "read site shop.caddyfile: invalid address"},
		{name: "address without scheme", content: "shop.test {\n\troot * \"/projects/shop\"\n}\n", wantErrorMessage: "read site shop.caddyfile: invalid address"},
		{name: "address without hostname", content: "http:// {\n\troot * \"/projects/shop\"\n}\n", wantErrorMessage: "read site shop.caddyfile: invalid address"},
		{name: "unknown scheme", content: "ftp://shop.test {\n\troot * \"/projects/shop\"\n}\n", wantErrorMessage: `read site shop.caddyfile: unknown scheme "ftp"`},
		{name: "missing document root", content: "http://shop.test {\n\tphp_server\n}\n", wantErrorMessage: "read site shop.caddyfile: missing document root"},
		{name: "empty document root", content: "http://shop.test {\n\troot * \"\"\n}\n", wantErrorMessage: "read site shop.caddyfile: missing document root"},
	}

	for _, errorCase := range errorCases {
		test.Run("returns error for "+errorCase.name, func(test *testing.T) {
			sitesDirectory := test.TempDir()
			writeFile(test, filepath.Join(sitesDirectory, "shop.caddyfile"), errorCase.content)

			sites, err := NewRegistry(sitesDirectory).Sites()

			if errorMessage(err) != errorCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), errorCase.wantErrorMessage)
			}

			if sites != nil {
				test.Errorf("sites = %+v, want nil", sites)
			}
		})
	}
}

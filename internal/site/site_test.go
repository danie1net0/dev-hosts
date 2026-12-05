package site

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeWebServer struct {
	reloadError error
	reloadCalls int
	onReload    func()
}

func (webServer *fakeWebServer) Reload() error {
	webServer.reloadCalls++

	if webServer.onReload != nil {
		webServer.onReload()
	}

	return webServer.reloadError
}

func makeDirectory(test *testing.T, path string) string {
	test.Helper()

	err := os.MkdirAll(path, 0o755)
	if err != nil {
		test.Fatal(err)
	}

	return path
}

func writeFile(test *testing.T, path string, content string) {
	test.Helper()

	makeDirectory(test, filepath.Dir(path))

	err := os.WriteFile(path, []byte(content), 0o644)
	if err != nil {
		test.Fatal(err)
	}
}

func readFile(test *testing.T, path string) string {
	test.Helper()

	content, err := os.ReadFile(path)
	if err != nil {
		test.Fatal(err)
	}

	return string(content)
}

func errorMessage(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}

func TestNewSite(test *testing.T) {
	test.Run("normalizes name into test domain", func(test *testing.T) {
		testCases := []struct {
			name       string
			wantName   string
			wantDomain string
		}{
			{name: "shop", wantName: "shop", wantDomain: "shop.test"},
			{name: "My Project", wantName: "my-project", wantDomain: "my-project.test"},
			{name: "café", wantName: "cafe", wantDomain: "cafe.test"},
			{name: "my.app", wantName: "my-app", wantDomain: "my-app.test"},
		}

		for _, testCase := range testCases {
			test.Run(testCase.name, func(test *testing.T) {
				site, err := NewSite(testCase.name, test.TempDir(), test.TempDir(), &fakeWebServer{})
				if err != nil {
					test.Fatalf("unexpected error: %v", err)
				}

				if site.name != testCase.wantName {
					test.Errorf("name = %q, want %q", site.name, testCase.wantName)
				}

				if site.domain != testCase.wantDomain {
					test.Errorf("domain = %q, want %q", site.domain, testCase.wantDomain)
				}
			})
		}
	})

	test.Run("serves public directory when it has index.php", func(test *testing.T) {
		projectDirectory := test.TempDir()
		writeFile(test, filepath.Join(projectDirectory, "public", "index.php"), "<?php")

		site, err := NewSite("shop", projectDirectory, test.TempDir(), &fakeWebServer{})
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if want := filepath.Join(projectDirectory, "public"); site.sitePath != want {
			test.Errorf("site path = %q, want %q", site.sitePath, want)
		}
	})

	test.Run("serves project directory when public has no index.php", func(test *testing.T) {
		projectDirectory := test.TempDir()
		makeDirectory(test, filepath.Join(projectDirectory, "public"))

		site, err := NewSite("shop", projectDirectory, test.TempDir(), &fakeWebServer{})
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if site.sitePath != projectDirectory {
			test.Errorf("site path = %q, want %q", site.sitePath, projectDirectory)
		}
	})

	test.Run("keeps caddyfile inside sites directory", func(test *testing.T) {
		sitesDirectory := test.TempDir()

		site, err := NewSite("My Project", test.TempDir(), sitesDirectory, &fakeWebServer{})
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if want := filepath.Join(sitesDirectory, "my-project.caddyfile"); site.caddyfileData.FilePath != want {
			test.Errorf("caddyfile path = %q, want %q", site.caddyfileData.FilePath, want)
		}
	})

	test.Run("returns error when name is already linked", func(test *testing.T) {
		sitesDirectory := test.TempDir()
		writeFile(test, filepath.Join(sitesDirectory, "shop.caddyfile"), "http://shop.test {}\n")

		site, err := NewSite("Shop", test.TempDir(), sitesDirectory, &fakeWebServer{})

		if wantErrorMessage := "DNS name shop is already in use"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}

		if site != nil {
			test.Errorf("site = %+v, want nil", site)
		}
	})

	errorCases := []struct {
		name             string
		siteName         string
		path             string
		wantErrorMessage string
	}{
		{
			name:             "returns error for empty name",
			siteName:         "",
			path:             "/projects/shop",
			wantErrorMessage: "normalize site name: site name cannot be empty",
		},
		{
			name:             "returns error when name has no valid character",
			siteName:         "___",
			path:             "/projects/shop",
			wantErrorMessage: "define site dns: site name cannot be empty",
		},
		{
			name:             "returns error for empty path",
			siteName:         "shop",
			path:             "",
			wantErrorMessage: "define site path: site path cannot be empty",
		},
	}

	for _, errorCase := range errorCases {
		test.Run(errorCase.name, func(test *testing.T) {
			site, err := NewSite(errorCase.siteName, errorCase.path, test.TempDir(), &fakeWebServer{})

			if errorMessage(err) != errorCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), errorCase.wantErrorMessage)
			}

			if site != nil {
				test.Errorf("site = %+v, want nil", site)
			}
		})
	}
}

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

		site, err := NewSite("shop", projectDirectory, sitesDirectory, webServer)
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

		site, err := NewSite("shop", projectDirectory, sitesDirectory, &fakeWebServer{})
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

		site, err := NewSite("shop", test.TempDir(), sitesDirectory, webServer)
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

	test.Run("returns reload error with context", func(test *testing.T) {
		reloadError := errors.New("exit status 1")

		site, err := NewSite("shop", test.TempDir(), test.TempDir(), &fakeWebServer{reloadError: reloadError})
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		err = site.Link()

		if !errors.Is(err, reloadError) {
			test.Errorf("error = %v, want %v", err, reloadError)
		}

		if wantErrorMessage := "reload web server: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})
}

func TestSchemeString(test *testing.T) {
	if got := HTTP.String(); got != "http" {
		test.Errorf("HTTP = %q, want %q", got, "http")
	}

	if got := HTTPS.String(); got != "https" {
		test.Errorf("HTTPS = %q, want %q", got, "https")
	}
}

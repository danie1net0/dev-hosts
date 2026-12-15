package cli

import (
	"strings"
	"testing"
)

func TestSitesListCommand(test *testing.T) {
	test.Run("shows linked sites in table without detecting operating system", func(test *testing.T) {
		provider := unusedSitesProvider(test)
		writeSite(test, provider.sitesDirectory, "shop.caddyfile", "http://shop.test {\n\troot * \"/projects/shop/public\"\n\tphp_server\n}\n")
		writeSite(test, provider.sitesDirectory, "blog.caddyfile", "https://blog.test {\n\troot * \"/projects/My Blog\"\n\tphp_server\n}\n")

		result := executeSites(provider, "sites", "list")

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
		provider := linkProvider(test, &fakeWebServer{})
		directory := projectDirectory(test, "My Project")

		linkResult := executeSites(provider, "sites", "link")
		if linkResult.err != nil {
			test.Fatalf("link error = %v, want nil", linkResult.err)
		}

		result := executeSites(provider, "sites", "list")

		if result.err != nil {
			test.Fatalf("error = %v, want nil", result.err)
		}

		if want := "my-project  http://my-project.test  " + directory + "  no\n"; !strings.HasSuffix(result.output, want) {
			test.Errorf("output = %q, want suffix %q", result.output, want)
		}
	})

	test.Run("shows message when sites directory does not exist", func(test *testing.T) {
		result := executeSites(unusedSitesProvider(test), "sites", "list")

		if result.err != nil {
			test.Errorf("error = %v, want nil", result.err)
		}

		if want := "No sites linked with devhosts\n"; result.output != want {
			test.Errorf("output = %q, want %q", result.output, want)
		}
	})

	test.Run("shows message when sites directory has no site", func(test *testing.T) {
		provider := unusedSitesProvider(test)
		writeSite(test, provider.sitesDirectory, "notes.txt", "not a site")

		result := executeSites(provider, "sites", "list")

		if result.err != nil {
			test.Errorf("error = %v, want nil", result.err)
		}

		if want := "No sites linked with devhosts\n"; result.output != want {
			test.Errorf("output = %q, want %q", result.output, want)
		}
	})

	test.Run("returns error without table when site file is invalid", func(test *testing.T) {
		provider := unusedSitesProvider(test)
		writeSite(test, provider.sitesDirectory, "shop.caddyfile", "shop.test {\n}\n")

		result := executeSites(provider, "sites", "list")

		if wantErrorMessage := "read site shop.caddyfile: invalid address"; errorMessage(result.err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(result.err), wantErrorMessage)
		}

		if result.output != "" {
			test.Errorf("output = %q, want empty", result.output)
		}
	})

	test.Run("rejects arguments", func(test *testing.T) {
		result := executeSites(unusedSitesProvider(test), "sites", "list", "shop")

		if wantErrorMessage := `unknown command "shop" for "devhosts sites list"`; errorMessage(result.err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(result.err), wantErrorMessage)
		}
	})
}

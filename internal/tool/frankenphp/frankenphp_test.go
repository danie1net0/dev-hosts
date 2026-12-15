package frankenphp

import (
	"fmt"
	"net"
	"testing"
	"time"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command/commandtest"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/httpclient"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/system"
)

func listenOnFreePort(test *testing.T) net.Listener {
	test.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}

	test.Cleanup(func() {
		listener.Close()
	})

	return listener
}

func TestCheckPortAvailable(test *testing.T) {
	test.Run("returns nil when nothing answers on address", func(test *testing.T) {
		listener := listenOnFreePort(test)
		address := listener.Addr().String()
		listener.Close()

		if err := checkPortAvailable(address); err != nil {
			test.Errorf("error = %v, want nil", err)
		}
	})

	test.Run("returns error with lsof hint when another program answers on address", func(test *testing.T) {
		address := listenOnFreePort(test).Addr().String()
		_, port, err := net.SplitHostPort(address)
		if err != nil {
			test.Fatal(err)
		}

		err = checkPortAvailable(address)

		wantErrorMessage := fmt.Sprintf(`%s is already in use by another program, run "lsof -i :%s" to find it`, address, port)
		if errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})

	test.Run("returns error for address without port", func(test *testing.T) {
		err := checkPortAvailable("127.0.0.1")

		if wantErrorMessage := "invalid address 127.0.0.1: address 127.0.0.1: missing port in address"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})
}

func TestNew(test *testing.T) {
	httpClient := httpclient.New(time.Second)

	test.Run("builds darwin web server with caddyfile inside brew prefix", func(test *testing.T) {
		commandtest.InstallFakeCommandWithOutput(test, "brew", "/opt/homebrew\n", 0)

		webServer, err := New(system.NewOperatingSystem(system.Darwin, nil), httpClient, "/home/me/sites")

		if err != nil {
			test.Fatalf("error = %v, want nil", err)
		}

		darwin, isDarwin := webServer.(*Darwin)
		if !isDarwin {
			test.Fatalf("web server = %T, want *Darwin", webServer)
		}

		if darwin.caddyfilePath != "/opt/homebrew/etc/Caddyfile" {
			test.Errorf("caddyfile path = %q, want %q", darwin.caddyfilePath, "/opt/homebrew/etc/Caddyfile")
		}

		if darwin.sitesDirectory != "/home/me/sites" {
			test.Errorf("sites directory = %q, want %q", darwin.sitesDirectory, "/home/me/sites")
		}
	})

	test.Run("builds debian web server with sites directory", func(test *testing.T) {
		webServer, err := New(system.NewOperatingSystem(system.Debian, nil), httpClient, "/home/me/sites")

		if err != nil {
			test.Fatalf("error = %v, want nil", err)
		}

		debian, isDebian := webServer.(*Debian)
		if !isDebian {
			test.Fatalf("web server = %T, want *Debian", webServer)
		}

		if debian.sitesDirectory != "/home/me/sites" {
			test.Errorf("sites directory = %q, want %q", debian.sitesDirectory, "/home/me/sites")
		}
	})

	test.Run("returns brew prefix error without web server", func(test *testing.T) {
		commandtest.InstallFakeCommand(test, "brew", 1)

		webServer, err := New(system.NewOperatingSystem(system.Darwin, nil), httpClient, "/home/me/sites")

		if webServer != nil {
			test.Errorf("web server = %#v, want nil", webServer)
		}

		if wantErrorMessage := "get brew prefix: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})

	for _, family := range []system.Family{system.Arch, system.Fedora} {
		test.Run("rejects "+string(family)+" without web server", func(test *testing.T) {
			webServer, err := New(system.NewOperatingSystem(family, nil), httpClient, "/home/me/sites")

			if webServer != nil {
				test.Errorf("web server = %#v, want nil", webServer)
			}

			if wantErrorMessage := "web server is not supported on " + string(family); errorMessage(err) != wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
			}
		})
	}
}

package dnsmasq

import (
	"testing"
	"time"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command/commandtest"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/httpclient"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/system"
)

func TestNew(test *testing.T) {
	httpClient := httpclient.New(time.Second)

	test.Run("builds darwin server with config inside brew prefix", func(test *testing.T) {
		commandtest.InstallFakeCommandWithOutput(test, "brew", "/opt/homebrew\n", 0)

		server, err := New(system.NewOperatingSystem(system.Darwin, nil), httpClient)

		if err != nil {
			test.Fatalf("error = %v, want nil", err)
		}

		darwin, isDarwin := server.(*Darwin)
		if !isDarwin {
			test.Fatalf("server = %T, want *Darwin", server)
		}

		if darwin.dnsmasqConfigPath != "/opt/homebrew/etc/dnsmasq.d/devhosts.conf" {
			test.Errorf("config path = %q, want %q", darwin.dnsmasqConfigPath, "/opt/homebrew/etc/dnsmasq.d/devhosts.conf")
		}
	})

	test.Run("builds debian server", func(test *testing.T) {
		server, err := New(system.NewOperatingSystem(system.Debian, nil), httpClient)

		if err != nil {
			test.Fatalf("error = %v, want nil", err)
		}

		if _, isDebian := server.(*Debian); !isDebian {
			test.Errorf("server = %T, want *Debian", server)
		}
	})

	test.Run("returns brew prefix error without server", func(test *testing.T) {
		commandtest.InstallFakeCommand(test, "brew", 1)

		server, err := New(system.NewOperatingSystem(system.Darwin, nil), httpClient)

		if server != nil {
			test.Errorf("server = %#v, want nil", server)
		}

		if wantErrorMessage := "get brew prefix: exit status 1"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})

	for _, family := range []system.Family{system.Arch, system.Fedora} {
		test.Run("rejects "+string(family)+" without server", func(test *testing.T) {
			server, err := New(system.NewOperatingSystem(family, nil), httpClient)

			if server != nil {
				test.Errorf("server = %#v, want nil", server)
			}

			if wantErrorMessage := "dnsmasq is not supported on " + string(family); errorMessage(err) != wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
			}
		})
	}
}

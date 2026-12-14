package mysql

import (
	"reflect"
	"testing"
	"time"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command/commandtest"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/httpclient"
	"gitlab.com/danie1net0/dev-hosts/internal/platform/system"
)

func TestNew(test *testing.T) {
	httpClient := httpclient.New(time.Second)

	test.Run("builds debian installer from detected os-release", func(test *testing.T) {
		osRelease := &system.OSRelease{ID: "debian", VersionCodename: "bookworm"}

		installer, err := New(system.NewOperatingSystem(system.Debian, osRelease), httpClient)

		if err != nil {
			test.Fatalf("error = %v, want nil", err)
		}

		debian, isDebian := installer.(*Debian)
		if !isDebian {
			test.Fatalf("installer = %T, want *Debian", installer)
		}

		if debian.codename != "bookworm" {
			test.Errorf("codename = %q, want %q", debian.codename, "bookworm")
		}

		if debian.httpClient != httpClient {
			test.Errorf("http client = %p, want %p", debian.httpClient, httpClient)
		}
	})

	errorCases := []struct {
		name             string
		operatingSystem  *system.OperatingSystem
		wantErrorMessage string
	}{
		{
			name:             "rejects darwin",
			operatingSystem:  system.NewOperatingSystem(system.Darwin, nil),
			wantErrorMessage: "unsupported operating system: darwin",
		},
		{
			name:             "rejects debian without os-release",
			operatingSystem:  system.NewOperatingSystem(system.Debian, nil),
			wantErrorMessage: "os-release is required",
		},
		{
			name:             "returns debian constructor error",
			operatingSystem:  system.NewOperatingSystem(system.Debian, &system.OSRelease{ID: "debian"}),
			wantErrorMessage: "debian codename not found for debian",
		},
	}

	for _, testCase := range errorCases {
		test.Run(testCase.name+" without installer", func(test *testing.T) {
			installer, err := New(testCase.operatingSystem, httpClient)

			if installer != nil {
				test.Errorf("installer = %T, want nil", installer)
			}

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}
		})
	}
}

func TestCheckMySQLResponds(test *testing.T) {
	mySQLAdminLogPath := commandtest.InstallFakeCommand(test, "mysqladmin", 0)

	err := checkMySQLResponds()
	if err != nil {
		test.Fatalf("unexpected error: %v", err)
	}

	if got, want := commandtest.ReadCalls(test, mySQLAdminLogPath), []string{mySQLAdminPingCall}; !reflect.DeepEqual(got, want) {
		test.Errorf("mysqladmin calls = %q, want %q", got, want)
	}
}

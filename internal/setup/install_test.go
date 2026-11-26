package setup

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/packagemanager/packagemanagertest"
	"gitlab.com/danie1net0/dev-hosts/internal/system"
)

type fakeReporter struct {
	events []string
}

func (reporter *fakeReporter) StepStarted(description string) {
	reporter.events = append(reporter.events, "started: "+description)
}

func (reporter *fakeReporter) StepFinished(description string) {
	reporter.events = append(reporter.events, "finished: "+description)
}

type fakeWebServer struct {
	installError error
	calls        int
}

func (webServer *fakeWebServer) Install() error {
	webServer.calls++

	return webServer.installError
}

func errorMessage(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}

func TestInstallExecute(test *testing.T) {
	installError := errors.New("install failed")
	webServerError := errors.New("download failed")
	packagesEvents := []string{
		"started: Installing required packages",
		"finished: Installing required packages",
	}
	frankenPHPEvents := append(slices.Clone(packagesEvents),
		"started: Installing FrankenPHP",
		"finished: Installing FrankenPHP",
	)

	testCases := []struct {
		name               string
		family             system.Family
		installed          map[string]bool
		installError       error
		webServerError     error
		wantCalls          [][]string
		wantWebServerCalls int
		wantEvents         []string
		wantError          error
		wantErrorMessage   string
	}{
		{
			name:       "installs every required package on debian",
			family:     system.Debian,
			wantCalls:  [][]string{{"dnsmasq", "mkcert"}},
			wantEvents: packagesEvents,
		},
		{
			name:       "installs only missing required packages",
			family:     system.Debian,
			installed:  map[string]bool{"dnsmasq": true},
			wantCalls:  [][]string{{"mkcert"}},
			wantEvents: packagesEvents,
		},
		{
			name:       "skips install when every required package is installed",
			family:     system.Debian,
			installed:  map[string]bool{"dnsmasq": true, "mkcert": true},
			wantEvents: packagesEvents,
		},
		{
			name:             "returns install error with step context without finishing step",
			family:           system.Debian,
			installError:     installError,
			wantCalls:        [][]string{{"dnsmasq", "mkcert"}},
			wantEvents:       []string{"started: Installing required packages"},
			wantError:        installError,
			wantErrorMessage: "install required packages: install failed",
		},
		{
			name:               "installs required packages and frankenphp on macos",
			family:             system.Darwin,
			wantCalls:          [][]string{{"dnsmasq", "mkcert"}},
			wantWebServerCalls: 1,
			wantEvents:         frankenPHPEvents,
		},
		{
			name:               "returns frankenphp error with step context without finishing step",
			family:             system.Darwin,
			webServerError:     webServerError,
			wantCalls:          [][]string{{"dnsmasq", "mkcert"}},
			wantWebServerCalls: 1,
			wantEvents:         append(slices.Clone(packagesEvents), "started: Installing FrankenPHP"),
			wantError:          webServerError,
			wantErrorMessage:   "install frankenphp: download failed",
		},
		{
			name:             "does not install frankenphp on macos when packages fail",
			family:           system.Darwin,
			installError:     installError,
			wantCalls:        [][]string{{"dnsmasq", "mkcert"}},
			wantEvents:       []string{"started: Installing required packages"},
			wantError:        installError,
			wantErrorMessage: "install required packages: install failed",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			packageManager := &packagemanagertest.Fake{
				Installed:    testCase.installed,
				InstallError: testCase.installError,
			}
			operatingSystem := system.NewOperatingSystem(testCase.family, packageManager)
			reporter := &fakeReporter{}
			webServer := &fakeWebServer{installError: testCase.webServerError}

			err := NewInstall(operatingSystem, reporter, webServer).Execute()

			if !errors.Is(err, testCase.wantError) {
				test.Errorf("error = %v, want %v", err, testCase.wantError)
			}

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}

			if !reflect.DeepEqual(packageManager.Calls, testCase.wantCalls) {
				test.Errorf("Install calls = %v, want %v", packageManager.Calls, testCase.wantCalls)
			}

			if webServer.calls != testCase.wantWebServerCalls {
				test.Errorf("web server Install calls = %d, want %d", webServer.calls, testCase.wantWebServerCalls)
			}

			if !reflect.DeepEqual(reporter.events, testCase.wantEvents) {
				test.Errorf("events = %q, want %q", reporter.events, testCase.wantEvents)
			}
		})
	}
}

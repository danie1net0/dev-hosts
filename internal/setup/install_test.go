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

type fakeDNSMasq struct {
	configureError error
	calls          int
}

func (dnsMasq *fakeDNSMasq) Configure() error {
	dnsMasq.calls++

	return dnsMasq.configureError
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
	dnsMasqError := errors.New("restart failed")
	packagesEvents := []string{
		"started: Installing required packages",
		"finished: Installing required packages",
	}
	frankenPHPEvents := append(slices.Clone(packagesEvents),
		"started: Installing FrankenPHP",
		"finished: Installing FrankenPHP",
	)
	dnsMasqEvents := append(slices.Clone(frankenPHPEvents),
		"started: Setting up DNSMasq",
		"finished: Setting up DNSMasq",
	)

	testCases := []struct {
		name               string
		family             system.Family
		installed          map[string]bool
		installError       error
		webServerError     error
		dnsMasqError       error
		wantCalls          [][]string
		wantWebServerCalls int
		wantDNSMasqCalls   int
		wantEvents         []string
		wantError          error
		wantErrorMessage   string
	}{
		{
			name:               "installs packages and frankenphp and sets up dnsmasq on debian",
			family:             system.Debian,
			wantCalls:          [][]string{{"dnsmasq", "mkcert"}},
			wantWebServerCalls: 1,
			wantDNSMasqCalls:   1,
			wantEvents:         dnsMasqEvents,
		},
		{
			name:               "installs packages and frankenphp and sets up dnsmasq on macos",
			family:             system.Darwin,
			wantCalls:          [][]string{{"dnsmasq", "mkcert"}},
			wantWebServerCalls: 1,
			wantDNSMasqCalls:   1,
			wantEvents:         dnsMasqEvents,
		},
		{
			name:               "installs only missing required packages before frankenphp",
			family:             system.Debian,
			installed:          map[string]bool{"dnsmasq": true},
			wantCalls:          [][]string{{"mkcert"}},
			wantWebServerCalls: 1,
			wantDNSMasqCalls:   1,
			wantEvents:         dnsMasqEvents,
		},
		{
			name:               "runs every other step when every required package is installed",
			family:             system.Debian,
			installed:          map[string]bool{"dnsmasq": true, "mkcert": true},
			wantWebServerCalls: 1,
			wantDNSMasqCalls:   1,
			wantEvents:         dnsMasqEvents,
		},
		{
			name:             "returns install error with step context without running next steps",
			family:           system.Debian,
			installError:     installError,
			wantCalls:        [][]string{{"dnsmasq", "mkcert"}},
			wantEvents:       []string{"started: Installing required packages"},
			wantError:        installError,
			wantErrorMessage: "install required packages: install failed",
		},
		{
			name:               "returns frankenphp error with step context without setting up dnsmasq",
			family:             system.Debian,
			webServerError:     webServerError,
			wantCalls:          [][]string{{"dnsmasq", "mkcert"}},
			wantWebServerCalls: 1,
			wantEvents:         append(slices.Clone(packagesEvents), "started: Installing FrankenPHP"),
			wantError:          webServerError,
			wantErrorMessage:   "install frankenphp: download failed",
		},
		{
			name:               "returns dnsmasq error with step context without finishing step",
			family:             system.Debian,
			dnsMasqError:       dnsMasqError,
			wantCalls:          [][]string{{"dnsmasq", "mkcert"}},
			wantWebServerCalls: 1,
			wantDNSMasqCalls:   1,
			wantEvents:         append(slices.Clone(frankenPHPEvents), "started: Setting up DNSMasq"),
			wantError:          dnsMasqError,
			wantErrorMessage:   "set up dnsmasq: restart failed",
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
			dnsMasq := &fakeDNSMasq{configureError: testCase.dnsMasqError}
			services := Services{WebServer: webServer, DNSMasq: dnsMasq}

			err := NewInstall(operatingSystem, reporter, services).Execute()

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

			if dnsMasq.calls != testCase.wantDNSMasqCalls {
				test.Errorf("dnsmasq Configure calls = %d, want %d", dnsMasq.calls, testCase.wantDNSMasqCalls)
			}

			if !reflect.DeepEqual(reporter.events, testCase.wantEvents) {
				test.Errorf("events = %q, want %q", reporter.events, testCase.wantEvents)
			}
		})
	}
}

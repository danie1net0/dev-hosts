package setup

import (
	"errors"
	"reflect"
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

func errorMessage(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}

func TestInstallExecute(test *testing.T) {
	installError := errors.New("install failed")
	successfulEvents := []string{
		"started: Installing required packages",
		"finished: Installing required packages",
	}

	testCases := []struct {
		name             string
		installed        map[string]bool
		installError     error
		wantCalls        [][]string
		wantEvents       []string
		wantError        error
		wantErrorMessage string
	}{
		{
			name:       "installs every required package",
			wantCalls:  [][]string{{"dnsmasq", "mkcert"}},
			wantEvents: successfulEvents,
		},
		{
			name:       "installs only missing required packages",
			installed:  map[string]bool{"dnsmasq": true},
			wantCalls:  [][]string{{"mkcert"}},
			wantEvents: successfulEvents,
		},
		{
			name:       "skips install when every required package is installed",
			installed:  map[string]bool{"dnsmasq": true, "mkcert": true},
			wantEvents: successfulEvents,
		},
		{
			name:             "returns install error with step context without finishing step",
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
			operatingSystem := system.NewOperatingSystem(system.Debian, packageManager)
			reporter := &fakeReporter{}

			err := NewInstall(operatingSystem, reporter).Execute()

			if !errors.Is(err, testCase.wantError) {
				test.Errorf("error = %v, want %v", err, testCase.wantError)
			}

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}

			if !reflect.DeepEqual(packageManager.Calls, testCase.wantCalls) {
				test.Errorf("Install calls = %v, want %v", packageManager.Calls, testCase.wantCalls)
			}

			if !reflect.DeepEqual(reporter.events, testCase.wantEvents) {
				test.Errorf("events = %q, want %q", reporter.events, testCase.wantEvents)
			}
		})
	}
}

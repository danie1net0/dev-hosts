package setup

import (
	"errors"
	"reflect"
	"slices"
	"testing"
)

type fakeReporter struct {
	events []string
}

func (reporter *fakeReporter) Warning(message string) {
	reporter.events = append(reporter.events, "warning: "+message)
}

func (reporter *fakeReporter) StepStarted(description string) {
	reporter.events = append(reporter.events, "started: "+description)
}

func (reporter *fakeReporter) StepFinished(description string) {
	reporter.events = append(reporter.events, "finished: "+description)
}

type fakeWebServer struct {
	installError   error
	configureError error
	calls          *[]string
}

func (webServer *fakeWebServer) Install() error {
	*webServer.calls = append(*webServer.calls, "web server install")

	return webServer.installError
}

func (webServer *fakeWebServer) Configure() error {
	*webServer.calls = append(*webServer.calls, "web server configure")

	return webServer.configureError
}

func (webServer *fakeWebServer) Reload() error {
	*webServer.calls = append(*webServer.calls, "web server reload")

	return nil
}

type fakeDNSMasq struct {
	configureError error
	calls          *[]string
}

func (dnsMasq *fakeDNSMasq) Configure() error {
	*dnsMasq.calls = append(*dnsMasq.calls, "dnsmasq configure")

	return dnsMasq.configureError
}

type fakeComposer struct {
	installError error
	outsidePath  bool
	calls        *[]string
}

func (*fakeComposer) BinaryDirectory() string {
	return "/home/me/.local/bin"
}

func (composer *fakeComposer) IsInPath() bool {
	return !composer.outsidePath
}

func (composer *fakeComposer) Install() error {
	*composer.calls = append(*composer.calls, "composer install")

	return composer.installError
}

func errorMessage(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}

func TestInstallExecute(test *testing.T) {
	installError := errors.New("download failed")
	composerError := errors.New("checksum mismatch")
	dnsMasqError := errors.New("restart failed")
	configureError := errors.New("trust failed")
	frankenPHPEvents := []string{
		"started: Installing FrankenPHP",
		"finished: Installing FrankenPHP",
	}
	composerEvents := append(slices.Clone(frankenPHPEvents),
		"started: Installing Composer",
		"finished: Installing Composer",
	)
	dnsMasqEvents := append(slices.Clone(composerEvents),
		"started: Setting up DNSMasq",
		"finished: Setting up DNSMasq",
	)
	allEvents := append(slices.Clone(dnsMasqEvents),
		"started: Setting up FrankenPHP and certificates",
		"finished: Setting up FrankenPHP and certificates",
	)

	testCases := []struct {
		name             string
		installError     error
		composerError    error
		outsidePath      bool
		dnsMasqError     error
		configureError   error
		wantCalls        []string
		wantEvents       []string
		wantError        error
		wantErrorMessage string
	}{
		{
			name:       "installs frankenphp and composer, sets up dnsmasq and then sets up frankenphp",
			wantCalls:  []string{"web server install", "composer install", "dnsmasq configure", "web server configure"},
			wantEvents: allEvents,
		},
		{
			name:        "warns after every step when composer directory is not in path",
			outsidePath: true,
			wantCalls:   []string{"web server install", "composer install", "dnsmasq configure", "web server configure"},
			wantEvents: append(slices.Clone(allEvents),
				`warning: /home/me/.local/bin is not in your PATH, add it to use composer: export PATH="/home/me/.local/bin:$PATH"`,
			),
		},
		{
			name:             "does not warn about path when a step fails",
			outsidePath:      true,
			composerError:    composerError,
			wantCalls:        []string{"web server install", "composer install"},
			wantEvents:       append(slices.Clone(frankenPHPEvents), "started: Installing Composer"),
			wantError:        composerError,
			wantErrorMessage: "install composer: checksum mismatch",
		},
		{
			name:             "returns frankenphp install error with step context without running next steps",
			installError:     installError,
			wantCalls:        []string{"web server install"},
			wantEvents:       []string{"started: Installing FrankenPHP"},
			wantError:        installError,
			wantErrorMessage: "install frankenphp: download failed",
		},
		{
			name:             "returns composer error with step context without setting up dnsmasq",
			composerError:    composerError,
			wantCalls:        []string{"web server install", "composer install"},
			wantEvents:       append(slices.Clone(frankenPHPEvents), "started: Installing Composer"),
			wantError:        composerError,
			wantErrorMessage: "install composer: checksum mismatch",
		},
		{
			name:             "returns dnsmasq error with step context without setting up frankenphp",
			dnsMasqError:     dnsMasqError,
			wantCalls:        []string{"web server install", "composer install", "dnsmasq configure"},
			wantEvents:       append(slices.Clone(composerEvents), "started: Setting up DNSMasq"),
			wantError:        dnsMasqError,
			wantErrorMessage: "set up dnsmasq: restart failed",
		},
		{
			name:             "returns frankenphp setup error with step context without finishing step",
			configureError:   configureError,
			wantCalls:        []string{"web server install", "composer install", "dnsmasq configure", "web server configure"},
			wantEvents:       append(slices.Clone(dnsMasqEvents), "started: Setting up FrankenPHP and certificates"),
			wantError:        configureError,
			wantErrorMessage: "set up frankenphp and certificates: trust failed",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			var calls []string
			reporter := &fakeReporter{}
			services := Services{
				WebServer: &fakeWebServer{
					installError:   testCase.installError,
					configureError: testCase.configureError,
					calls:          &calls,
				},
				DNSMasq: &fakeDNSMasq{
					configureError: testCase.dnsMasqError,
					calls:          &calls,
				},
				Composer: &fakeComposer{
					installError: testCase.composerError,
					outsidePath:  testCase.outsidePath,
					calls:        &calls,
				},
			}

			err := NewInstall(reporter, services).Execute()

			if !errors.Is(err, testCase.wantError) {
				test.Errorf("error = %v, want %v", err, testCase.wantError)
			}

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}

			if !reflect.DeepEqual(calls, testCase.wantCalls) {
				test.Errorf("service calls = %q, want %q", calls, testCase.wantCalls)
			}

			if !reflect.DeepEqual(reporter.events, testCase.wantEvents) {
				test.Errorf("events = %q, want %q", reporter.events, testCase.wantEvents)
			}
		})
	}
}

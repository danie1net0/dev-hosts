package frankenphp

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/packagemanager"
)

var _ Brew = (*packagemanager.Brew)(nil)

type fakeBrew struct {
	installed               bool
	trustError              error
	installWithoutLinkError error
	installError            error
	calls                   []string
}

func (brew *fakeBrew) IsInstalled(packageName string) bool {
	brew.calls = append(brew.calls, "is installed: "+packageName)

	return brew.installed
}

func (brew *fakeBrew) Trust(formulas ...string) error {
	brew.calls = append(brew.calls, "trust: "+strings.Join(formulas, " "))

	return brew.trustError
}

func (brew *fakeBrew) InstallWithoutLink(packages ...string) error {
	brew.calls = append(brew.calls, "install without link: "+strings.Join(packages, " "))

	return brew.installWithoutLinkError
}

func (brew *fakeBrew) Install(packages ...string) error {
	brew.calls = append(brew.calls, "install: "+strings.Join(packages, " "))

	return brew.installError
}

func errorMessage(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}

func TestFormulaIsInstalled(test *testing.T) {
	testCases := []struct {
		name      string
		installed bool
	}{
		{name: "returns true when frankenphp formula is installed", installed: true},
		{name: "returns false when frankenphp formula is missing", installed: false},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			brew := &fakeBrew{installed: testCase.installed}

			got := NewFormula(brew).IsInstalled()

			if got != testCase.installed {
				test.Errorf("IsInstalled() = %v, want %v", got, testCase.installed)
			}

			wantCalls := []string{"is installed: dunglas/frankenphp/frankenphp"}
			if !reflect.DeepEqual(brew.calls, wantCalls) {
				test.Errorf("calls = %q, want %q", brew.calls, wantCalls)
			}
		})
	}
}

func TestFormulaInstall(test *testing.T) {
	trustError := errors.New("trust failed")
	installWithoutLinkError := errors.New("php-zts failed")
	installError := errors.New("frankenphp failed")

	isInstalledCall := "is installed: dunglas/frankenphp/frankenphp"
	trustCall := "trust: shivammathur/php/php-zts dunglas/frankenphp/frankenphp"
	installWithoutLinkCall := "install without link: shivammathur/php/php-zts"
	installCall := "install: dunglas/frankenphp/frankenphp"

	testCases := []struct {
		name             string
		brew             *fakeBrew
		wantCalls        []string
		wantError        error
		wantErrorMessage string
	}{
		{
			name:      "trusts formulas and installs php-zts without link before frankenphp",
			brew:      &fakeBrew{},
			wantCalls: []string{isInstalledCall, trustCall, installWithoutLinkCall, installCall},
		},
		{
			name:      "skips every step when frankenphp is already installed",
			brew:      &fakeBrew{installed: true},
			wantCalls: []string{isInstalledCall},
		},
		{
			name:             "returns trust error with context without installing",
			brew:             &fakeBrew{trustError: trustError},
			wantCalls:        []string{isInstalledCall, trustCall},
			wantError:        trustError,
			wantErrorMessage: "trust formulas: trust failed",
		},
		{
			name:             "returns php-zts error with context without installing frankenphp",
			brew:             &fakeBrew{installWithoutLinkError: installWithoutLinkError},
			wantCalls:        []string{isInstalledCall, trustCall, installWithoutLinkCall},
			wantError:        installWithoutLinkError,
			wantErrorMessage: "install php-zts: php-zts failed",
		},
		{
			name:             "returns frankenphp error without extra context",
			brew:             &fakeBrew{installError: installError},
			wantCalls:        []string{isInstalledCall, trustCall, installWithoutLinkCall, installCall},
			wantError:        installError,
			wantErrorMessage: "frankenphp failed",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			err := NewFormula(testCase.brew).Install()

			if !errors.Is(err, testCase.wantError) {
				test.Errorf("error = %v, want %v", err, testCase.wantError)
			}

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}

			if !reflect.DeepEqual(testCase.brew.calls, testCase.wantCalls) {
				test.Errorf("calls = %q, want %q", testCase.brew.calls, testCase.wantCalls)
			}
		})
	}
}

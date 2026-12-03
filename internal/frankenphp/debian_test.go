package frankenphp

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/packagemanager"
)

var _ Apt = (*packagemanager.Apt)(nil)

type fakeApt struct {
	installed          bool
	addRepositoryError error
	installError       error
	repositories       []packagemanager.Repository
	calls              []string
}

func (apt *fakeApt) IsInstalled(packageName string) bool {
	apt.calls = append(apt.calls, "is installed: "+packageName)

	return apt.installed
}

func (apt *fakeApt) AddRepository(repository packagemanager.Repository) error {
	apt.calls = append(apt.calls, "add repository: "+repository.Name)
	apt.repositories = append(apt.repositories, repository)

	return apt.addRepositoryError
}

func (apt *fakeApt) Install(packages ...string) error {
	apt.calls = append(apt.calls, "install: "+strings.Join(packages, " "))

	return apt.installError
}

func TestDebianInstall(test *testing.T) {
	addRepositoryError := errors.New("repository failed")
	installError := errors.New("frankenphp failed")

	isInstalledCall := "is installed: frankenphp"
	addRepositoryCall := "add repository: static-php86"
	installCall := "install: frankenphp"

	testCases := []struct {
		name             string
		apt              *fakeApt
		wantCalls        []string
		wantError        error
		wantErrorMessage string
	}{
		{
			name:      "adds static php repository before installing frankenphp",
			apt:       &fakeApt{},
			wantCalls: []string{isInstalledCall, addRepositoryCall, installCall},
		},
		{
			name:      "skips every step when frankenphp is already installed",
			apt:       &fakeApt{installed: true},
			wantCalls: []string{isInstalledCall},
		},
		{
			name:             "returns repository error with context without installing",
			apt:              &fakeApt{addRepositoryError: addRepositoryError},
			wantCalls:        []string{isInstalledCall, addRepositoryCall},
			wantError:        addRepositoryError,
			wantErrorMessage: "add static php repository: repository failed",
		},
		{
			name:             "returns frankenphp error without extra context",
			apt:              &fakeApt{installError: installError},
			wantCalls:        []string{isInstalledCall, addRepositoryCall, installCall},
			wantError:        installError,
			wantErrorMessage: "frankenphp failed",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			err := NewDebian(testCase.apt).Install()

			if !errors.Is(err, testCase.wantError) {
				test.Errorf("error = %v, want %v", err, testCase.wantError)
			}

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}

			if !reflect.DeepEqual(testCase.apt.calls, testCase.wantCalls) {
				test.Errorf("calls = %q, want %q", testCase.apt.calls, testCase.wantCalls)
			}
		})
	}

	test.Run("uses php 8.6 static php repository", func(test *testing.T) {
		apt := &fakeApt{}

		err := NewDebian(apt).Install()

		if err != nil {
			test.Fatalf("error = %v, want nil", err)
		}

		wantRepositories := []packagemanager.Repository{
			{
				Name:      "static-php86",
				KeyURL:    "https://pkg.henderkes.com/api/packages/86/debian/repository.key",
				URL:       "https://pkg.henderkes.com/api/packages/86/debian",
				Suite:     "php-zts",
				Component: "main",
			},
		}
		if !reflect.DeepEqual(apt.repositories, wantRepositories) {
			test.Errorf("repositories = %+v, want %+v", apt.repositories, wantRepositories)
		}
	})
}

func TestDebianConfigure(test *testing.T) {
	installError := errors.New("nss failed")

	testCases := []struct {
		name             string
		apt              *fakeApt
		wantCalls        []string
		wantError        error
		wantErrorMessage string
	}{
		{
			name:      "installs libnss3-tools when missing",
			apt:       &fakeApt{},
			wantCalls: []string{"is installed: libnss3-tools", "install: libnss3-tools"},
		},
		{
			name:      "skips libnss3-tools install when already installed",
			apt:       &fakeApt{installed: true},
			wantCalls: []string{"is installed: libnss3-tools"},
		},
		{
			name:             "returns libnss3-tools install error with context",
			apt:              &fakeApt{installError: installError},
			wantCalls:        []string{"is installed: libnss3-tools", "install: libnss3-tools"},
			wantError:        installError,
			wantErrorMessage: "install libnss3-tools: nss failed",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			err := NewDebian(testCase.apt).Configure()

			if !errors.Is(err, testCase.wantError) {
				test.Errorf("error = %v, want %v", err, testCase.wantError)
			}

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}

			if !reflect.DeepEqual(testCase.apt.calls, testCase.wantCalls) {
				test.Errorf("calls = %q, want %q", testCase.apt.calls, testCase.wantCalls)
			}
		})
	}
}

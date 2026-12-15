package cli

import (
	"strings"
	"testing"
)

func executeServices(provider serviceInstallerProvider, arguments ...string) commandResult {
	return executeCommand(newServicesCommand(provider), arguments...)
}

func TestServicesCommand(test *testing.T) {
	test.Run("shows help with subcommands without detecting operating system", func(test *testing.T) {
		result := executeServices(newFakeInstallerProvider(), "services")

		if result.err != nil {
			test.Errorf("error = %v, want nil", result.err)
		}

		for _, want := range []string{"devhosts services [command]", "install", "list"} {
			if !strings.Contains(result.output, want) {
				test.Errorf("output = %q, want %q", result.output, want)
			}
		}
	})

	test.Run("returns error for unknown subcommand", func(test *testing.T) {
		result := executeServices(newFakeInstallerProvider(), "services", "instal")

		if wantErrorMessage := `unknown command "instal" for "devhosts services"`; errorMessage(result.err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(result.err), wantErrorMessage)
		}
	})

	test.Run("rejects unknown service through services command", func(test *testing.T) {
		result := executeServices(newFakeInstallerProvider(), "services", "install", "postgres")

		if wantErrorMessage := `invalid argument "postgres" for "devhosts services install"`; errorMessage(result.err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(result.err), wantErrorMessage)
		}
	})
}

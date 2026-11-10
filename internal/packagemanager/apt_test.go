package packagemanager

import (
	"errors"
	"os/exec"
	"reflect"
	"testing"
)

var _ Manager = (*Apt)(nil)

func TestAptName(test *testing.T) {
	if got := NewApt().Name(); got != "apt" {
		test.Errorf("Name() = %q, want %q", got, "apt")
	}
}

func TestAptIsRootRequired(test *testing.T) {
	if !NewApt().IsRootRequired() {
		test.Error("IsRootRequired() = false, want true")
	}
}

func TestAptInstall(test *testing.T) {
	test.Run("runs apt-get install through sudo when not root", func(test *testing.T) {
		stubEffectiveUserID(test, 1000)
		logPath := installFakeCommand(test, "sudo", 0)

		if err := NewApt().Install("caddy", "mkcert"); err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := readCalls(test, logPath), []string{"apt-get install -y caddy mkcert"}; !reflect.DeepEqual(got, want) {
			test.Errorf("sudo calls = %v, want %v", got, want)
		}
	})

	test.Run("runs apt-get install directly when root", func(test *testing.T) {
		stubEffectiveUserID(test, 0)
		installFakeCommand(test, "sudo", 1)
		logPath := installFakeCommand(test, "apt-get", 0)

		if err := NewApt().Install("caddy"); err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if got, want := readCalls(test, logPath), []string{"install -y caddy"}; !reflect.DeepEqual(got, want) {
			test.Errorf("apt-get calls = %v, want %v", got, want)
		}
	})

	test.Run("returns exit error when apt-get fails", func(test *testing.T) {
		stubEffectiveUserID(test, 0)
		installFakeCommand(test, "apt-get", 100)

		var exitError *exec.ExitError
		if err := NewApt().Install("caddy"); !errors.As(err, &exitError) || exitError.ExitCode() != 100 {
			test.Errorf("error = %v, want exit status 100", err)
		}
	})
}

func TestAptIsInstalled(test *testing.T) {
	testCases := []struct {
		name     string
		output   string
		exitCode int
		want     bool
	}{
		{name: "returns true when package is installed", output: "install ok installed", want: true},
		{name: "returns true when installed package is on hold", output: "hold ok installed", want: true},
		{name: "returns true when installed package is marked for removal", output: "deinstall ok installed", want: true},
		{name: "returns false when only config files remain", output: "deinstall ok config-files", want: false},
		{name: "returns false when package is selected but not installed", output: "install ok not-installed", want: false},
		{name: "returns false when output is empty", output: "", want: false},
		{name: "returns false when dpkg-query does not know the package", exitCode: 1, want: false},
		{name: "returns false when dpkg-query fails with installed output", output: "install ok installed", exitCode: 1, want: false},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			logPath := installFakeCommandWithOutput(test, "dpkg-query", testCase.output, testCase.exitCode)

			if got := NewApt().IsInstalled("caddy"); got != testCase.want {
				test.Errorf("IsInstalled() = %v, want %v", got, testCase.want)
			}

			if got, want := readCalls(test, logPath), []string{"-W -f=${Status} caddy"}; !reflect.DeepEqual(got, want) {
				test.Errorf("dpkg-query calls = %v, want %v", got, want)
			}
		})
	}

	test.Run("returns false when dpkg-query is missing", func(test *testing.T) {
		test.Setenv("PATH", test.TempDir())

		if NewApt().IsInstalled("caddy") {
			test.Error("IsInstalled() = true, want false")
		}
	})
}

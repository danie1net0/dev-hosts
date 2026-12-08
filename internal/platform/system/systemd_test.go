package system

import (
	"errors"
	"os/exec"
	"reflect"
	"testing"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command/commandtest"
)

func TestSystemd(test *testing.T) {
	systemd := NewSystemd()

	testCases := []struct {
		name          string
		run           func() error
		wantArguments string
	}{
		{
			name:          "starts service",
			run:           func() error { return systemd.StartService("frankenphp") },
			wantArguments: "start frankenphp",
		},
		{
			name:          "stops service",
			run:           func() error { return systemd.StopService("frankenphp") },
			wantArguments: "stop frankenphp",
		},
		{
			name:          "restarts service",
			run:           func() error { return systemd.RestartService("dnsmasq") },
			wantArguments: "restart dnsmasq",
		},
		{
			name:          "reloads unit files",
			run:           systemd.DaemonReload,
			wantArguments: "daemon-reload",
		},
		{
			name:          "unmasks service",
			run:           func() error { return systemd.UnmaskService("systemd-resolved") },
			wantArguments: "unmask systemd-resolved",
		},
		{
			name:          "enables and starts service",
			run:           func() error { return systemd.EnableService("systemd-resolved") },
			wantArguments: "enable --now systemd-resolved",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name+" with systemctl", func(test *testing.T) {
			commandtest.InstallPassthroughSudo(test)
			systemctlLogPath := commandtest.InstallFakeCommand(test, "systemctl", 0)

			if err := testCase.run(); err != nil {
				test.Fatalf("unexpected error: %v", err)
			}

			if got, want := commandtest.ReadCalls(test, systemctlLogPath), []string{testCase.wantArguments}; !reflect.DeepEqual(got, want) {
				test.Errorf("systemctl calls = %v, want %v", got, want)
			}
		})

		test.Run(testCase.name+" returns exit error when systemctl fails", func(test *testing.T) {
			commandtest.InstallPassthroughSudo(test)
			commandtest.InstallFakeCommand(test, "systemctl", 1)

			if _, ok := errors.AsType[*exec.ExitError](testCase.run()); !ok {
				test.Error("error is not *exec.ExitError")
			}
		})
	}
}

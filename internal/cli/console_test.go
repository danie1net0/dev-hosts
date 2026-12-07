package cli

import (
	"errors"
	"testing"
)

func TestConsole(test *testing.T) {
	testCases := []struct {
		name            string
		write           func(console *console)
		wantOutput      string
		wantErrorOutput string
	}{
		{
			name:       "writes info message",
			write:      func(console *console) { console.Info("Detecting operating system...") },
			wantOutput: "Detecting operating system...\n",
		},
		{
			name:       "writes success message",
			write:      func(console *console) { console.Success("Linked http://shop.test -> /projects/shop") },
			wantOutput: "Linked http://shop.test -> /projects/shop\n",
		},
		{
			name:       "writes started step",
			write:      func(console *console) { console.StepStarted("Installing FrankenPHP") },
			wantOutput: "Installing FrankenPHP...\n",
		},
		{
			name:       "writes finished step",
			write:      func(console *console) { console.StepFinished("Installing FrankenPHP") },
			wantOutput: "Installing FrankenPHP: done\n",
		},
		{
			name:            "writes error to error output only",
			write:           func(console *console) { console.Error(errors.New("install frankenphp: download failed")) },
			wantErrorOutput: "Error: install frankenphp: download failed\n",
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			console, output, errorOutput := bufferedConsole()

			testCase.write(console)

			if output.String() != testCase.wantOutput {
				test.Errorf("output = %q, want %q", output.String(), testCase.wantOutput)
			}

			if errorOutput.String() != testCase.wantErrorOutput {
				test.Errorf("error output = %q, want %q", errorOutput.String(), testCase.wantErrorOutput)
			}
		})
	}
}

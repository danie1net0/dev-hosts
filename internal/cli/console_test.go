package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type consoleTestCase struct {
	name            string
	write           func(console *console)
	wantOutput      string
	wantErrorOutput string
}

func runConsoleTestCases(test *testing.T, testCases []consoleTestCase, newTestConsole func(output *bytes.Buffer, errorOutput *bytes.Buffer) *console) {
	test.Helper()

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			output := &bytes.Buffer{}
			errorOutput := &bytes.Buffer{}

			testCase.write(newTestConsole(output, errorOutput))

			if output.String() != testCase.wantOutput {
				test.Errorf("output = %q, want %q", output.String(), testCase.wantOutput)
			}

			if errorOutput.String() != testCase.wantErrorOutput {
				test.Errorf("error output = %q, want %q", errorOutput.String(), testCase.wantErrorOutput)
			}
		})
	}
}

func TestConsole(test *testing.T) {
	test.Run("writes plain text when writers do not support color", func(test *testing.T) {
		runConsoleTestCases(test, []consoleTestCase{
			{
				name:       "info message",
				write:      func(console *console) { console.Info("Detecting operating system...") },
				wantOutput: "Detecting operating system...\n",
			},
			{
				name:       "success message",
				write:      func(console *console) { console.Success("Linked http://shop.test -> /projects/shop") },
				wantOutput: "Linked http://shop.test -> /projects/shop\n",
			},
			{
				name:       "started step",
				write:      func(console *console) { console.StepStarted("Installing FrankenPHP") },
				wantOutput: "Installing FrankenPHP...\n",
			},
			{
				name:       "finished step",
				write:      func(console *console) { console.StepFinished("Installing FrankenPHP") },
				wantOutput: "Installing FrankenPHP: done\n",
			},
			{
				name:       "warning message",
				write:      func(console *console) { console.Warning("/home/me/.local/bin is not in your PATH") },
				wantOutput: "Warning: /home/me/.local/bin is not in your PATH\n",
			},
			{
				name:            "error in error output only",
				write:           func(console *console) { console.Error(errors.New("install frankenphp: download failed")) },
				wantErrorOutput: "Error: install frankenphp: download failed\n",
			},
		}, func(output *bytes.Buffer, errorOutput *bytes.Buffer) *console {
			return newConsole(output, errorOutput)
		})
	})

	test.Run("writes styled text when writers support color", func(test *testing.T) {
		runConsoleTestCases(test, []consoleTestCase{
			{
				name:       "dim info message",
				write:      func(console *console) { console.Info("Detecting operating system...") },
				wantOutput: "\033[2mDetecting operating system...\033[0m\n",
			},
			{
				name:       "success message with green check",
				write:      func(console *console) { console.Success("Linked http://shop.test -> /projects/shop") },
				wantOutput: "\033[32m\033[1m✓\033[0m Linked http://shop.test -> /projects/shop\n",
			},
			{
				name:       "started step with cyan arrow",
				write:      func(console *console) { console.StepStarted("Installing FrankenPHP") },
				wantOutput: "\033[36m→\033[0m Installing FrankenPHP...\n",
			},
			{
				name:       "finished step with green check",
				write:      func(console *console) { console.StepFinished("Installing FrankenPHP") },
				wantOutput: "\033[32m✓\033[0m Installing FrankenPHP\n",
			},
			{
				name:       "warning message with yellow prefix",
				write:      func(console *console) { console.Warning("/home/me/.local/bin is not in your PATH") },
				wantOutput: "\033[33m\033[1mWarning:\033[0m /home/me/.local/bin is not in your PATH\n",
			},
			{
				name:            "error with red prefix in error output only",
				write:           func(console *console) { console.Error(errors.New("install frankenphp: download failed")) },
				wantErrorOutput: "\033[31m\033[1mError:\033[0m install frankenphp: download failed\n",
			},
		}, func(output *bytes.Buffer, errorOutput *bytes.Buffer) *console {
			return &console{output: output, errorOutput: errorOutput, colorOutput: true, colorErrorOutput: true}
		})
	})

	test.Run("styles each writer independently", func(test *testing.T) {
		runConsoleTestCases(test, []consoleTestCase{
			{
				name: "plain output with styled error output",
				write: func(console *console) {
					console.Info("Linking site...")
					console.Error(errors.New("reload web server: exit status 1"))
				},
				wantOutput:      "Linking site...\n",
				wantErrorOutput: "\033[31m\033[1mError:\033[0m reload web server: exit status 1\n",
			},
		}, func(output *bytes.Buffer, errorOutput *bytes.Buffer) *console {
			return &console{output: output, errorOutput: errorOutput, colorOutput: false, colorErrorOutput: true}
		})
	})
}

func openCharacterDevice(test *testing.T) *os.File {
	test.Helper()

	file, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		test.Fatal(err)
	}

	test.Cleanup(func() {
		file.Close()
	})

	return file
}

func TestSupportsColor(test *testing.T) {
	test.Run("supports color on character device", func(test *testing.T) {
		test.Setenv("NO_COLOR", "")
		test.Setenv("TERM", "xterm-256color")

		if !supportsColor(openCharacterDevice(test)) {
			test.Error("supports color = false, want true")
		}
	})

	test.Run("does not support color when NO_COLOR is set", func(test *testing.T) {
		test.Setenv("NO_COLOR", "1")
		test.Setenv("TERM", "xterm-256color")

		if supportsColor(openCharacterDevice(test)) {
			test.Error("supports color = true, want false")
		}
	})

	test.Run("does not support color on dumb terminal", func(test *testing.T) {
		test.Setenv("NO_COLOR", "")
		test.Setenv("TERM", "dumb")

		if supportsColor(openCharacterDevice(test)) {
			test.Error("supports color = true, want false")
		}
	})

	test.Run("does not support color on pipe", func(test *testing.T) {
		test.Setenv("NO_COLOR", "")
		test.Setenv("TERM", "xterm-256color")

		reader, writer, err := os.Pipe()
		if err != nil {
			test.Fatal(err)
		}

		test.Cleanup(func() {
			reader.Close()
			writer.Close()
		})

		if supportsColor(writer) {
			test.Error("supports color = true, want false")
		}
	})

	test.Run("does not support color on regular file", func(test *testing.T) {
		test.Setenv("NO_COLOR", "")
		test.Setenv("TERM", "xterm-256color")

		file, err := os.Create(filepath.Join(test.TempDir(), "output.log"))
		if err != nil {
			test.Fatal(err)
		}

		test.Cleanup(func() {
			file.Close()
		})

		if supportsColor(file) {
			test.Error("supports color = true, want false")
		}
	})

	test.Run("does not support color on closed file", func(test *testing.T) {
		test.Setenv("NO_COLOR", "")
		test.Setenv("TERM", "xterm-256color")

		file := openCharacterDevice(test)
		file.Close()

		if supportsColor(file) {
			test.Error("supports color = true, want false")
		}
	})

	test.Run("does not support color on buffer", func(test *testing.T) {
		test.Setenv("NO_COLOR", "")
		test.Setenv("TERM", "xterm-256color")

		if supportsColor(&bytes.Buffer{}) {
			test.Error("supports color = true, want false")
		}
	})
}

func TestConsoleTable(test *testing.T) {
	headers := []string{"NAME", "URL", "PATH"}
	rows := [][]string{
		{"shop", "http://shop.test", "/projects/shop/public"},
		{"my-app", "http://my-app.test", "/projects/My_App"},
	}

	test.Run("aligns columns in plain text", func(test *testing.T) {
		console, output, errorOutput := bufferedConsole()

		console.Table(headers, rows)

		want := "NAME    URL                 PATH\n" +
			"shop    http://shop.test    /projects/shop/public\n" +
			"my-app  http://my-app.test  /projects/My_App\n"
		if output.String() != want {
			test.Errorf("output = %q, want %q", output.String(), want)
		}

		if errorOutput.Len() != 0 {
			test.Errorf("error output = %q, want empty", errorOutput.String())
		}
	})

	test.Run("styles header without breaking alignment", func(test *testing.T) {
		output := &bytes.Buffer{}
		console := &console{output: output, errorOutput: &bytes.Buffer{}, colorOutput: true}

		console.Table(headers, rows)

		want := "\033[1mNAME    URL                 PATH\033[0m\n" +
			"shop    http://shop.test    /projects/shop/public\n" +
			"my-app  http://my-app.test  /projects/My_App\n"
		if output.String() != want {
			test.Errorf("output = %q, want %q", output.String(), want)
		}
	})

	test.Run("aligns columns with accented text", func(test *testing.T) {
		console, output, _ := bufferedConsole()

		console.Table([]string{"NAME", "PATH"}, [][]string{{"açaí", "/projects/acai"}, {"a", "/b"}})

		want := "NAME  PATH\n" +
			"açaí  /projects/acai\n" +
			"a     /b\n"
		if output.String() != want {
			test.Errorf("output = %q, want %q", output.String(), want)
		}
	})

	test.Run("writes only header without rows", func(test *testing.T) {
		console, output, _ := bufferedConsole()

		console.Table(headers, nil)

		if want := "NAME  URL  PATH\n"; output.String() != want {
			test.Errorf("output = %q, want %q", output.String(), want)
		}
	})
}

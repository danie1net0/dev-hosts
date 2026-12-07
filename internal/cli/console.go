package cli

import (
	"fmt"
	"io"
	"os"
)

const (
	resetStyle = "\033[0m"
	boldStyle  = "\033[1m"
	dimStyle   = "\033[2m"
	redStyle   = "\033[31m"
	greenStyle = "\033[32m"
	cyanStyle  = "\033[36m"
)

type console struct {
	output           io.Writer
	errorOutput      io.Writer
	colorOutput      bool
	colorErrorOutput bool
}

func newConsole(output io.Writer, errorOutput io.Writer) *console {
	return &console{
		output:           output,
		errorOutput:      errorOutput,
		colorOutput:      supportsColor(output),
		colorErrorOutput: supportsColor(errorOutput),
	}
}

func (console *console) Info(message string) {
	write(console.output, console.colorOutput, message, paint(dimStyle, message))
}

func (console *console) Success(message string) {
	write(console.output, console.colorOutput, message, paint(greenStyle+boldStyle, "✓")+" "+message)
}

func (console *console) Error(err error) {
	plain := fmt.Sprintf("Error: %v", err)
	styled := paint(redStyle+boldStyle, "Error:") + " " + err.Error()

	write(console.errorOutput, console.colorErrorOutput, plain, styled)
}

func (console *console) StepStarted(description string) {
	write(console.output, console.colorOutput, description+"...", paint(cyanStyle, "→")+" "+description+"...")
}

func (console *console) StepFinished(description string) {
	write(console.output, console.colorOutput, description+": done", paint(greenStyle, "✓")+" "+description)
}

func write(writer io.Writer, colored bool, plain string, styled string) {
	if colored {
		fmt.Fprintln(writer, styled)

		return
	}

	fmt.Fprintln(writer, plain)
}

func paint(style string, text string) string {
	return style + text + resetStyle
}

func supportsColor(writer io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}

	if os.Getenv("TERM") == "dumb" {
		return false
	}

	file, isFile := writer.(*os.File)
	if !isFile {
		return false
	}

	info, err := file.Stat()
	if err != nil {
		return false
	}

	return info.Mode()&os.ModeCharDevice != 0
}

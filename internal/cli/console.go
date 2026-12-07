package cli

import (
	"fmt"
	"io"
)

type console struct {
	output      io.Writer
	errorOutput io.Writer
}

func newConsole(output io.Writer, errorOutput io.Writer) *console {
	return &console{
		output:      output,
		errorOutput: errorOutput,
	}
}

func (console *console) Info(message string) {
	fmt.Fprintf(console.output, "%s\n", message)
}

func (console *console) Success(message string) {
	fmt.Fprintf(console.output, "%s\n", message)
}

func (console *console) Error(err error) {
	fmt.Fprintf(console.errorOutput, "Error: %v\n", err)
}

func (console *console) StepStarted(description string) {
	fmt.Fprintf(console.output, "%s...\n", description)
}

func (console *console) StepFinished(description string) {
	fmt.Fprintf(console.output, "%s: done\n", description)
}

package cli

import (
	"fmt"
	"io"
)

type textReporter struct {
	output io.Writer
}

func (reporter *textReporter) StepStarted(description string) {
	fmt.Fprintf(reporter.output, "%s...\n", description)
}

func (reporter *textReporter) StepFinished(description string) {
	fmt.Fprintf(reporter.output, "%s: done\n", description)
}

package setup

type Reporter interface {
	StepStarted(description string)
	StepFinished(description string)
	Warning(message string)
}

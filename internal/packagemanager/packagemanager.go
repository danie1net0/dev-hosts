package packagemanager

type Manager interface {
	Name() string
	Install(packages ...string) error
	IsInstalled(packageName string) bool
	IsRootRequired() bool
}

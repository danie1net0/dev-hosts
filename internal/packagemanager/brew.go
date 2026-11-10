package packagemanager

type Brew struct{}

func NewBrew() *Brew {
	return &Brew{}
}

func (brew *Brew) Name() string {
	return "brew"
}

func (brew *Brew) Install(packages ...string) error {
	return runCommand(brew.Name(), append([]string{"install"}, packages...)...)
}

func (brew *Brew) IsInstalled(packageName string) bool {
	return runCommandSilently(brew.Name(), "list", packageName) == nil
}

func (brew *Brew) IsRootRequired() bool {
	return false
}

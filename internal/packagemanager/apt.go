package packagemanager

import "strings"

type Apt struct{}

func NewApt() *Apt {
	return &Apt{}
}

func (apt *Apt) Name() string {
	return "apt"
}

func (apt *Apt) Install(packages ...string) error {
	return runCommandAsRoot("apt-get", append([]string{"install", "-y"}, packages...)...)
}

func (apt *Apt) IsInstalled(packageName string) bool {
	output, err := commandOutput("dpkg-query", "-W", "-f=${Status}", packageName)
	if err != nil {
		return false
	}

	fields := strings.Fields(output)

	return len(fields) == 3 && fields[2] == "installed"
}

func (apt *Apt) IsRootRequired() bool {
	return true
}

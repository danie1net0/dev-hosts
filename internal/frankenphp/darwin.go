package frankenphp

import "fmt"

type Brew interface {
	IsInstalled(packageName string) bool
	Trust(formulas ...string) error
	Install(packages ...string) error
	InstallWithoutLink(packages ...string) error
}

type Darwin struct {
	brew Brew
}

const (
	phpZTSFormula     = "shivammathur/php/php-zts"
	frankenphpFormula = "dunglas/frankenphp/frankenphp"
)

func NewDarwin(brew Brew) *Darwin {
	return &Darwin{
		brew: brew,
	}
}

func (darwin *Darwin) Install() error {
	if darwin.brew.IsInstalled(frankenphpFormula) {
		return nil
	}

	err := darwin.brew.Trust(phpZTSFormula, frankenphpFormula)
	if err != nil {
		return fmt.Errorf("trust formulas: %w", err)
	}

	err = darwin.brew.InstallWithoutLink(phpZTSFormula)
	if err != nil {
		return fmt.Errorf("install php-zts: %w", err)
	}

	return darwin.brew.Install(frankenphpFormula)
}

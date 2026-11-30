package frankenphp

import "fmt"

type Brew interface {
	IsInstalled(packageName string) bool
	Trust(formulas ...string) error
	Install(packages ...string) error
	InstallWithoutLink(packages ...string) error
}

type Formula struct {
	brew Brew
}

const (
	phpZTSFormula     = "shivammathur/php/php-zts"
	frankenphpFormula = "dunglas/frankenphp/frankenphp"
)

func NewFormula(brew Brew) *Formula {
	return &Formula{
		brew: brew,
	}
}

func (formula *Formula) IsInstalled() bool {
	return formula.brew.IsInstalled(frankenphpFormula)
}

func (formula *Formula) Install() error {
	if formula.IsInstalled() {
		return nil
	}

	err := formula.brew.Trust(phpZTSFormula, frankenphpFormula)
	if err != nil {
		return fmt.Errorf("trust formulas: %w", err)
	}

	err = formula.brew.InstallWithoutLink(phpZTSFormula)
	if err != nil {
		return fmt.Errorf("install php-zts: %w", err)
	}

	return formula.brew.Install(frankenphpFormula)
}

package dnsmasq

type Debian struct{}

func NewDebian() *Debian {
	return &Debian{}
}

func (debian *Debian) Configure() error {
	return nil
}

package dnsmasq

type Darwin struct{}

func NewDarwin() *Darwin {
	return &Darwin{}
}

func (darwin *Darwin) Configure() error {
	return nil
}

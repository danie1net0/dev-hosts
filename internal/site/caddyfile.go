package site

import (
	"fmt"

	"gitlab.com/danie1net0/dev-hosts/internal/configfile"
)

const (
	HTTP  Scheme = false
	HTTPS Scheme = true
)

const (
	PHPServer    Handler = "php_server"
	ReverseProxy Handler = "reverse_proxy"
)

type Scheme bool

type Handler string

type Caddyfile struct {
	FileName     string
	FilePath     string
	Scheme       Scheme
	Hostname     string
	Handler      Handler
	DocumentRoot string
	Upstream     string
}

func (scheme Scheme) String() string {
	if scheme == HTTPS {
		return "https"
	}

	return "http"
}

func (caddyfile *Caddyfile) Create() error {
	caddyfileLines := []string{
		caddyfile.Scheme.String() + "://" + caddyfile.Hostname + " {",
		"\t" + fmt.Sprintf(`root * "%s"`, caddyfile.DocumentRoot),
		"\t" + string(caddyfile.Handler),
		"}",
	}

	if err := configfile.Write(caddyfile.FilePath, caddyfileLines); err != nil {
		return fmt.Errorf("create %s: %w", caddyfile.FileName, err)
	}

	return nil
}

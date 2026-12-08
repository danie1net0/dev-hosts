package site

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/configfile"
)

const (
	HTTP  Scheme = false
	HTTPS Scheme = true
)

const (
	PHPServer    Handler = "php_server"
	ReverseProxy Handler = "reverse_proxy"
)

const documentRootDirective = "root * "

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
		"\t" + documentRootDirective + `"` + caddyfile.DocumentRoot + `"`,
		"\t" + string(caddyfile.Handler),
		"}",
	}

	if err := configfile.Write(caddyfile.FilePath, caddyfileLines); err != nil {
		return fmt.Errorf("create %s: %w", caddyfile.FileName, err)
	}

	return nil
}

func loadCaddyfile(filePath string) (*Caddyfile, error) {
	content, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}

	lines := strings.Split(strings.TrimSpace(string(content)), "\n")

	scheme, hostname, err := parseAddress(lines[0])
	if err != nil {
		return nil, err
	}

	documentRoot, err := parseDocumentRoot(lines[1:])
	if err != nil {
		return nil, err
	}

	return &Caddyfile{
		FileName:     filepath.Base(filePath),
		FilePath:     filePath,
		Scheme:       scheme,
		Hostname:     hostname,
		DocumentRoot: documentRoot,
	}, nil
}

func parseScheme(text string) (Scheme, error) {
	if text == HTTP.String() {
		return HTTP, nil
	}

	if text == HTTPS.String() {
		return HTTPS, nil
	}

	return HTTP, fmt.Errorf("unknown scheme %q", text)
}

func parseAddress(line string) (Scheme, string, error) {
	address, hasBlock := strings.CutSuffix(strings.TrimSpace(line), "{")
	if !hasBlock {
		return HTTP, "", errors.New("invalid address")
	}

	schemeText, hostname, hasScheme := strings.Cut(strings.TrimSpace(address), "://")
	if !hasScheme || hostname == "" {
		return HTTP, "", errors.New("invalid address")
	}

	scheme, err := parseScheme(schemeText)
	if err != nil {
		return HTTP, "", err
	}

	return scheme, hostname, nil
}

func parseDocumentRoot(lines []string) (string, error) {
	for _, line := range lines {
		quotedRoot, isDocumentRoot := strings.CutPrefix(strings.TrimSpace(line), documentRootDirective)
		if !isDocumentRoot {
			continue
		}

		documentRoot := strings.Trim(quotedRoot, `"`)
		if documentRoot == "" {
			return "", errors.New("missing document root")
		}

		return documentRoot, nil
	}

	return "", errors.New("missing document root")
}

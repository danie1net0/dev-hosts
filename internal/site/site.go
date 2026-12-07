package site

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

const (
	caddyFileExtension    = ".caddyfile"
	maximumDNSLabelLength = 63
)

type WebServer interface {
	Reload() error
}

type Site struct {
	name           string
	domain         string
	sitePath       string
	sitesDirectory string
	scheme         Scheme
	caddyfileData  Caddyfile
	webServer      WebServer
}

func NewSite(name string, path string, sitesDirectory string, scheme Scheme, webServer WebServer) (*Site, error) {
	site := &Site{
		name:           name,
		sitePath:       path,
		sitesDirectory: sitesDirectory,
		scheme:         scheme,
		webServer:      webServer,
	}

	steps := []func() error{
		site.normalizeName,
		site.defineDNS,
		site.definePath,
	}

	for _, step := range steps {
		if err := step(); err != nil {
			return nil, err
		}
	}

	site.loadCaddyfileData()

	return site, nil
}

func (site *Site) Name() string {
	return site.name
}

func (site *Site) URL() string {
	return site.scheme.String() + "://" + site.domain
}

func (site *Site) Path() string {
	return site.sitePath
}

func (site *Site) UseHTTPS() bool {
	return site.scheme == HTTPS
}

func (site *Site) loadCaddyfileData() {
	site.caddyfileData = Caddyfile{
		FileName:     site.name + ".caddyfile",
		FilePath:     site.caddyfilePath(),
		Scheme:       site.scheme,
		Hostname:     site.domain,
		DocumentRoot: site.sitePath,
		Handler:      PHPServer,
	}
}

func (site *Site) normalizeName() error {
	if site.name == "" {
		return errors.New("normalize site name: site name cannot be empty")
	}

	transformer := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)))
	name, _, err := transform.String(transformer, site.name)
	if err != nil {
		return fmt.Errorf("remove accents from site name: %w", err)
	}

	site.name = buildDNSLabel(strings.ToLower(name))

	return nil
}

func buildDNSLabel(name string) string {
	builder := strings.Builder{}
	pendingHyphen := false

	for _, character := range name {
		if !isDNSLabelCharacter(character) {
			pendingHyphen = true

			continue
		}

		if pendingHyphen && builder.Len() > 0 {
			builder.WriteByte('-')
		}

		pendingHyphen = false
		builder.WriteRune(character)
	}

	label := builder.String()
	if len(label) > maximumDNSLabelLength {
		label = strings.TrimRight(label[:maximumDNSLabelLength], "-")
	}

	return label
}

func isDNSLabelCharacter(character rune) bool {
	if character >= 'a' && character <= 'z' {
		return true
	}

	return character >= '0' && character <= '9'
}

func (site *Site) definePath() error {
	if site.sitePath == "" {
		return errors.New("define site path: site path cannot be empty")
	}

	fileExists, err := checkFileExists(filepath.Join(site.sitePath, "public", "index.php"))
	if fileExists {
		site.sitePath = filepath.Join(site.sitePath, "public")

		return nil
	}

	if err != nil {
		return err
	}

	return nil
}

func (site *Site) defineDNS() error {
	if site.name == "" {
		return errors.New("define site dns: site name cannot be empty")
	}

	if err := site.checkDNSAvailability(); err != nil {
		return err
	}

	site.domain = site.name + ".test"

	return nil
}

func (site *Site) caddyfilePath() string {
	return filepath.Join(site.sitesDirectory, site.name+caddyFileExtension)
}

func (site *Site) checkDNSAvailability() error {
	fileExists, err := checkFileExists(site.caddyfilePath())
	if fileExists {
		return fmt.Errorf("DNS name %s is already in use", site.name)
	}

	return err
}

func (site *Site) reloadWebServer() error {
	if err := site.webServer.Reload(); err != nil {
		return fmt.Errorf("reload web server: %w", err)
	}

	return nil
}

func checkFileExists(filePath string) (bool, error) {
	_, err := os.Lstat(filePath)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("error checking file existence: %w", err)
	}

	return true, nil
}

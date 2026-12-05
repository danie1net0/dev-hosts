package site

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/gosimple/slug"
)

const (
	caddyFileExtension = ".caddyfile"
)

type WebServer interface {
	Reload() error
}

type Site struct {
	name           string
	domain         string
	sitePath       string
	sitesDirectory string
	caddyfileData  Caddyfile
	webServer      WebServer
}

func NewSite(name string, path string, sitesDirectory string, webServer WebServer) (*Site, error) {
	site := &Site{
		name:           name,
		sitePath:       path,
		sitesDirectory: sitesDirectory,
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

func (site *Site) loadCaddyfileData() {
	site.caddyfileData = Caddyfile{
		FileName:     site.name + ".caddyfile",
		FilePath:     site.caddyfilePath(),
		Scheme:       HTTP,
		Hostname:     site.domain,
		DocumentRoot: site.sitePath,
		Handler:      PHPServer,
	}
}

func (site *Site) normalizeName() error {
	if site.name == "" {
		return errors.New("normalize site name: site name cannot be empty")
	}

	site.name = slug.Make(site.name)

	return nil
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

	if !slug.IsSlug(site.name) {
		return errors.New("define site dns: site name must be a slug")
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

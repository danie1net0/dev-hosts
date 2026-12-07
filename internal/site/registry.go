package site

import (
	"fmt"
	"path/filepath"
	"strings"
)

type Registry struct {
	directory string
}

func NewRegistry(directory string) *Registry {
	return &Registry{
		directory: directory,
	}
}

func (registry *Registry) readSite(fileName string) (*Site, error) {
	caddyfile, err := loadCaddyfile(filepath.Join(registry.directory, fileName))
	if err != nil {
		return nil, fmt.Errorf("read site %s: %w", fileName, err)
	}

	return &Site{
		name:           strings.TrimSuffix(fileName, caddyFileExtension),
		domain:         caddyfile.Hostname,
		sitePath:       caddyfile.DocumentRoot,
		sitesDirectory: registry.directory,
		scheme:         caddyfile.Scheme,
		caddyfileData:  *caddyfile,
	}, nil
}

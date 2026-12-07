package site

import (
	"errors"
	"fmt"
	"io/fs"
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

func (registry *Registry) find(name string) (*Site, error) {
	linkedSite, err := registry.readSite(name + caddyFileExtension)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("site %s is not linked", name)
	}

	if err != nil {
		return nil, err
	}

	return linkedSite, err
}

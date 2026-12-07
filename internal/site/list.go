package site

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

func (registry *Registry) Sites() ([]*Site, error) {
	entries, err := os.ReadDir(registry.directory)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("read sites directory: %w", err)
	}

	sites := make([]*Site, 0, len(entries))

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), caddyFileExtension) {
			continue
		}

		linkedSite, err := registry.readSite(entry.Name())
		if err != nil {
			return nil, err
		}

		sites = append(sites, linkedSite)
	}

	return sites, nil
}

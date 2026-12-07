package site

import (
	"fmt"
	"os"
)

func (registry *Registry) Unlink(name string, webServer WebServer) (*Site, error) {
	normalizedName, err := normalizeName(name)
	if err != nil {
		return nil, err
	}

	linkedSite, err := registry.find(normalizedName)
	if err != nil {
		return nil, err
	}

	err = os.Remove(linkedSite.caddyfileData.FilePath)
	if err != nil {
		return nil, fmt.Errorf("unlink site %s: %w", linkedSite.name, err)
	}

	if err := webServer.Reload(); err != nil {
		return nil, err
	}

	return linkedSite, nil
}

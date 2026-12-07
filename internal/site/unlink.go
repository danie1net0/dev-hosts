package site

import (
	"fmt"
	"os"
)

func (registry *Registry) Unlink(name string, webServer WebServer) error {
	normalizedName, err := normalizeName(name)
	if err != nil {
		return err
	}

	linkedSite, err := registry.find(normalizedName)
	if err != nil {
		return err
	}

	err = os.Remove(linkedSite.caddyfileData.FilePath)
	if err != nil {
		return fmt.Errorf("unlink site %s: %w", linkedSite.name, err)
	}

	return webServer.Reload()
}

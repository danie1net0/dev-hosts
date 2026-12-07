package site

func (site *Site) Link() error {
	steps := []func() error{
		site.caddyfileData.Create,
		site.webServer.Reload,
	}

	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}

	return nil
}

package packagemanager

func errorMessage(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}

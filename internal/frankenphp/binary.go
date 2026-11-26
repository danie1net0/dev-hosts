package frankenphp

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
)

const (
	version        = "v1.14.0"
	releaseBaseURL = "https://github.com/php/frankenphp/releases/download/" + version
)

type Binary struct {
	baseURL      string
	architecture string
	destination  string
}

func NewBinary(baseURL string, architecture string, destination string) *Binary {
	return &Binary{
		baseURL:      baseURL,
		architecture: architecture,
		destination:  destination,
	}
}

func Default() (*Binary, error) {
	configDirectory, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}

	destination := filepath.Join(configDirectory, "devhosts", "bin", "frankenphp")

	return NewBinary(releaseBaseURL, runtime.GOARCH, destination), nil
}

func (binary *Binary) Install() error {
	_, err := os.Stat(binary.destination)
	if err == nil {
		return nil
	}

	if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("check frankenphp binary: %w", err)
	}

	name, err := assetName(binary.architecture)
	if err != nil {
		return err
	}

	response, err := http.Get(fmt.Sprintf("%s/%s", binary.baseURL, name))
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("download frankenphp with status %d", response.StatusCode)
	}

	destinationDirectory := filepath.Dir(binary.destination)
	err = os.MkdirAll(destinationDirectory, 0o755)
	if err != nil {
		return fmt.Errorf("create destination directory: %w", err)
	}

	temporaryFile, err := os.CreateTemp(destinationDirectory, "frankenphp-*")
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}
	defer os.Remove(temporaryFile.Name())
	defer temporaryFile.Close()

	_, err = io.Copy(temporaryFile, response.Body)
	if err != nil {
		return fmt.Errorf("write frankenphp binary: %w", err)
	}

	err = temporaryFile.Close()
	if err != nil {
		return fmt.Errorf("write frankenphp binary: %w", err)
	}

	err = os.Chmod(temporaryFile.Name(), 0o755)
	if err != nil {
		return fmt.Errorf("make frankenphp executable: %w", err)
	}

	err = os.Rename(temporaryFile.Name(), binary.destination)
	if err != nil {
		return fmt.Errorf("move frankenphp binary: %w", err)
	}

	return nil
}

func assetName(architecture string) (string, error) {
	if architecture == "arm64" {
		return "frankenphp-mac-arm64", nil
	}

	return "", fmt.Errorf("unsupported architecture %q", architecture)
}

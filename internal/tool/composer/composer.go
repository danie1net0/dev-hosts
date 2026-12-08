package composer

import (
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gitlab.com/danie1net0/dev-hosts/internal/platform/command"
)

const (
	composerInstallerURL = "https://getcomposer.org/installer"
	checksumURL          = "https://composer.github.io/installer.sig"
	phpBinary            = "php"
	composerBinary       = "composer"
	binaryRelativePath   = ".local/bin/" + composerBinary
)

type Downloader interface {
	Download(url string) ([]byte, error)
}

type Composer struct {
	installerPath      string
	temporaryDirectory string
	expectedChecksum   string
	calculatedChecksum string
	destinationPath    string
	downloader         Downloader
}

func NewComposer(homeDirectory string, downloader Downloader) *Composer {
	return &Composer{
		destinationPath: filepath.Join(homeDirectory, binaryRelativePath),
		downloader:      downloader,
	}
}

func (composer *Composer) BinaryDirectory() string {
	return filepath.Dir(composer.destinationPath)
}

func (composer *Composer) IsInPath() bool {
	binaryDirectory := composer.BinaryDirectory()

	return slices.ContainsFunc(filepath.SplitList(os.Getenv("PATH")), func(directory string) bool {
		return filepath.Clean(directory) == binaryDirectory
	})
}

func (composer *Composer) Install() error {
	alreadyInstalled, err := composer.checkComposerAlreadyInstalled()
	if err != nil {
		return err
	}

	if alreadyInstalled {
		return nil
	}

	defer composer.removeTemporaryDirectory()

	steps := []func() error{
		composer.ensurePHPAvailable,
		composer.createTemporaryDirectory,
		composer.downloadInstaller,
		composer.downloadExpectedChecksum,
		composer.calculateInstallerChecksum,
		composer.verifyChecksum,
		composer.installBinary,
	}

	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}

	return nil
}

func (composer *Composer) checkComposerAlreadyInstalled() (bool, error) {
	_, err := os.Lstat(composer.destinationPath)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("check composer is already installed: %w", err)
	}

	return true, nil
}

func (composer *Composer) removeTemporaryDirectory() {
	os.RemoveAll(composer.temporaryDirectory)
}

func (*Composer) ensurePHPAvailable() error {
	if err := command.RunSilently(phpBinary, "-v"); err != nil {
		return errors.New("php is not installed")
	}

	return nil
}

func (composer *Composer) createTemporaryDirectory() error {
	temporaryDirectory, err := os.MkdirTemp("", "devhosts-composer-")
	if err != nil {
		return fmt.Errorf("create temporary directory: %w", err)
	}

	composer.temporaryDirectory = temporaryDirectory

	return nil
}

func (composer *Composer) downloadInstaller() error {
	installer, err := composer.downloader.Download(composerInstallerURL)
	if err != nil {
		return err
	}

	installerPath := filepath.Join(composer.temporaryDirectory, "composer-setup.php")

	if err := os.WriteFile(installerPath, installer, 0o644); err != nil {
		return fmt.Errorf("write composer installer: %w", err)
	}

	composer.installerPath = installerPath

	return nil
}

func (composer *Composer) downloadExpectedChecksum() error {
	checksum, err := composer.downloader.Download(checksumURL)
	if err != nil {
		return err
	}

	composer.expectedChecksum = strings.TrimSpace(string(checksum))

	return nil
}

func (composer *Composer) calculateInstallerChecksum() error {
	file, err := os.Open(composer.installerPath)
	if err != nil {
		return fmt.Errorf("open composer installer: %w", err)
	}
	defer file.Close()

	hash := sha512.New384()

	if _, err := io.Copy(hash, file); err != nil {
		return fmt.Errorf("calculate installer checksum: %w", err)
	}

	composer.calculatedChecksum = hex.EncodeToString(hash.Sum(nil))

	return nil
}

func (composer *Composer) verifyChecksum() error {
	if composer.expectedChecksum != composer.calculatedChecksum {
		return fmt.Errorf("checksum mismatch: expected %s, got %s", composer.expectedChecksum, composer.calculatedChecksum)
	}

	return nil
}

func (composer *Composer) installBinary() error {
	installDirectory := composer.BinaryDirectory()

	if err := os.MkdirAll(installDirectory, 0o755); err != nil {
		return fmt.Errorf("create destination directory: %w", err)
	}

	if err := command.RunSilently(phpBinary, composer.installerPath, "--install-dir", installDirectory, "--filename", composerBinary); err != nil {
		return fmt.Errorf("install composer: %w", err)
	}

	return nil
}

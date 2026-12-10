package system

import (
	"errors"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

const popOSRelease = `NAME="Pop!_OS"
VERSION="26.04 LTS"
ID=pop
ID_LIKE="ubuntu debian"
PRETTY_NAME="Pop!_OS 26.04 LTS"
VERSION_ID="26.04"
HOME_URL="https://pop.system76.com"
VERSION_CODENAME=resolute
UBUNTU_CODENAME=resolute
LOGO=distributor-logo-pop-os
`

const debianOSRelease = `PRETTY_NAME="Debian GNU/Linux 13 (trixie)"
NAME="Debian GNU/Linux"
VERSION_ID="13"
VERSION="13 (trixie)"
VERSION_CODENAME=trixie
ID=debian
HOME_URL="https://www.debian.org/"
`

const linuxMintOSRelease = `NAME="Linux Mint"
VERSION="22.2 (Zara)"
ID=linuxmint
ID_LIKE="ubuntu debian"
PRETTY_NAME="Linux Mint 22.2"
VERSION_ID="22.2"
VERSION_CODENAME=zara
UBUNTU_CODENAME=noble
`

const linuxMintDebianEditionOSRelease = `PRETTY_NAME="LMDE 6 (faye)"
NAME="LMDE"
VERSION_ID="6"
VERSION="6 (faye)"
VERSION_CODENAME=faye
ID=linuxmint
ID_LIKE=debian
DEBIAN_CODENAME=bookworm
`

const archOSRelease = `NAME="Arch Linux"
PRETTY_NAME="Arch Linux"
ID=arch
BUILD_ID=rolling
`

func TestFetchOSRelease(test *testing.T) {
	testCases := []struct {
		name          string
		content       string
		wantOSRelease *OSRelease
	}{
		{
			name:    "reads ubuntu based pop os with ubuntu codename",
			content: popOSRelease,
			wantOSRelease: &OSRelease{
				ID:              "pop",
				IDLike:          []string{"ubuntu", "debian"},
				VersionCodename: "resolute",
				UbuntuCodename:  "resolute",
			},
		},
		{
			name:    "reads debian without ID_LIKE",
			content: debianOSRelease,
			wantOSRelease: &OSRelease{
				ID:              "debian",
				VersionCodename: "trixie",
			},
		},
		{
			name:    "reads linux mint with its own codename and ubuntu codename",
			content: linuxMintOSRelease,
			wantOSRelease: &OSRelease{
				ID:              "linuxmint",
				IDLike:          []string{"ubuntu", "debian"},
				VersionCodename: "zara",
				UbuntuCodename:  "noble",
			},
		},
		{
			name:    "reads linux mint debian edition with debian codename",
			content: linuxMintDebianEditionOSRelease,
			wantOSRelease: &OSRelease{
				ID:              "linuxmint",
				IDLike:          []string{"debian"},
				VersionCodename: "faye",
				DebianCodename:  "bookworm",
			},
		},
		{
			name:          "reads arch without ID_LIKE and codename",
			content:       archOSRelease,
			wantOSRelease: &OSRelease{ID: "arch"},
		},
		{
			name:          "removes single quotes",
			content:       "ID='fedora'\nVERSION_CODENAME=''",
			wantOSRelease: &OSRelease{ID: "fedora"},
		},
		{
			name:          "splits ID_LIKE on any whitespace",
			content:       "ID=rocky\nID_LIKE=\"  rhel   centos fedora \"",
			wantOSRelease: &OSRelease{ID: "rocky", IDLike: []string{"rhel", "centos", "fedora"}},
		},
		{
			name:          "keeps equals sign inside value",
			content:       "ID=custom\nVERSION_CODENAME=\"code=name\"",
			wantOSRelease: &OSRelease{ID: "custom", VersionCodename: "code=name"},
		},
		{
			name:          "ignores comments, blank lines and unknown keys",
			content:       "# comment\n\nNAME=\"Arch Linux\"\nID=arch\n",
			wantOSRelease: &OSRelease{ID: "arch"},
		},
		{
			name:          "returns empty release for empty file",
			content:       "",
			wantOSRelease: &OSRelease{},
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			osRelease, err := FetchOSRelease(newOSReleaseFileSystem(testCase.content))
			if err != nil {
				test.Fatalf("error = %v, want nil", err)
			}

			if !reflect.DeepEqual(osRelease, testCase.wantOSRelease) {
				test.Errorf("os release = %+v, want %+v", osRelease, testCase.wantOSRelease)
			}
		})
	}

	test.Run("returns missing file error with context", func(test *testing.T) {
		osRelease, err := FetchOSRelease(fstest.MapFS{})

		if !errors.Is(err, fs.ErrNotExist) {
			test.Errorf("error = %v, want %v", err, fs.ErrNotExist)
		}

		if wantPrefix := "unable to read os-release: "; !strings.HasPrefix(errorMessage(err), wantPrefix) {
			test.Errorf("error = %q, want prefix %q", errorMessage(err), wantPrefix)
		}

		if osRelease != nil {
			test.Errorf("os release = %+v, want nil", osRelease)
		}
	})
}

func TestOSReleaseCandidates(test *testing.T) {
	testCases := []struct {
		name      string
		osRelease OSRelease
		want      []string
	}{
		{name: "puts ID before ID_LIKE entries", osRelease: OSRelease{ID: "pop", IDLike: []string{"ubuntu", "debian"}}, want: []string{"pop", "ubuntu", "debian"}},
		{name: "returns only ID without ID_LIKE", osRelease: OSRelease{ID: "debian"}, want: []string{"debian"}},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			if got := testCase.osRelease.Candidates(); !reflect.DeepEqual(got, testCase.want) {
				test.Errorf("Candidates() = %v, want %v", got, testCase.want)
			}
		})
	}

	test.Run("does not change ID_LIKE backing array", func(test *testing.T) {
		idLike := make([]string, 2, 3)
		idLike[0], idLike[1] = "ubuntu", "debian"
		osRelease := OSRelease{ID: "pop", IDLike: idLike}

		osRelease.Candidates()

		if !reflect.DeepEqual(idLike, []string{"ubuntu", "debian"}) || idLike[:3][2] != "" {
			test.Errorf("ID_LIKE changed to %v", idLike[:3])
		}
	})
}

func TestOSReleaseContainsFamily(test *testing.T) {
	testCases := []struct {
		name      string
		osRelease OSRelease
		family    string
		want      bool
	}{
		{name: "matches ID", osRelease: OSRelease{ID: "ubuntu", IDLike: []string{"debian"}}, family: "ubuntu", want: true},
		{name: "matches ID_LIKE entry", osRelease: OSRelease{ID: "pop", IDLike: []string{"ubuntu", "debian"}}, family: "debian", want: true},
		{name: "does not match missing family", osRelease: OSRelease{ID: "linuxmint", IDLike: []string{"debian"}}, family: "ubuntu", want: false},
		{name: "does not match partial name", osRelease: OSRelease{ID: "ubuntu-core"}, family: "ubuntu", want: false},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			if got := testCase.osRelease.ContainsFamily(testCase.family); got != testCase.want {
				test.Errorf("ContainsFamily(%q) = %v, want %v", testCase.family, got, testCase.want)
			}
		})
	}
}

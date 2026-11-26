package frankenphp

import (
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
)

const binaryContent = "fake frankenphp binary"

type recordingServer struct {
	*httptest.Server
	mutex sync.Mutex
	paths []string
}

func newRecordingServer(test *testing.T, handler http.HandlerFunc) *recordingServer {
	recording := &recordingServer{}
	recording.Server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		recording.mutex.Lock()
		recording.paths = append(recording.paths, request.URL.Path)
		recording.mutex.Unlock()

		handler(writer, request)
	}))
	test.Cleanup(recording.Close)

	return recording
}

func (recording *recordingServer) requestedPaths() []string {
	recording.mutex.Lock()
	defer recording.mutex.Unlock()

	return slices.Clone(recording.paths)
}

func serveBinary(writer http.ResponseWriter, request *http.Request) {
	io.WriteString(writer, binaryContent)
}

func serveStatus(status int) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(status)
	}
}

func serveInterruptedBinary(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Content-Length", "1000")
	io.WriteString(writer, binaryContent)
}

func failOnRequest(test *testing.T) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		test.Errorf("request to %s, want no request", request.URL.Path)
	}
}

func errorMessage(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}

func directoryEntries(test *testing.T, directory string) []string {
	test.Helper()

	entries, err := os.ReadDir(directory)
	if err != nil {
		test.Fatalf("read directory %s: %v", directory, err)
	}

	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	return names
}

func readOnlyDirectory(test *testing.T) string {
	test.Helper()

	if os.Geteuid() == 0 {
		test.Skip("root ignores directory permissions")
	}

	directory := filepath.Join(test.TempDir(), "read-only")

	err := os.Mkdir(directory, 0o555)
	if err != nil {
		test.Fatalf("create read-only directory: %v", err)
	}

	test.Cleanup(func() {
		os.Chmod(directory, 0o755)
	})

	return directory
}

func assertNotExist(test *testing.T, path string) {
	test.Helper()

	_, err := os.Stat(path)
	if !errors.Is(err, fs.ErrNotExist) {
		test.Errorf("stat %s error = %v, want not exist", path, err)
	}
}

func TestAssetName(test *testing.T) {
	testCases := []struct {
		name             string
		architecture     string
		wantName         string
		wantErrorMessage string
	}{
		{
			name:         "returns mac binary for arm64",
			architecture: "arm64",
			wantName:     "frankenphp-mac-arm64",
		},
		{
			name:             "rejects amd64 without released binary",
			architecture:     "amd64",
			wantErrorMessage: `unsupported architecture "amd64"`,
		},
		{
			name:             "rejects empty architecture",
			wantErrorMessage: `unsupported architecture ""`,
		},
	}

	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			name, err := assetName(testCase.architecture)

			if name != testCase.wantName {
				test.Errorf("name = %q, want %q", name, testCase.wantName)
			}

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}
		})
	}
}

func TestDefault(test *testing.T) {
	test.Run("uses release url, current architecture and user config directory", func(test *testing.T) {
		test.Setenv("HOME", test.TempDir())
		test.Setenv("XDG_CONFIG_HOME", "")

		configDirectory, err := os.UserConfigDir()
		if err != nil {
			test.Fatalf("user config directory: %v", err)
		}

		binary, err := Default()

		if err != nil {
			test.Fatalf("error = %v, want nil", err)
		}

		want := &Binary{
			baseURL:      "https://github.com/php/frankenphp/releases/download/v1.14.0",
			architecture: runtime.GOARCH,
			destination:  filepath.Join(configDirectory, "devhosts", "bin", "frankenphp"),
		}
		if !reflect.DeepEqual(binary, want) {
			test.Errorf("binary = %+v, want %+v", binary, want)
		}
	})

	test.Run("returns error when user config directory is unknown", func(test *testing.T) {
		test.Setenv("HOME", "")
		test.Setenv("XDG_CONFIG_HOME", "")

		binary, err := Default()

		if err == nil {
			test.Error("error = nil, want error")
		}

		if binary != nil {
			test.Errorf("binary = %+v, want nil", binary)
		}
	})
}

func TestBinaryInstall(test *testing.T) {
	test.Run("downloads executable binary into destination", func(test *testing.T) {
		server := newRecordingServer(test, serveBinary)
		destination := filepath.Join(test.TempDir(), "devhosts", "bin", "frankenphp")

		err := NewBinary(server.URL, "arm64", destination).Install()

		if err != nil {
			test.Fatalf("error = %v, want nil", err)
		}

		wantPaths := []string{"/frankenphp-mac-arm64"}
		if !reflect.DeepEqual(server.requestedPaths(), wantPaths) {
			test.Errorf("requested paths = %v, want %v", server.requestedPaths(), wantPaths)
		}

		content, err := os.ReadFile(destination)
		if err != nil {
			test.Fatalf("read destination: %v", err)
		}

		if string(content) != binaryContent {
			test.Errorf("content = %q, want %q", content, binaryContent)
		}

		information, err := os.Stat(destination)
		if err != nil {
			test.Fatalf("stat destination: %v", err)
		}

		if information.Mode().Perm() != 0o755 {
			test.Errorf("permissions = %v, want %v", information.Mode().Perm(), fs.FileMode(0o755))
		}

		entries := directoryEntries(test, filepath.Dir(destination))
		if !reflect.DeepEqual(entries, []string{"frankenphp"}) {
			test.Errorf("directory entries = %v, want only frankenphp", entries)
		}
	})

	test.Run("skips download when binary already exists", func(test *testing.T) {
		server := newRecordingServer(test, failOnRequest(test))
		destination := filepath.Join(test.TempDir(), "frankenphp")

		err := os.WriteFile(destination, []byte("existing binary"), 0o755)
		if err != nil {
			test.Fatalf("write existing binary: %v", err)
		}

		err = NewBinary(server.URL, "arm64", destination).Install()

		if err != nil {
			test.Errorf("error = %v, want nil", err)
		}

		content, err := os.ReadFile(destination)
		if err != nil {
			test.Fatalf("read destination: %v", err)
		}

		if string(content) != "existing binary" {
			test.Errorf("content = %q, want existing binary untouched", content)
		}
	})

	statusTestCases := []struct {
		name             string
		status           int
		wantErrorMessage string
	}{
		{
			name:             "returns error when release is not found",
			status:           http.StatusNotFound,
			wantErrorMessage: "download frankenphp with status 404",
		},
		{
			name:             "returns error when server fails",
			status:           http.StatusInternalServerError,
			wantErrorMessage: "download frankenphp with status 500",
		},
	}

	for _, testCase := range statusTestCases {
		test.Run(testCase.name, func(test *testing.T) {
			server := newRecordingServer(test, serveStatus(testCase.status))
			destination := filepath.Join(test.TempDir(), "devhosts", "bin", "frankenphp")

			err := NewBinary(server.URL, "arm64", destination).Install()

			if errorMessage(err) != testCase.wantErrorMessage {
				test.Errorf("error = %q, want %q", errorMessage(err), testCase.wantErrorMessage)
			}

			assertNotExist(test, filepath.Dir(destination))
		})
	}

	test.Run("rejects unsupported architecture without downloading", func(test *testing.T) {
		server := newRecordingServer(test, failOnRequest(test))
		destination := filepath.Join(test.TempDir(), "frankenphp")

		err := NewBinary(server.URL, "amd64", destination).Install()

		wantErrorMessage := `unsupported architecture "amd64"`
		if errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}

		assertNotExist(test, destination)
	})

	test.Run("returns error when binary cannot be checked", func(test *testing.T) {
		server := newRecordingServer(test, failOnRequest(test))
		regularFile := filepath.Join(test.TempDir(), "regular-file")

		err := os.WriteFile(regularFile, nil, 0o644)
		if err != nil {
			test.Fatalf("write regular file: %v", err)
		}

		err = NewBinary(server.URL, "arm64", filepath.Join(regularFile, "frankenphp")).Install()

		if !strings.HasPrefix(errorMessage(err), "check frankenphp binary: ") {
			test.Errorf("error = %q, want check frankenphp binary error", errorMessage(err))
		}
	})

	test.Run("returns error when download request fails", func(test *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(serveBinary))
		server.Close()
		destination := filepath.Join(test.TempDir(), "frankenphp")

		err := NewBinary(server.URL, "arm64", destination).Install()

		if err == nil {
			test.Error("error = nil, want request error")
		}

		assertNotExist(test, destination)
	})

	test.Run("removes temporary file when download is interrupted", func(test *testing.T) {
		server := newRecordingServer(test, serveInterruptedBinary)
		destination := filepath.Join(test.TempDir(), "devhosts", "bin", "frankenphp")

		err := NewBinary(server.URL, "arm64", destination).Install()

		if !strings.HasPrefix(errorMessage(err), "write frankenphp binary: ") {
			test.Errorf("error = %q, want write frankenphp binary error", errorMessage(err))
		}

		entries := directoryEntries(test, filepath.Dir(destination))
		if len(entries) != 0 {
			test.Errorf("directory entries = %v, want none", entries)
		}
	})

	test.Run("returns error when destination directory cannot be created", func(test *testing.T) {
		server := newRecordingServer(test, serveBinary)
		destination := filepath.Join(readOnlyDirectory(test), "bin", "frankenphp")

		err := NewBinary(server.URL, "arm64", destination).Install()

		if !strings.HasPrefix(errorMessage(err), "create destination directory: ") {
			test.Errorf("error = %q, want create destination directory error", errorMessage(err))
		}
	})

	test.Run("returns error when temporary file cannot be created", func(test *testing.T) {
		server := newRecordingServer(test, serveBinary)
		directory := readOnlyDirectory(test)

		err := NewBinary(server.URL, "arm64", filepath.Join(directory, "frankenphp")).Install()

		if !strings.HasPrefix(errorMessage(err), "create temporary file: ") {
			test.Errorf("error = %q, want create temporary file error", errorMessage(err))
		}

		entries := directoryEntries(test, directory)
		if len(entries) != 0 {
			test.Errorf("directory entries = %v, want none", entries)
		}
	})
}

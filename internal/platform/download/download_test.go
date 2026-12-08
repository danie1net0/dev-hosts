package download

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"
	"time"
)

const testTimeout = 5 * time.Second

func errorMessage(err error) string {
	if err == nil {
		return ""
	}

	return err.Error()
}

func startServer(test *testing.T, handler http.HandlerFunc) *httptest.Server {
	test.Helper()

	server := httptest.NewServer(handler)
	test.Cleanup(server.Close)

	return server
}

func assertTimeout(test *testing.T, err error) {
	test.Helper()

	var networkError net.Error
	if !errors.As(err, &networkError) || !networkError.Timeout() {
		test.Errorf("error = %v, want timeout", err)
	}
}

func waitForClientToGiveUp(request *http.Request) {
	select {
	case <-request.Context().Done():
	case <-time.After(2 * time.Second):
	}
}

func TestClientDownload(test *testing.T) {
	test.Run("returns response body", func(test *testing.T) {
		server := startServer(test, func(writer http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(writer, "installer content")
		})

		body, err := NewClient(testTimeout).Download(server.URL)
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if string(body) != "installer content" {
			test.Errorf("body = %q, want %q", body, "installer content")
		}
	})

	test.Run("returns empty body", func(test *testing.T) {
		server := startServer(test, func(http.ResponseWriter, *http.Request) {})

		body, err := NewClient(testTimeout).Download(server.URL)
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if len(body) != 0 {
			test.Errorf("body = %q, want empty", body)
		}
	})

	test.Run("returns status error without body", func(test *testing.T) {
		server := startServer(test, func(writer http.ResponseWriter, _ *http.Request) {
			writer.WriteHeader(http.StatusNotFound)
			fmt.Fprint(writer, "not found page")
		})

		body, err := NewClient(testTimeout).Download(server.URL + "/installer")

		if body != nil {
			test.Errorf("body = %q, want nil", body)
		}

		wantErrorMessage := "download from " + server.URL + "/installer with status 404 Not Found"
		if errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})

	test.Run("treats non ok success status as error", func(test *testing.T) {
		server := startServer(test, func(writer http.ResponseWriter, _ *http.Request) {
			writer.WriteHeader(http.StatusNoContent)
		})

		_, err := NewClient(testTimeout).Download(server.URL)

		if wantErrorMessage := "download from " + server.URL + " with status 204 No Content"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})

	test.Run("follows redirects", func(test *testing.T) {
		server := startServer(test, func(writer http.ResponseWriter, request *http.Request) {
			if request.URL.Path == "/old" {
				http.Redirect(writer, request, "/new", http.StatusFound)

				return
			}

			fmt.Fprint(writer, "moved content")
		})

		body, err := NewClient(testTimeout).Download(server.URL + "/old")
		if err != nil {
			test.Fatalf("unexpected error: %v", err)
		}

		if string(body) != "moved content" {
			test.Errorf("body = %q, want %q", body, "moved content")
		}
	})

	test.Run("returns read error with context when body is interrupted", func(test *testing.T) {
		server := startServer(test, func(writer http.ResponseWriter, _ *http.Request) {
			writer.Header().Set("Content-Length", "1000")
			fmt.Fprint(writer, "partial")
		})

		body, err := NewClient(testTimeout).Download(server.URL)

		if body != nil {
			test.Errorf("body = %q, want nil", body)
		}

		if !errors.Is(err, io.ErrUnexpectedEOF) {
			test.Errorf("error = %v, want %v", err, io.ErrUnexpectedEOF)
		}

		if wantErrorMessage := "read response from " + server.URL + ": unexpected EOF"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})

	test.Run("returns connection error with context", func(test *testing.T) {
		server := httptest.NewServer(http.NotFoundHandler())
		url := server.URL
		server.Close()

		body, err := NewClient(testTimeout).Download(url)

		if body != nil {
			test.Errorf("body = %q, want nil", body)
		}

		if !errors.Is(err, syscall.ECONNREFUSED) {
			test.Errorf("error = %v, want %v", err, syscall.ECONNREFUSED)
		}

		if wantPrefix := "download from " + url + ": "; !strings.HasPrefix(errorMessage(err), wantPrefix) {
			test.Errorf("error = %q, want prefix %q", errorMessage(err), wantPrefix)
		}
	})

	test.Run("times out when server does not respond", func(test *testing.T) {
		server := startServer(test, func(_ http.ResponseWriter, request *http.Request) {
			waitForClientToGiveUp(request)
		})

		_, err := NewClient(50 * time.Millisecond).Download(server.URL)

		assertTimeout(test, err)

		if wantPrefix := "download from " + server.URL + ": "; !strings.HasPrefix(errorMessage(err), wantPrefix) {
			test.Errorf("error = %q, want prefix %q", errorMessage(err), wantPrefix)
		}
	})

	test.Run("times out when body stalls", func(test *testing.T) {
		server := startServer(test, func(writer http.ResponseWriter, request *http.Request) {
			writer.Header().Set("Content-Length", "1000")
			fmt.Fprint(writer, "partial")
			writer.(http.Flusher).Flush()
			waitForClientToGiveUp(request)
		})

		_, err := NewClient(50 * time.Millisecond).Download(server.URL)

		assertTimeout(test, err)

		if wantPrefix := "read response from " + server.URL + ": "; !strings.HasPrefix(errorMessage(err), wantPrefix) {
			test.Errorf("error = %q, want prefix %q", errorMessage(err), wantPrefix)
		}
	})
}

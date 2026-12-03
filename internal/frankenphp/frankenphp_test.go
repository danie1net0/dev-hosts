package frankenphp

import (
	"fmt"
	"net"
	"testing"
)

func listenOnFreePort(test *testing.T) net.Listener {
	test.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		test.Fatal(err)
	}

	test.Cleanup(func() {
		listener.Close()
	})

	return listener
}

func TestCheckPortAvailable(test *testing.T) {
	test.Run("returns nil when nothing answers on address", func(test *testing.T) {
		listener := listenOnFreePort(test)
		address := listener.Addr().String()
		listener.Close()

		if err := checkPortAvailable(address); err != nil {
			test.Errorf("error = %v, want nil", err)
		}
	})

	test.Run("returns error with lsof hint when another program answers on address", func(test *testing.T) {
		address := listenOnFreePort(test).Addr().String()
		_, port, err := net.SplitHostPort(address)
		if err != nil {
			test.Fatal(err)
		}

		err = checkPortAvailable(address)

		wantErrorMessage := fmt.Sprintf(`%s is already in use by another program, run "lsof -i :%s" to find it`, address, port)
		if errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})

	test.Run("returns error for address without port", func(test *testing.T) {
		err := checkPortAvailable("127.0.0.1")

		if wantErrorMessage := "invalid address 127.0.0.1: address 127.0.0.1: missing port in address"; errorMessage(err) != wantErrorMessage {
			test.Errorf("error = %q, want %q", errorMessage(err), wantErrorMessage)
		}
	})
}

func TestConfigContent(test *testing.T) {
	got := string(configContent([]string{"first", "", "last"}))

	if want := "first\n\nlast\n"; got != want {
		test.Errorf("content = %q, want %q", got, want)
	}
}

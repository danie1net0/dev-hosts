package site

import (
	"testing"
)

func TestSchemeString(test *testing.T) {
	if got := HTTP.String(); got != "http" {
		test.Errorf("HTTP = %q, want %q", got, "http")
	}

	if got := HTTPS.String(); got != "https" {
		test.Errorf("HTTPS = %q, want %q", got, "https")
	}
}

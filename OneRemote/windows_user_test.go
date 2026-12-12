package OneRemote

import (
	"os"
	"testing"
)

func TestIsLocalWindowsDomain(t *testing.T) {
	hostname, err := os.Hostname()
	if err != nil {
		t.Fatalf("os.Hostname() error = %v", err)
	}
	for _, domain := range []string{"", ".", "localhost", hostname} {
		if !isLocalWindowsDomain(domain) {
			t.Fatalf("isLocalWindowsDomain(%q) = false, want true", domain)
		}
	}
	if isLocalWindowsDomain("example.test") {
		t.Fatal("remote domain should not be treated as local")
	}
}

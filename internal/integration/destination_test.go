package integration

import (
	"context"
	"net"
	"testing"
)

func TestDestinationPolicy(t *testing.T) {
	for _, bad := range []string{"http://example.org", "https://127.0.0.1:8443/h", "https://localhost", "https://service.localhost/x", "https://user@example.org", "https://example.org/path?q=x", "https://[::1]", "https://[::ffff:127.0.0.1]", "https://[fc00::1]", "https://[fe80::1%25eth0]", "https://10.0.0.1", "https://192.168.7.8", "https://169.254.169.254/", "https://100.64.0.1", "https://198.18.0.1"} {
		if ValidDestination(bad) {
			t.Fatal("invalid destination allowed", bad)
		}
	}
	if !ValidDestination("https://example.org/events") || !publicIP(net.ParseIP("1.1.1.1")) {
		t.Fatal("public address rejected")
	}
	if _, err := guardedDial(context.Background(), "tcp", "127.0.0.1:8687"); err != ErrGrant {
		t.Fatal("loopback dial allowed")
	}
}

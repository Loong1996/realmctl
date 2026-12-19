package sshlink

import (
	"os/exec"
	"strings"
	"testing"
)

func TestDependencyBootstrapOptIn(t *testing.T) {
	for _, script := range []string{checks, place, start, archiveDeps, runtimeDeps} {
		if err := exec.Command("sh", "-n", "-c", privileged(script)).Run(); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(script, preflight) {
			t.Fatal("missing installation guard")
		}
	}
	for _, script := range []string{checks, place, start} {
		if strings.Contains(script, "apt-get") || strings.Contains(script, "doctor --install") {
			t.Fatal("unexpected package installation")
		}
	}
	if !strings.Contains(runtimeDeps, "./realmctl doctor --install") || !strings.Contains(archiveDeps, "--no-remove tar coreutils") {
		t.Fatal("unexpected bootstrap plan")
	}
}

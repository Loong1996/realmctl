package cli

import (
	"strings"
	"testing"
)

func TestEmptyGrantOptionsRejected(t *testing.T) {
	a := &app{dataDir: t.TempDir()}
	for _, f := range []string{"--scope", "--server", "--write", "--rules", "--ttl", "--key-out", "--grants"} {
		val := ""
		if f == "--ttl" {
			val = "0h"
		}
		if err := a.apps([]string{"grant", "app", f, val}); err == nil || !strings.Contains(err.Error(), f) {
			t.Fatalf("%s accepted or sent to server: %v", f, err)
		}
	}
}

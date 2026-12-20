package cli

import (
	"strings"
	"testing"
	"time"

	"realmctl/internal/integration"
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

func TestAppLifetime(t *testing.T) {
	now := time.Now().UTC()
	reg := integration.Registration{}
	for _, step := range []struct {
		ttl                 string
		permanent, creating bool
		valid               bool
		want                time.Duration
	}{
		{"", false, true, true, 720 * time.Hour},
		{"", true, false, true, 0},
		{"", false, false, true, 0},
		{"12h", false, false, true, 12 * time.Hour},
		{"", false, false, true, 12 * time.Hour},
		{"permanent", false, true, true, 0},
		{"1m", true, false, false, 0},
		{"0s", false, false, false, 0},
		{"-7h", false, false, false, 0},
		{"8785h", false, false, false, 0},
		{"forever?", false, true, false, 0},
	} {
		err := setAppLifetime(&reg, step.ttl, step.permanent, step.creating, now)
		if (err == nil) != step.valid {
			t.Fatalf("lifetime %+v: %v", step, err)
		}
		if reg.Permanent != (step.want == 0) || reg.Expires.IsZero() != (step.want == 0) || step.want > 0 && !reg.Expires.Equal(now.Add(step.want)) {
			t.Fatalf("unexpected result %+v %+v", step, reg)
		}
	}
}

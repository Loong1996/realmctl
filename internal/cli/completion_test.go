package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWantRestart(t *testing.T) {
	for _, answer := range []string{"", "y", "Y", "yes", "是"} {
		if !wantRestart(answer) {
			t.Fatalf("expected yes for %q", answer)
		}
	}
	for _, answer := range []string{"n", "N", "no", "否"} {
		if wantRestart(answer) {
			t.Fatalf("expected no for %q", answer)
		}
	}
}

func TestBashCompletionCoversCommands(t *testing.T) {
	for _, word := range []string{"update", "reload", "upgrade", "account", "--alias", "--host", "--user", "--port", "--password-stdin", "--fingerprint", "--identity-file", "--origin", "--restart", "--tls-name", "rollback", "--parallel", "--dry-run", "adopt", "--pair", "--confirm", "completion", "dns", "rule", "allow", "service", "realm", "version"} {
		if !strings.Contains(bashCompletion, word) {
			t.Fatalf("completion missing %s", word)
		}
	}
	path := filepath.Join(t.TempDir(), "realmctl.bash")
	if err := os.WriteFile(path, []byte(bashCompletion), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("bash", "-n", path).Run(); err != nil {
		t.Fatal(err)
	}
}

func TestInstallBashCompletionOnce(t *testing.T) {
	home := t.TempDir()
	exe := filepath.Join(home, "realmctl", "realmctl")
	path, err := installBashCompletion(home, exe)
	if err != nil {
		t.Fatal(err)
	}
	script, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(script), "complete -F _realmctl "+shellSingle(exe)) {
		t.Fatalf("absolute path not registered:\n%s", script)
	}
	bashrc := filepath.Join(home, ".bashrc")
	raw, err := os.ReadFile(bashrc)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(raw), completionMarkStart) != 1 {
		t.Fatalf("bashrc:\n%s", raw)
	}
	if _, err := installBashCompletion(home, exe); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(bashrc)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(raw), completionMarkStart) != 1 {
		t.Fatalf("duplicated block:\n%s", raw)
	}
}

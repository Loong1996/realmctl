package install

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSelfAsset(t *testing.T) {
	name, err := SelfAsset("linux", "amd64")
	if err != nil || name != "realmctl-linux-amd64" {
		t.Fatal(name, err)
	}
	name, err = SelfAsset("linux", "arm64")
	if err != nil || name != "realmctl-linux-arm64" {
		t.Fatal(name, err)
	}
	if _, err := SelfAsset("darwin", "arm64"); err == nil {
		t.Fatal("expected unsupported os")
	}
}

func TestSumOf(t *testing.T) {
	sums := "abc  realmctl-linux-amd64\n" +
		"def *realmctl-linux-arm64\n"
	got, err := sumOf(sums, "realmctl-linux-arm64")
	if err != nil || got != "def" {
		t.Fatal(got, err)
	}
	if _, err := sumOf(sums, "missing"); err == nil {
		t.Fatal("expected missing asset")
	}
}

func TestVersionFromURL(t *testing.T) {
	u, err := url.Parse("https://github.com/Loong1996/realmctl/releases/download/v0.1.3/SHA256SUMS")
	if err != nil {
		t.Fatal(err)
	}
	if versionFromURL(u) != "v0.1.3" {
		t.Fatal(versionFromURL(u))
	}
	u, err = url.Parse("https://objects.githubusercontent.com/github-production-release-asset-1/file")
	if err != nil {
		t.Fatal(err)
	}
	if versionFromURL(u) != "" {
		t.Fatal(versionFromURL(u))
	}
}

func TestReplaceFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "realmctl")
	if err := os.WriteFile(path, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := replaceFile(path, []byte("new-binary")); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new-binary" {
		t.Fatal(string(got))
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("mode %v", info.Mode())
	}
	left, err := filepath.Glob(filepath.Join(dir, ".realmctl-new-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Fatal(left)
	}
}

func TestReleaseURLUsesVersion(t *testing.T) {
	got := releaseURL("v0.1.3", "realmctl-linux-amd64")
	if !strings.Contains(got, "/download/v0.1.3/realmctl-linux-amd64") {
		t.Fatal(got)
	}
}

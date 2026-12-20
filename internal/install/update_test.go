package install

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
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
	want := strings.Repeat("df", 32)
	sums := strings.Repeat("ac", 32) + "  realmctl-linux-amd64\n" + strings.ToUpper(want) + " *realmctl-linux-arm64\n"
	got, err := sumOf(sums, "realmctl-linux-arm64")
	if err != nil || got != want {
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

func TestReleaseCandidates(t *testing.T) {
	raw := "https://github.com/Loong1996/realmctl/releases/download/v0.1.4/realmctl-linux-amd64"
	t.Setenv("REALMCTL_MIRROR", "direct")
	got := releaseCandidates(raw, true)
	if len(got) != 1 || got[0] != raw {
		t.Fatal(got)
	}
	t.Setenv("REALMCTL_MIRROR", "")
	defaults := releaseCandidates(raw, true)
	t.Setenv("REALMCTL_MIRROR", "auto")
	got = releaseCandidates(raw, true)
	if !slices.Equal(defaults, got) {
		t.Fatal("unset mirror should behave like auto", defaults, got)
	}
	if len(got) != 4 || got[len(got)-1] != raw || !strings.HasPrefix(got[0], "https://gh-proxy.com/") {
		t.Fatal(got)
	}
	got = releaseCandidates(raw, false)
	if got[0] != raw || !strings.HasPrefix(got[1], "https://gh-proxy.com/") {
		t.Fatal(got)
	}
	t.Setenv("REALMCTL_MIRROR", "https://example.com")
	got = releaseCandidates(raw, true)
	if len(got) != 2 || got[0] != "https://example.com/"+raw {
		t.Fatal(got)
	}
}

func TestIdleBodyStopsWhenSilent(t *testing.T) {
	pr, pw := io.Pipe()
	defer pw.Close()
	body := &idleBody{rc: pr, idle: 50 * time.Millisecond}
	errCh := make(chan error, 1)
	go func() {
		_, err := body.Read(make([]byte, 8))
		errCh <- err
	}()
	select {
	case err := <-errCh:
		if err == nil || !strings.Contains(err.Error(), "下载停住了") {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("read stayed blocked")
	}
}

func TestReleaseURLUsesVersion(t *testing.T) {
	got := releaseURL("v0.1.3", "realmctl-linux-amd64")
	if !strings.Contains(got, "/download/v0.1.3/realmctl-linux-amd64") {
		t.Fatal(got)
	}
}

func TestOfficialManifestAndMirrorTrust(t *testing.T) {
	line := strings.Repeat("a", 64) + "  controller\n"
	for _, data := range []string{line + line, "abc  controller\n", strings.Repeat("z", 64) + "  controller\n"} {
		if _, err := sumOf(data, "controller"); err == nil {
			t.Fatal("accepted malformed digest")
		}
	}
	if got, err := manifestVersion("# realmctl v0.2.0\n"+line, ""); err != nil || got != "v0.2.0" {
		t.Fatal(got, err)
	}
	if got, err := manifestVersion(line, "v0.1.7"); err != nil || got != "v0.1.7" {
		t.Fatal(got, err)
	}
	if _, err := manifestVersion("# realmctl v0.2.0\n"+line, "v0.1.7"); err == nil {
		t.Fatal("mismatch")
	}
	raw := releaseURL("v0.2.0", "realmctl-linux-amd64")
	for _, mode := range []string{"direct", "off", "github", "http://mirror.invalid", "https://u@mirror.invalid/"} {
		t.Setenv("REALMCTL_MIRROR", mode)
		if list := releaseCandidates(raw, true); len(list) != 1 || list[0] != raw {
			t.Fatal(list)
		}
	}
}

func TestMirrorTimingAndCancellation(t *testing.T) {
	source := releaseURL("v0.6.1", "realmctl-linux-arm64")
	official, regular := githubClient(source)
	custom, other := githubClient("https://mirror.example/" + source)
	if regular != other || custom.Timeout != official.Timeout {
		t.Fatal("custom mirror lost normal transfer window")
	}
	for _, prefix := range autoMirrors {
		client, idle := githubClient(prefix + source)
		transport := client.Transport.(*http.Transport)
		if client.Timeout != official.Timeout || idle >= regular || transport.ResponseHeaderTimeout >= regular || transport.TLSHandshakeTimeout >= regular {
			t.Fatal("slow public mirror would delay fallback", prefix)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := fetchFirst(ctx, []string{"invalid URL"}, "", 8, nil); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled request tried another source", err)
	}
}

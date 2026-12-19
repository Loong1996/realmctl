package install

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// No network or service actions. The release is an isolated executable
// fixture, served by a local downloader that records the exact source URLs.
func TestOneClickInstaller(t *testing.T) {
	script, err := filepath.Abs("../../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(script); os.IsNotExist(err) {
		t.Skip("installer is not present in the test bundle")
	}
	tmp := t.TempDir()
	dest := filepath.Join(tmp, "test install")
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(tmp, name), []byte(text), 0700); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(tmp, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	write("uname", `#!/bin/sh
case "$1" in -s) echo Linux;; -m) echo arm64;; *) exit 1;; esac
`)
	const fixture = `#!/bin/sh
set -eu
case "$1" in
 version) echo v0.2.0;;
 realm)
    if [ "$FAIL_REALM" = yes ]; then exit 5; fi
    printf engine > "$(dirname "$0")/realm"
    chmod 755 "$(dirname "$0")/realm"
    ;;
 *) exit 7;;
esac
`
	write("verified", fixture)
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte(fixture)))
	manifest := "# realmctl v0.2.0\n" + sum + "  realmctl-linux-arm64\n"
	write("sums", manifest)
	write("curl", `#!/bin/sh
set -eu
while [ "$1" != -o ];do shift;done
out=$2
url=$3
echo "$url" >>"$HOME/urls"
case "$url" in
 https://github.com/Loong1996/realmctl/releases/*/SHA256SUMS)
   if [ "$NO_SUMS" = yes ];then exit 1;fi
   cp "$HOME/sums" "$out";;
 https://mirror.example/*) printf bad >"$out";;
 https://github.com/Loong1996/realmctl/releases/download/v0.2.0/realmctl-linux-arm64)
   if [ "$BAD" = yes ];then printf bad >"$out";else cp "$HOME/verified" "$out";fi;;
 *) exit 2;;
esac
`)
	write("mv", `#!/bin/sh
set -eu
case "$2" in
  */.realmctl-install.*/realmctl)
    if [ "$SWITCH" = reject ]; then exit 41;fi
    ;;
  */.realmctl-install.*/realm)
    if [ "$SWITCH" = interrupted ]; then
      /bin/mv "$@"
      kill -TERM "$PPID"
      exit 0
    fi
    ;;
esac
exec /bin/mv "$@"
`)
	run := func(ok bool, args ...string) {
		t.Helper()
		cmd := exec.Command("sh", script)
		cmd.Dir = tmp
		cmd.Env = append([]string{"PATH=" + tmp + ":" + os.Getenv("PATH"), "HOME=" + tmp, "REALMCTL_HOME=" + dest, "REALMCTL_COMPLETION=0", "FAIL_REALM=no", "NO_SUMS=no", "BAD=no", "SWITCH=normal"}, args...)
		out, err := cmd.CombinedOutput()
		if (err == nil) != ok {
			t.Fatalf("%v: %v %s", args, err, out)
		}
		leftovers, _ := filepath.Glob(filepath.Join(dest, ".realmctl-install.*"))
		if len(leftovers) > 0 {
			t.Fatal("incomplete cleanup")
		}
	}
	run(true)
	if got := read("urls"); !strings.Contains(got, "releases/latest/download/SHA256SUMS") || !strings.Contains(got, "download/v0.2.0/realmctl-linux-arm64") {
		t.Fatal(got)
	}
	if read("test install/realmctl") != fixture || read("test install/realm") != "engine" {
		t.Fatal("fresh install failed")
	}
	if err := os.Mkdir(filepath.Join(dest, "data"), 0700); err != nil {
		t.Fatal(err)
	}
	write("test install/data/state.json", "keep")
	write("test install/realmctl", "older")
	write("test install/realm", "custom")
	for _, mode := range []string{"reject", "interrupted"} {
		run(false, "REALMCTL_INSTALL_REALM=always", "SWITCH="+mode)
		if read("test install/realmctl") != "older" || read("test install/realm") != "custom" {
			t.Fatal("failed rollback", mode)
		}
	}
	run(false, "BAD=yes")
	run(false, "FAIL_REALM=yes", "REALMCTL_INSTALL_REALM=always")
	run(false, "REALMCTL_MIRROR=https://mirror.example", "NO_SUMS=yes")
	run(false, "REALMCTL_VERSION=v0/../1")
	run(false, "REALMCTL_SHA256="+sum)
	run(false, "REALMCTL_MIRROR=http://mirror.example")
	write("sums", manifest+manifest)
	run(false)
	write("sums", manifest)
	if read("test install/realmctl") != "older" || read("test install/realm") != "custom" {
		t.Fatal("failed download modified existing installation")
	}
	write("urls", "")
	run(true, "REALMCTL_MIRROR=https://mirror.example", "REALMCTL_VERSION=0.2.0")
	urls := strings.Split(strings.TrimSpace(read("urls")), "\n")
	if len(urls) != 3 || !strings.HasSuffix(urls[0], "v0.2.0/SHA256SUMS") || !strings.HasPrefix(urls[1], "https://mirror.example/") || !strings.HasPrefix(urls[2], "https://github.com/") {
		t.Fatal(urls)
	}
	run(true, "REALMCTL_SHA256="+sum, "REALMCTL_VERSION=v0.2.0", "NO_SUMS=yes")
	if read("test install/realmctl") != fixture || read("test install/realm") != "custom" || read("test install/data/state.json") != "keep" {
		t.Fatal("upgrade changed data or custom engine")
	}
	if err := os.Symlink(dest, filepath.Join(tmp, "link")); err != nil {
		t.Fatal(err)
	}
	run(false, "REALMCTL_HOME="+filepath.Join(tmp, "link"))
}

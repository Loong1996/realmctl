package install

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"realmctl/internal/paths"
	"realmctl/internal/storage"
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
echo "$1" >>"$HOME/executions"
case "$1" in
 version) echo v0.3.0;;
 realm)
    echo "$REALMCTL_MIRROR" >"$HOME/engine-source"
    if [ "$FAIL_REALM" = yes ]; then exit 5; fi
    printf engine > "$(dirname "$0")/realm"
    chmod 755 "$(dirname "$0")/realm"
    ;;
 *) exit 7;;
esac
`
	write("verified", fixture)
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte(fixture)))
	manifest := "# realmctl v0.3.0\n" + sum + "  realmctl-linux-arm64\n"
	write("sums", manifest)
	write("curl", `#!/bin/sh
set -eu
opts=$*
while [ "$1" != -o ];do shift;done
out=$2
url=$3
echo "$url" >>"$HOME/urls"
case "$url" in
 https://github.com/Loong1996/realmctl/releases/*/SHA256SUMS)
   if [ "$NO_SUMS" = yes ];then exit 1;fi
   cp "$HOME/sums" "$out";;
 https://gh-proxy.com/*)
   case "$opts" in *"--connect-timeout 6 --max-time 300"*"--speed-time 12 --retry 0"*) ;; *) exit 6;; esac
   if [ "$MIRROR_TEST" = healthy ];then cp "$HOME/verified" "$out";else printf bad >"$out";fi;;
 https://ghfast.top/*)
   if [ "$MIRROR_TEST" = corrupt ];then cp "$HOME/verified" "$out";else exit 2;fi;;
 https://mirror.example/*) printf bad >"$out";;
 https://github.com/Loong1996/realmctl/releases/download/v0.3.0/realmctl-linux-arm64|https://github.com/Loong1996/realmctl/releases/download/v0.4.0/realmctl-linux-arm64)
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
	run := func(ok bool, args ...string) string {
		t.Helper()
		cmd := exec.Command("sh", script)
		cmd.Dir = tmp
		cmd.Env = append([]string{"PATH=" + tmp + ":" + os.Getenv("PATH"), "TMPDIR=" + tmp, "HOME=" + tmp, "REALMCTL_HOME=" + dest, "REALMCTL_COMPLETION=0", "FAIL_REALM=no", "NO_SUMS=no", "BAD=no", "MIRROR_TEST=down", "SWITCH=normal"}, args...)
		out, err := cmd.CombinedOutput()
		if (err == nil) != ok {
			t.Fatalf("%v: %v %s", args, err, out)
		}
		leftovers, _ := filepath.Glob(filepath.Join(dest, ".realmctl-install.*"))
		previews, _ := filepath.Glob(filepath.Join(tmp, "realmctl-check.*"))
		if len(leftovers)+len(previews) > 0 {
			t.Fatal("incomplete cleanup")
		}
		return string(out)
	}
	preview := run(true, "REALMCTL_CHECK_ONLY=1", "REALMCTL_INSTALL_DEPS=1", "REALMCTL_COMPLETION=1")
	if !strings.Contains(preview, "自动镜像") || !strings.Contains(preview, "v0.3.0") || !strings.Contains(preview, "将新安装") || !strings.Contains(preview, "仅检查") {
		t.Fatal(preview)
	}
	if _, err = os.Lstat(dest); !os.IsNotExist(err) {
		t.Fatal("preview created the destination")
	}
	if _, err = os.Lstat(filepath.Join(tmp, "executions")); !os.IsNotExist(err) {
		t.Fatal("preview ran an executable")
	}
	if got := read("urls"); got != "https://github.com/Loong1996/realmctl/releases/latest/download/SHA256SUMS\n" {
		t.Fatal(got)
	}
	run(false, "REALMCTL_CHECK_ONLY=2")
	write("urls", "")
	run(true)
	if got := read("urls"); !strings.Contains(got, "releases/latest/download/SHA256SUMS") || !strings.Contains(got, "download/v0.3.0/realmctl-linux-arm64") {
		t.Fatal(got)
	}
	sequence := strings.Fields(read("urls"))
	if len(sequence) != 5 || !strings.HasPrefix(sequence[0], "https://github.com/") || !strings.HasSuffix(sequence[0], "SHA256SUMS") ||
		!strings.HasPrefix(sequence[1], "https://gh-proxy.com/") || !strings.HasPrefix(sequence[2], "https://ghfast.top/") ||
		!strings.HasPrefix(sequence[3], "https://api.gitproxy.dev/") || !strings.HasPrefix(sequence[4], "https://github.com/") {
		t.Fatal("expected official manifest and automatic mirror fallback", sequence)
	}
	if read("test install/realmctl") != fixture || read("test install/realm") != "engine" {
		t.Fatal("fresh install failed")
	}
	if read("engine-source") != "auto\n" {
		t.Fatal("automatic source not propagated to the engine")
	}
	run(true, "REALMCTL_MIRROR=direct", "REALMCTL_INSTALL_REALM=always")
	if read("engine-source") != "direct\n" {
		t.Fatal("direct mode not propagated to the engine")
	}
	for _, tc := range []struct {
		env, last string
		count     int
	}{
		{"MIRROR_TEST=healthy", "gh-proxy.com", 2},
		{"MIRROR_TEST=corrupt", "ghfast.top", 3},
		{"REALMCTL_MIRROR=direct", "github.com", 2},
	} {
		write("test install/realmctl", "old")
		write("urls", "")
		run(true, tc.env)
		urls := strings.Fields(read("urls"))
		if len(urls) != tc.count || !strings.HasPrefix(urls[len(urls)-1], "https://"+tc.last+"/") || read("test install/realmctl") != fixture {
			t.Fatal(tc.env, urls)
		}
	}
	write("urls", "")
	run(false, "NO_SUMS=yes", "MIRROR_TEST=healthy")
	if got := read("urls"); got != "https://github.com/Loong1996/realmctl/releases/latest/download/SHA256SUMS\n" {
		t.Fatal("missing official manifest must stop all downloads", got)
	}
	// A repeat installation must not replace the inode used by systemd.
	current := filepath.Join(dest, "realmctl")
	before, err := os.Stat(current)
	if err != nil {
		t.Fatal(err)
	}
	write("executions", "")
	write("urls", "")
	if got := run(true, "REALMCTL_CHECK_ONLY=1"); !strings.Contains(got, "无需替换") || read("executions") != "" {
		t.Fatal(got)
	}
	run(true, "BAD=yes")
	write("test install/realm", "custom")
	run(false, "REALMCTL_INSTALL_REALM=always", "FAIL_REALM=yes")
	if read("test install/realm") != "custom" {
		t.Fatal("failed Realm refresh overwrote the prior engine")
	}
	run(true, "REALMCTL_INSTALL_REALM=always", "BAD=yes")
	if read("test install/realm") != "engine" {
		t.Fatal("explicit Realm refresh was skipped")
	}
	after, err := os.Stat(current)
	if err != nil || !os.SameFile(before, after) || strings.Contains(read("urls"), "realmctl-linux-") {
		t.Fatal("identical binary downloaded or replaced")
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
	write("executions", "")
	if out := run(true, "REALMCTL_CHECK_ONLY=1"); !strings.Contains(out, "将替换") || !strings.Contains(out, "保留现有 Realm") || read("executions") != "" {
		t.Fatal(out)
	}
	run(false, "REALMCTL_VERSION=v0.2.0")
	for _, hdr := range []string{"# realmctl", "# realmctl v0.3.0 extra", "# realmctl not-a-version"} {
		write("sums", strings.Replace(manifest, "# realmctl v0.3.0", hdr, 1))
		run(false)
	}
	write("sums", manifest)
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
	run(true, "REALMCTL_MIRROR=https://mirror.example", "REALMCTL_VERSION=0.3.0")
	urls := strings.Split(strings.TrimSpace(read("urls")), "\n")
	if len(urls) != 3 || !strings.HasSuffix(urls[0], "v0.3.0/SHA256SUMS") || !strings.HasPrefix(urls[1], "https://mirror.example/") || !strings.HasPrefix(urls[2], "https://github.com/") {
		t.Fatal(urls)
	}
	run(true, "REALMCTL_SHA256="+sum, "REALMCTL_VERSION=v0.3.0", "NO_SUMS=yes")
	if read("test install/realmctl") != fixture || read("test install/realm") != "custom" || read("test install/data/state.json") != "keep" {
		t.Fatal("upgrade changed data or custom engine")
	}
	// Exercise the upgrade from the previous tag. The preview cannot run
	// either binary, touch metering history or create the new workflow store.
	next := strings.Replace(fixture, "v0.3.0", "v0.4.0", 1)
	write("verified", next)
	write("sums", fmt.Sprintf("# realmctl v0.4.0\n%x  realmctl-linux-arm64\n", sha256.Sum256([]byte(next))))
	data := filepath.Join(tmp, "external data")
	if err := os.Mkdir(data, 0700); err != nil {
		t.Fatal(err)
	}
	custom := "REALMCTL_DATA=" + data
	write("executions", "")
	for _, file := range []struct {
		name  string
		limit int64
	}{
		{"traffic.json", storage.TrafficSnapshotBytes},
		{"traffic.recent.json", storage.TrafficDeltaBytes},
	} {
		name := filepath.Join(data, file.name)
		write(filepath.Join("external data", file.name), "first bytes")
		if err := os.Truncate(name, file.limit); err != nil {
			t.Fatal(err)
		}
		if got := run(true, "REALMCTL_CHECK_ONLY=1", custom); strings.Contains(got, "超过") {
			t.Fatal(got)
		}
		if err := os.Truncate(name, file.limit+1); err != nil {
			t.Fatal(err)
		}
		got := run(true, "REALMCTL_CHECK_ONLY=1", custom)
		if !strings.Contains(got, "v0.4.0") || !strings.Contains(got, file.name+" 超过") || !strings.Contains(got, "备份") || read("executions") != "" {
			t.Fatal("missing read-only upgrade warning", got)
		}
		if got = run(true, "REALMCTL_CHECK_ONLY=1"); strings.Contains(got, file.name+" 超过") {
			t.Fatal("wrong data directory", got)
		}
		if info, err := os.Stat(name); err != nil || info.Size() != file.limit+1 {
			t.Fatal("preview changed metering history", err)
		}
		if err := os.Truncate(name, 11); err != nil {
			t.Fatal(err)
		}
	}
	got := run(true, "REALMCTL_VERSION=0.4.0", custom)
	if !strings.Contains(got, "线路与审批") || !strings.Contains(got, "v0.4.0") {
		t.Fatal("release upgrade guidance missing", got)
	}
	if read("test install/realmctl") != next || read("test install/realm") != "custom" || read("test install/data/state.json") != "keep" {
		t.Fatal("upgrade changed data or custom engine")
	}
	if read("external data/traffic.json") != "first bytes" || read("external data/traffic.recent.json") != "first bytes" {
		t.Fatal("changed metering files")
	}
	if _, err := os.Stat(filepath.Join(data, "workflows")); !os.IsNotExist(err) {
		t.Fatal("installer initialized a service data directory", err)
	}
	if got := run(true); !strings.Contains(got, "未替换程序") {
		t.Fatal(got)
	}
	// A new minor release must retain the metering preview and service
	// advice, in addition to showing the new server and key controls.
	currentRelease := strings.Replace(fixture, "v0.3.0", "v0.7.0", 1)
	write("verified", currentRelease)
	write("sums", fmt.Sprintf("# realmctl v0.7.0\n%x  realmctl-linux-arm64\n", sha256.Sum256([]byte(currentRelease))))
	history := filepath.Join(data, "traffic.recent.json")
	if err := os.Truncate(history, storage.TrafficDeltaBytes+1); err != nil {
		t.Fatal(err)
	}
	if got := run(true, "REALMCTL_CHECK_ONLY=1", custom); !strings.Contains(got, "traffic.recent.json 超过") {
		t.Fatal("missing metering warning for v0.7.0", got)
	}
	if err := os.Truncate(history, 11); err != nil {
		t.Fatal(err)
	}
	out := run(true, "MIRROR_TEST=healthy", custom)
	for _, term := range []string{"添加服务器", "永久有效", "自动镜像", "realmctl storage", "realmctl panel install", "继续配对"} {
		if !strings.Contains(out, term) {
			t.Fatal("v0.7.0 install guidance missing", term, out)
		}
	}
	if read("test install/realmctl") != currentRelease || read("test install/data/state.json") != "keep" || read("external data/traffic.recent.json") != "first bytes" {
		t.Fatal("v0.7.0 upgrade did not preserve user files")
	}
	if strings.Contains(out, "直接对外访问") {
		t.Fatal("v0.7.0 must not advertise the newer API editor")
	}
	patch := strings.Replace(fixture, "v0.3.0", "v0.7.1", 1)
	write("verified", patch)
	write("sums", fmt.Sprintf("# realmctl v0.7.1\n%x  realmctl-linux-arm64\n", sha256.Sum256([]byte(patch))))
	out = run(true, "MIRROR_TEST=healthy", custom)
	for _, term := range []string{"设置 → 第三方 API", "直接对外访问", "高级设置", "自动镜像"} {
		if !strings.Contains(out, term) {
			t.Fatal("v0.7.1 install guidance missing", term, out)
		}
	}
	if strings.Contains(out, "权限预设") {
		t.Fatal("older versions must not advertise grant presets")
	}
	preset := strings.Replace(fixture, "v0.3.0", "v0.9.0", 1)
	write("verified", preset)
	write("sums", fmt.Sprintf("# realmctl v0.9.0\n%x  realmctl-linux-arm64\n", sha256.Sum256([]byte(preset))))
	out = run(true, "MIRROR_TEST=healthy", custom)
	for _, term := range []string{"权限预设", "批量授权", "自动生成证书", "永久有效", "自动镜像"} {
		if !strings.Contains(out, term) {
			t.Fatal("v0.9.0 install guidance missing", term, out)
		}
	}
	if strings.Contains(out, "全部第三方 API 权限") || strings.Contains(out, "peer name") {
		t.Fatal("v0.9.0 must not advertise v0.10.0 features")
	}
	allScopes := strings.Replace(fixture, "v0.3.0", "v0.10.0", 1)
	write("verified", allScopes)
	write("sums", fmt.Sprintf("# realmctl v0.10.0\n%x  realmctl-linux-arm64\n", sha256.Sum256([]byte(allScopes))))
	out = run(true, "MIRROR_TEST=healthy", custom)
	for _, term := range []string{"全部第三方 API 权限", "一键全选", "编辑本机名称", "peer name", "自动生成证书", "自动镜像", "永久有效"} {
		if !strings.Contains(out, term) {
			t.Fatal("missing v0.10.0 install guidance", term, out)
		}
	}
	if strings.Contains(out, "中文别名") || !strings.Contains(out, "线路与审批") {
		t.Fatal("incorrect instructions for v0.10.0", out)
	}
	routes := strings.Replace(fixture, "v0.3.0", "v0.11.0", 1)
	write("verified", routes)
	write("sums", fmt.Sprintf("# realmctl v0.11.0\n%x  realmctl-linux-arm64\n", sha256.Sum256([]byte(routes))))
	out = run(true, "MIRROR_TEST=healthy", custom)
	for _, term := range []string{"线路管理 → 新建线路", "中文别名", "线路健康检测", "自动镜像", "peer name", "全部第三方 API 权限"} {
		if !strings.Contains(out, term) {
			t.Fatal("v0.11.0 installer missing", term, out)
		}
	}
	if strings.Contains(out, "线路与审批") {
		t.Fatal("superseded instructions", out)
	}
	if err := os.Symlink(dest, filepath.Join(tmp, "link")); err != nil {
		t.Fatal(err)
	}
	run(false, "REALMCTL_HOME="+filepath.Join(tmp, "link"))
	run(false, "REALMCTL_HOME="+filepath.Join(tmp, "link")+"/")
	write("test install/.ssh-managed", "")
	if _, err := exec.LookPath("flock"); err == nil {
		// Take the exact lock held by the SSH activation worker. Preview
		// remains available, but the installer may not change any files.
		lockDir := filepath.Join(dest, ".upgrades")
		lock, err := paths.Lock(lockDir)
		if err != nil {
			t.Fatal(err)
		}
		func() {
			defer lock.Close()
			write("urls", "")
			if got := run(false); !strings.Contains(got, "正在进行 SSH 升级") || read("urls") != "" {
				t.Fatal(got)
			}
			run(true, "REALMCTL_CHECK_ONLY=1")
		}()
		run(true)
		if err := os.Rename(lockDir, lockDir+".saved"); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(tmp, filepath.Join(dest, ".upgrades")); err != nil {
		t.Fatal(err)
	}
	run(false)
	if _, err := os.Stat(filepath.Join(tmp, ".lock")); !os.IsNotExist(err) {
		t.Fatal("followed an unsafe lock path")
	}
}

func TestServiceOptInIsPreviewOnly(t *testing.T) {
	tmp := t.TempDir()
	target := filepath.Join(tmp, "new install")
	script, err := filepath.Abs("../../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(script); os.IsNotExist(err) {
		t.Skip("installer missing")
	}
	if err = os.WriteFile(filepath.Join(tmp, "uname"), []byte("#!/bin/sh\ncase \"$1\" in -s) echo Linux;; -m) echo arm64;; esac\n"), 0700); err != nil {
		t.Fatal(err)
	}
	run := func(ok bool, args ...string) string {
		t.Helper()
		cmd := exec.Command("sh", script)
		cmd.Dir = tmp
		cmd.Env = append([]string{"HOME=" + tmp, "TMPDIR=" + tmp, "PATH=" + tmp + ":" + os.Getenv("PATH"),
			"REALMCTL_HOME=" + target, "REALMCTL_VERSION=v0.5.0", "REALMCTL_CHECK_ONLY=1", "REALMCTL_SHA256=" + strings.Repeat("0", 64)}, args...)
		out, err := cmd.CombinedOutput()
		if (err == nil) != ok {
			t.Fatalf("%v %v %s", args, err, out)
		}
		if _, e := os.Stat(target); !os.IsNotExist(e) {
			t.Fatal("preview changed destination")
		}
		return string(out)
	}
	if strings.Contains(run(true), "将启用") {
		t.Fatal("enabled service by default")
	}
	run(true, "REALMCTL_VERSION=v0.6.0", "REALMCTL_INSTALL_PANEL=1")
	run(false, "REALMCTL_INSTALL_PANEL=yes")
	run(false, "REALMCTL_INSTALL_PANEL=1", "REALMCTL_PANEL_LISTEN=0.0.0.0:8686")
	run(false, "REALMCTL_INSTALL_PANEL=1", "REALMCTL_PANEL_HTTPS=0", "REALMCTL_PANEL_TLS_NAME=panel.example.org")
	run(true, "REALMCTL_INSTALL_PANEL=1", "REALMCTL_PANEL_TLS_NAME=panel.example.org", "REALMCTL_PANEL_LISTEN=0.0.0.0:9866")
	run(false, "REALMCTL_ENABLE_API=1")
	run(false, "REALMCTL_ENABLE_API=1", "REALMCTL_API_ORIGIN=https://test.example.org", "REALMCTL_API_LISTEN=0.0.0.0:9443")
	common := []string{"REALMCTL_ENABLE_API=1", "REALMCTL_VERSION=v0.8.0", "REALMCTL_API_ORIGIN=https://api.example.org", "REALMCTL_API_LISTEN=0.0.0.0:9443"}
	if out := run(true, common...); !strings.Contains(out, "自动生成") || !strings.Contains(out, "本地 CA") {
		t.Fatal("missing default CA instructions", out)
	}
	run(false, append(common, "REALMCTL_API_TLS=acme")...)
	run(false, append(common, "REALMCTL_API_TLS=auto", "REALMCTL_API_ACCEPT_TERMS=1")...)
	run(false, append(common, "REALMCTL_API_TLS=http")...)
	run(false, append(common, "REALMCTL_API_TLS=acme", "REALMCTL_API_ACCEPT_TERMS=1", "REALMCTL_API_LISTEN=0.0.0.0:80")...)
	run(false, append(common, "REALMCTL_API_TLS=auto", "REALMCTL_API_CERT="+script, "REALMCTL_API_KEY="+script)...)
	if out := run(true, append(common, "REALMCTL_API_TLS=acme", "REALMCTL_API_ACCEPT_TERMS=1")...); !strings.Contains(out, "TCP 80") {
		t.Fatal(out)
	}
	run(false, "REALMCTL_INSTALL_PANEL=1", "REALMCTL_VERSION=v0.4.0")
	run(false, "REALMCTL_RESTART_SERVICE=1")
	out := run(true, "REALMCTL_INSTALL_PANEL=1", "REALMCTL_ENABLE_API=1", "REALMCTL_API_ORIGIN=https://test.example.org")
	for _, needle := range []string{"realmctl.service", "常驻面板", "127.0.0.1:9443", "仅检查"} {
		if !strings.Contains(out, needle) {
			t.Fatal("incomplete plan", out)
		}
	}
}

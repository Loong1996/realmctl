package sshlink

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"realmctl/internal/install"
)

// The scripts are constants. Only fixed feature switches are chosen locally. Do not
// interpolate host names, paths, downloaded text, or input from the browser.
const preflight = `set -eu
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
test "$(uname -s)" = Linux && test -d /run/systemd/system || exit 40
for c in systemctl mktemp stat; do command -v "$c" >/dev/null || exit 40; done
d=/opt/realmctl
case "$(uname -m)" in
 x86_64|amd64) arch=amd64;;
 aarch64|arm64) arch=arm64;;
 armv7l) arch=arm;;
 *) exit 40;;
esac
existing=no
if test -e "$d" || test -L "$d"; then
 test -d "$d" && test ! -L "$d" && test -f "$d/.ssh-managed" && test -x "$d/realmctl" || exit 41
 test "$(stat -c '%u:%a' "$d")" = "0:700" || exit 41
 existing=yes
fi
if test "$existing" = no; then
 if test -e /etc/systemd/system/realmctl.service || test -L /etc/systemd/system/realmctl.service || systemctl cat realmctl.service >/dev/null 2>&1; then exit 41; fi
 # Avoid writing a second installation alongside a manually running daemon.
 # Linux publishes local TCP listen ports in hexadecimal in these files.
 for sockets in /proc/net/tcp /proc/net/tcp6; do
  test -r "$sockets" || continue
  while read -r slot addr other state rest; do
   if test "$state" = 0A; then
    case "$addr" in *:21EF|*:21F0) exit 47;; esac
   fi
  done < "$sockets"
 done
fi
`

const checks = preflight + `
for c in tar sha256sum; do command -v "$c" >/dev/null || exit 40; done
`

// The bootstrap archive must be verified before its binary can be used.
// Only run this fixed prerequisite step after the occupancy checks above.
const archiveDeps = preflight + `
if ! command -v tar >/dev/null || ! command -v sha256sum >/dev/null; then
 export DEBIAN_FRONTEND=noninteractive
 if command -v apt-get >/dev/null; then
  apt-get update >&2 && apt-get install -y --no-install-recommends --no-upgrade --no-remove tar coreutils >&2 || exit 48
 elif command -v dnf >/dev/null; then
  dnf -y --setopt=install_weak_deps=False install tar coreutils >&2 || exit 48
 elif command -v yum >/dev/null; then
  yum -y install tar coreutils >&2 || exit 48
 else exit 48
 fi
fi
`

const runtimeDeps = checks + `
test "$existing" = yes || exit 41
cd "$d"
./realmctl doctor --install >/dev/null || exit 48
`

const place = checks + `
test "$existing" = no || exit 41
umask 077
mkdir -p /opt
stage=$(mktemp -d /opt/.realmctl.XXXXXXXX)
trap 'if test -d "$stage"; then rm -f "$stage/realm" "$stage/realmctl" "$stage/SHA256SUMS" "$stage/.ssh-managed"; rmdir "$stage" || true; fi' EXIT
tar -xf - -C "$stage" realmctl realm SHA256SUMS || exit 42
(cd "$stage" && sha256sum -c SHA256SUMS >/dev/null) || exit 42
chmod 700 "$stage" "$stage/realm" "$stage/realmctl"
touch "$stage/.ssh-managed"
test ! -e "$d" && test ! -L "$d" || exit 41
mv -T -n "$stage" "$d"
test ! -e "$stage" || exit 41
`

const start = checks + `
test "$existing" = yes || exit 41
cd "$d"
if systemctl cat realmctl.service >/dev/null 2>&1; then
 test "$(systemctl show -p WorkingDirectory --value realmctl.service)" = "$d" || exit 41
 systemctl start realmctl.service || exit 43
else
 ./realmctl service install >/dev/null || exit 43
fi
i=0
until ./realmctl peer list --json >/dev/null 2>&1; do
 i=$((i+1)); test "$i" -lt 12 || exit 43
 sleep 1
done
./realmctl peer list --json
`

func privileged(script string) string {
	// Only use the target's existing noninteractive administrative authorization.
	quoted := "'" + strings.ReplaceAll(script, "'", "'\\''") + "'"
	return "if [ \"$(id -u)\" = 0 ]; then exec /bin/sh -c " + quoted + "; else exec sudo -n /bin/sh -c " + quoted + "; fi"
}

type Inspection struct {
	Arch     string `json:"arch"`
	Existing bool   `json:"existing"`
}

func Inspect(ctx context.Context, dir, target string) (Inspection, error) {
	var info Inspection
	out, err := run(ctx, dir, target, privileged(checks+`printf '%s %s\n' "$arch" "$existing"`), nil)
	if err != nil {
		return info, err
	}
	fields := strings.Fields(string(out))
	if len(fields) != 2 || (fields[0] != "arm" && fields[0] != "arm64" && fields[0] != "amd64") || (fields[1] != "yes" && fields[1] != "no") {
		return info, errors.New("无法识别目标机返回的系统信息")
	}
	return Inspection{Arch: fields[0], Existing: fields[1] == "yes"}, nil
}

// Bootstrap returns an invitation to the caller in memory only. Repeating a
// failed job resumes an already placed installation without replacing data.
func Bootstrap(ctx context.Context, dir, target string, bundles *install.Payloads, manage, metering, deps bool, stage func(string)) (string, error) {
	if deps {
		stage("检查目标机和解包依赖")
		if _, err := run(ctx, dir, target, privileged(archiveDeps), nil); err != nil {
			return "", err
		}
	}
	stage("检查主机和权限")
	info, err := Inspect(ctx, dir, target)
	if err != nil {
		return "", err
	}
	if !info.Existing {
		stage("准备 Linux " + info.Arch + " 安装包")
		payload, err := bundles.For(ctx, info.Arch)
		if err != nil {
			return "", err
		}
		stage("传送并校验程序")
		if _, err = run(ctx, dir, target, privileged(place), bytes.NewReader(payload)); err != nil {
			return "", err
		}
	}
	if deps {
		stage("检测并安装缺少的系统工具")
		if _, err := run(ctx, dir, target, privileged(runtimeDeps), nil); err != nil {
			return "", err
		}
	}
	stage("启动并检查服务")
	raw, err := run(ctx, dir, target, privileged(start), nil)
	if err != nil {
		return "", err
	}
	var state struct {
		Listen  string `json:"listen"`
		Running bool   `json:"running"`
	}
	if err = json.Unmarshal(raw, &state); err != nil {
		return "", fmt.Errorf("无法读取目标机的 realmctl 状态")
	}
	stage("建立仅回环的授权")
	script := checks + `test "$existing" = yes || exit 41
cd "$d"
`
	if state.Listen == "" {
		script += `./realmctl peer listen 127.0.0.1:8688 >/dev/null || exit 45
`
	} else if !state.Running || !(strings.HasPrefix(state.Listen, "127.0.0.1:") || strings.HasPrefix(state.Listen, "[::1]:")) {
		return "", errors.New("已有管理监听不在回环地址或未运行，已保留原配置，请核对后通过配对码连接")
	}
	if metering {
		script += "./realmctl traffic on >/dev/null || exit 46\n"
	}
	script += "./realmctl peer invite --json"
	if manage {
		script += " --manage"
	}
	raw, err = run(ctx, dir, target, privileged(script), nil)
	if err != nil {
		return "", err
	}
	var reply struct {
		Code string `json:"code"`
	}
	if json.Unmarshal(raw, &reply) != nil || reply.Code == "" {
		return "", errors.New("目标机未返回有效的配对码")
	}
	return reply.Code, nil
}

package sshlink

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode"

	"realmctl/internal/install"
	"realmctl/internal/upgrade"
)

// Unmanaged services are never claimed by normal install/upgrade requests.
var (
	ErrExisting = errors.New("检测到已有服务或安装目录，未修改。请选择「接管已有安装」检查原服务，或用现有服务的配对码连接")
	errAdopted  = errors.New("请使用已接管服务的检查流程")
)

const siteRoot = `set -eu
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
base=` + upgrade.SiteBase + `
`
const siteRoute = siteRoot + `
if test -f "$base/` + upgrade.SiteRecord + `" || test -f "$base/` + upgrade.SitePending + `"; then exit 54; fi
`

// All helper names, root paths and arguments are constants. Never interpolate
// installation paths, host names, passwords or user-provided shell text.
const sitePrerequisites = siteRoot + `
test "$(uname -s)" = Linux && test -d /run/systemd/system || exit 40
for c in systemctl systemd-run tar sha256sum stat mktemp flock df awk; do command -v "$c" >/dev/null || exit 55; done
for folder in /var /var/lib; do
 test -d "$folder" && test ! -L "$folder" && test "$(stat -c %u "$folder")" = 0 || exit 56
 mode=$(stat -c %a "$folder")
 test "$((0$mode & 022))" = 0 || exit 56
done
if test -e "$base" || test -L "$base"; then
 test -d "$base" && test ! -L "$base" && test "$(stat -c '%u:%a' "$base")" = '0:700' || exit 56
fi
umask 077
`
const siteArch = sitePrerequisites + `
case "$(uname -m)" in
 x86_64|amd64) echo amd64;;
 aarch64|arm64) echo arm64;;
 armv7l) echo arm;;
 *) exit 40;;
esac
`
const reviewSite = sitePrerequisites + `
space=$(df -Pk /var/lib | awk 'NR==2 {print $4}')
case "$space" in ''|*[!0-9]*) exit 58;; esac
test "$space" -gt 65536 || exit 58
tmp=$(mktemp -d /var/lib/.realmctl-review.XXXXXXXX) || exit 56
trap 'rm -f "$tmp/probe" "$tmp/SHA256SUMS"; rmdir "$tmp" || true' EXIT
trap 'exit 1' HUP INT TERM
tar -xf - -C "$tmp" probe SHA256SUMS || exit 42
(cd "$tmp" && sha256sum -c SHA256SUMS >/dev/null) || exit 42
chmod 700 "$tmp/probe"
"$tmp/probe" managed-inspect `

// Execute only the exact controller that was approved and passed its health
// window. The open descriptor keeps the selected inode stable across renames.
const issueSiteInvite = sitePrerequisites + `
read -r id
` + validateID + `
read -r expected
pid=$(systemctl show -p MainPID --value realmctl.service)
case "$pid" in ''|0|1|*[!0-9]*) exit 57;; esac
exec 7<"/proc/$pid/exe"
actual=$(sha256sum /proc/self/fd/7)
test "${actual%% *}" = "$expected" || exit 57
exec /proc/self/fd/7 managed-invite "$id"
`

func inspectSite(ctx context.Context, dir, target string, rollback bool, packages *install.FleetPackages) (buildInfo, error) {
	var info buildInfo
	raw, err := run(ctx, dir, target, privileged(siteArch), nil)
	if err != nil {
		return info, err
	}
	info.Arch = string(raw)
	if _, err = install.SelfAsset("linux", info.Arch); err != nil {
		return info, errors.New("目标机 CPU 架构不可用")
	}
	b, err := packages.For(ctx, info.Arch)
	if err != nil {
		return info, err
	}
	archive, err := b.Inspector()
	if err != nil {
		return info, err
	}
	review := reviewSite + "review || exit 53"
	if rollback {
		review = reviewSite + "rollback || exit 53"
	}
	data, err := run(ctx, dir, target, privileged(review), bytes.NewReader(archive))
	if err != nil {
		return info, err
	}
	var probe upgrade.Probe
	if json.Unmarshal(data, &probe) != nil {
		return info, errors.New("无法读取目标机的接管预检结果")
	}
	if e := probe.Problem; e != "" && len(e) < 512 && strings.IndexFunc(e, unicode.IsControl) < 0 {
		return info, errors.New(e)
	}
	if probe.Problem != "" || !probe.Site.Valid() || !probe.Active.Valid() || probe.Rules < 0 || probe.ConfigBytes > 66<<20 {
		return info, errors.New("目标机的接管信息不完整")
	}
	if probe.Site.Node == upgrade.NodeID() {
		return info, errors.New("不能接管管理端自身，请在本机更新")
	}
	info.Site = &probe.Site
	info.Server = probe.Site.ID()
	info.Active, info.Backup = probe.Active, probe.Backup
	info.Interrupted, info.Free, info.Rules, info.ConfigBytes = probe.Interrupted, probe.Free, probe.Rules, probe.ConfigBytes
	return info, nil
}

// Only the in-memory caller receives the one-time invitation, over the
// pinned SSH route. Job results and browser responses never contain it.
func (p *UpdatePlan) Invite(ctx context.Context, dir, host string) (string, error) {
	r := p.Request
	if !r.Claim || r.Pair == "" || r.Check() != nil {
		return "", errors.New("该预览未申请新配对")
	}
	ctx = PinInventory(ctx, p.inventory)
	raw, err := run(ctx, dir, host, privileged(issueSiteInvite), strings.NewReader(r.ID+"\n"+r.To.Hash+"\n"))
	if err != nil {
		return "", err
	}
	var v struct {
		Code string `json:"code"`
	}
	if json.Unmarshal(raw, &v) != nil || len(v.Code) > 8192 || !strings.HasPrefix(v.Code, "realmctl-v1.") {
		return "", errors.New("目标机未返回有效配对码")
	}
	return v.Code, nil
}

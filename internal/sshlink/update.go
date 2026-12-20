package sshlink

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"realmctl/internal/install"
	"realmctl/internal/model"
	"realmctl/internal/storage"
	"realmctl/internal/upgrade"
)

// Only installations created by the SSH installer qualify. Do not attempt
// to convert a user's existing service, authorize a new peer or change ports.
const managed = checks + `
test "$existing" = yes && test ! -L "$d/realmctl" && test ! -L "$d/.ssh-managed" && test ! -L "$d/data" || exit 49
test "$(systemctl show -p WorkingDirectory --value realmctl.service)" = "$d" || exit 49
for c in flock sed df base64 systemd-run; do command -v "$c" >/dev/null || exit 49; done
cd "$d"
base=$d/.upgrades
if test -e "$base" || test -L "$base"; then
 test -d "$base" && test ! -L "$base" && test "$(stat -c '%u:%a' "$base")" = "0:700" || exit 49
fi
`

const checkBuild = siteRoute + managed + `
test -f data/peer-identity.pem && test ! -L data/peer-identity.pem || exit 49
echo "$arch"
./realmctl version
sha256sum realmctl
sed -n '/^-----BEGIN CERTIFICATE-----$/,/^-----END CERTIFICATE-----$/p' data/peer-identity.pem | sed '/^-/d' | base64 -d | sha256sum
df -Pk . | sed -n '2p'
for name in pending previous; do
 if test -f "$base/$name.json" && test ! -L "$base/$name.json"; then cat "$base/$name.json"; fi
 echo
done
`

const validateID = `
case "$id" in *[!a-f0-9]*|'') exit 49;; esac
test "${#id}" = 36 || exit 49
`

// The generated tar contains fixed names only. Consume the archive before
// invoking systemd. The SSH connection is never the parent of the restart.
const launchBuild = managed + uploadAndRun
const launchSite = sitePrerequisites + uploadAndRun
const uploadAndRun = `
umask 077
mkdir -p "$base"
exec 9>"$base/upload.lock"
flock -n 9 || exit 50
stage="$base/incoming"
if test -d "$stage" && test ! -L "$stage"; then
 rm -f "$stage/runner" "$stage/request.json" "$stage/candidate" "$stage/SHA256SUMS" "$stage/id"
 rmdir "$stage" || exit 49
fi
mkdir "$stage" || exit 49
trap 'if test -d "$stage"; then rm -f "$stage/runner" "$stage/request.json" "$stage/candidate" "$stage/SHA256SUMS" "$stage/id"; rmdir "$stage" || true; fi' EXIT
tar -xf - -C "$stage" runner request.json candidate id SHA256SUMS || exit 42
(cd "$stage" && sha256sum -c SHA256SUMS >/dev/null) || exit 42
chmod 700 "$stage/runner" "$stage/candidate"
test "$("$stage/runner" managed-activate --check)" = "` + upgrade.WorkerProtocol + `" || exit 53
read -r id <"$stage/id"
` + validateID + `
test ! -e "$base/$id" && test ! -e "$base/$id.json" || exit 50
mv -T "$stage" "$base/$id"
trap - EXIT
if ! systemd-run --quiet --unit="realmctl-upgrade-$id" "$base/$id/runner" managed-activate </dev/null; then
 if ! systemctl is-active --quiet "realmctl-upgrade-$id.service"; then
  rm -f "$base/$id/runner" "$base/$id/request.json" "$base/$id/candidate" "$base/$id/id" "$base/$id/SHA256SUMS"
  rmdir "$base/$id" || true
  exit 51
 fi
fi
exec 9>&-
i=0
while test ! -f "$base/$id.json"; do
 i=$((i+1)); test "$i" -lt 175 || exit 52
 sleep 1
done
cat "$base/$id.json"
`

const readBuild = siteRoot + `
read -r id
` + validateID + `
if test -f "$base/$id.json" || test -d "$base/$id"; then
 test ! -L "$base" && test "$(stat -c '%u:%a' "$base")" = '0:700' || exit 56
else
` + managed + `
fi
if test -f "$base/$id.json" && test ! -L "$base/$id.json"; then
 cat "$base/$id.json"
elif systemctl is-active --quiet "realmctl-upgrade-$id.service"; then echo running
else echo unknown
fi
`

type buildInfo struct {
	Site         *upgrade.Site
	Rules        int
	ConfigBytes  uint64
	Arch, Server string
	Active       upgrade.Image
	Backup       upgrade.Backup
	Interrupted  bool
	Free         uint64
}

func parseBuild(raw []byte) (buildInfo, error) {
	var info buildInfo
	bad := errors.New("目标机的版本、磁盘或身份信息不完整")
	lines := strings.Split(string(raw), "\n")
	if len(lines) < 5 || len(lines) > 7 {
		return info, bad
	}
	info.Arch = lines[0]
	if _, err := install.SelfAsset("linux", info.Arch); err != nil {
		return info, bad
	}
	h, f, df := strings.Fields(lines[2]), strings.Fields(lines[3]), strings.Fields(lines[4])
	if len(h) != 2 || h[1] != "realmctl" || len(f) != 2 || f[1] != "-" || len(df) < 6 {
		return info, bad
	}
	info.Active = upgrade.Image{Version: lines[1], Hash: h[0]}
	info.Server = f[0]
	available, err := strconv.ParseUint(df[3], 10, 54)
	if err != nil || !info.Active.Valid() || !upgrade.ValidHash(info.Server) || info.Server == upgrade.Digest(nil) {
		return info, bad
	}
	info.Free = available * 1024
	for i, raw := range lines[5:] {
		if raw == "" {
			continue
		}
		var b upgrade.Backup
		if json.Unmarshal([]byte(raw), &b) != nil {
			return info, bad
		}
		if b.Matches(info.Active) {
			info.Backup = b
			info.Interrupted = i == 0
			break
		}
	}
	return info, nil
}

type UpdatePlan struct {
	Rules     int
	inventory string
	Request   upgrade.Request
	Build     *install.Build
	Arch      string
}

func PlanUpdate(ctx context.Context, dir, target, action, expected string, packages *install.FleetPackages) (*UpdatePlan, error) {
	v, err := Routes(dir)
	if err != nil {
		return nil, err
	}
	if err = checkRevision(ctx, v); err != nil {
		return nil, err
	}
	ctx = PinInventory(ctx, v.Revision)
	claim := action == upgrade.Adopt
	var info buildInfo
	if claim {
		if packages.Version != "current" {
			return nil, errors.New("首次接管请使用与管理端相同的版本")
		}
		action = upgrade.Upgrade
	}
	if !claim {
		var raw []byte
		raw, err = run(ctx, dir, target, privileged(checkBuild), nil)
		if err == nil {
			info, err = parseBuild(raw)
		}
	}
	if claim || errors.Is(err, errAdopted) {
		info, err = inspectSite(ctx, dir, target, action == upgrade.Rollback, packages)
		if err == nil && !claim && !info.Site.Registered {
			return nil, ErrExisting
		}
	}
	if err != nil {
		return nil, err
	}
	if info.Server == upgrade.ServerID(dir) {
		return nil, errors.New("本机请使用本地升级，不能由同一任务重启管理端")
	}
	if expected != "" && expected != info.Server {
		return nil, errors.New("SSH 目标与已配对的服务器身份不一致")
	}
	req := upgrade.Request{Site: info.Site, Claim: claim, ID: model.NewToken(), Action: action, Server: info.Server, From: info.Active}
	if action == upgrade.Rollback && !info.Backup.Matches(info.Active) {
		return nil, errors.New("没有匹配当前版本的可用回滚快照")
	}
	if action == upgrade.Upgrade && info.Interrupted {
		return nil, errors.New("上次更新中断，请先回滚")
	}
	b, err := packages.For(ctx, info.Arch)
	if err != nil {
		return nil, err
	}
	req.To = b.Image
	if action == upgrade.Rollback {
		req.To = info.Backup.Old
	}
	if err = req.Check(); err != nil {
		return nil, err
	}
	if req.From.Hash != req.To.Hash && info.Free < uint64(b.Bytes())+info.ConfigBytes+storage.ReserveBytes+(1<<20) {
		return nil, errors.New("无法在传送程序后保留至少 64 MiB 可用空间")
	}
	return &UpdatePlan{Rules: info.Rules, inventory: v.Revision, Request: req, Build: b, Arch: info.Arch}, nil
}

func decodeResult(raw []byte, id string) (upgrade.Result, error) {
	var r upgrade.Result
	if json.Unmarshal(raw, &r) != nil || !r.Valid(id) {
		return upgrade.Result{}, errors.New("无法确认目标机返回的任务结果")
	}
	return r, nil
}

// Recover only observes the original worker. An interrupted transport must
// never submit another restart, even when the first response was lost.
func Recover(ctx context.Context, dir, host, id string) (upgrade.Result, error) {
	if !upgrade.ValidID(id) {
		return upgrade.Result{}, errors.New("无效的升级任务编号")
	}
	for {
		if err := Allowed(dir, host); err != nil {
			return upgrade.Result{}, err
		}
		out, err := run(ctx, dir, host, privileged(readBuild), strings.NewReader(id+"\n"))
		if err == nil && string(out) != "running" && string(out) != "unknown" {
			return decodeResult(out, id)
		}
		if err == nil && string(out) == "unknown" {
			return upgrade.Result{}, errors.New("未找到任务回执，请核对目标机的服务版本")
		}
		select {
		case <-ctx.Done():
			return upgrade.Result{}, errors.New("管理连接中断，结果待确认")
		case <-time.After(3 * time.Second):
		}
	}
}

func (p *UpdatePlan) Execute(ctx context.Context, dir, host string, stage func(string)) upgrade.Result {
	r := p.Request
	failed := func(state string, err error) upgrade.Result {
		return upgrade.Result{ID: r.ID, State: state, Problem: err.Error()}
	}
	if p.inventory != "" {
		ctx = PinInventory(ctx, p.inventory)
		v, e := Routes(dir)
		if e != nil || checkRevision(ctx, v) != nil {
			return failed("failed", ErrChanged)
		}
	}
	if r.From.Hash == r.To.Hash && !r.Claim {
		return upgrade.Result{ID: r.ID, State: "unchanged"}
	}
	archive, err := p.Build.Archive(r)
	if err != nil {
		return failed("failed", err)
	}
	stage(fmt.Sprintf("传送并校验 %s · 重启及自检", r.To.Version))
	script := launchBuild
	if r.Site != nil {
		script = launchSite
		stage("核对原服务、备份配置并原地切换")
		if r.From.Hash == r.To.Hash {
			stage("核对原服务并登记接管，不重启")
		}
	}
	raw, err := run(ctx, dir, host, privileged(script), bytes.NewReader(archive))
	if err == nil {
		var result upgrade.Result
		if result, err = decodeResult(raw, r.ID); err == nil {
			return result
		}
	}
	var refusal *rejected
	if errors.As(err, &refusal) {
		return failed("failed", err)
	}
	stage("连接中断，查询目标机回执")
	result, recoverErr := Recover(ctx, dir, host, r.ID)
	if recoverErr != nil {
		return failed("unknown", fmt.Errorf("%v。%w", err, recoverErr))
	}
	return result
}

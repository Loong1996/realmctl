package upgrade

import (
	"bytes"
	"context"
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"realmctl/internal/meter"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/storage"
)

const (
	serviceName = "realmctl.service"
	unitLimit   = 1 << 20
	stateLimit  = 64 << 20
)

var (
	errLayout   = errors.New("无法确认现有安装。请检查 realmctl.service 的程序路径、工作目录和数据目录")
	errUnsafe   = errors.New("目录或程序权限不符合接管条件。请核对符号链接、文件所有者及组和其他用户的写权限")
	errService  = errors.New("未找到正在运行的 realmctl.service。请在目标机确认服务名称与运行状态")
	errChanged  = errors.New("服务、程序、配置或主机身份自预览后发生变化，请重新检查")
	errBinding  = errors.New("接管记录与当前服务不符，请在目标机核对安装目录和 systemd 单元")
	errBusy     = errors.New("已有安装或升级正在操作此服务，请稍后重试")
	errIdentity = errors.New("无法确认原服务的身份、版本或控制接口，请在目标机核对运行中的程序")
	errHistory  = errors.New("升级目录异常或已存在，未改动原文件。请在目标机核对升级记录和备份")
	errSpace    = errors.New("空间不足，无法在保留原程序、配置和升级包后预留 64 MiB")
)

// Local-only facts. Never serialize the raw unit, settings or command line.
type inspection struct {
	view         Inspection
	config, unit []byte
}

func (s Site) location() serviceLocation {
	return serviceLocation{root: s.Dir, data: s.Data, legacy: true}
}

func registered() (registration, bool, error) {
	var r registration
	if absent(SiteBase) {
		return r, false, nil
	}
	if !privateRoot(SiteBase) {
		return r, false, errUnsafe
	}
	for _, name := range []string{SitePending, SiteRecord} {
		if absent(siteFile(name)) {
			continue
		}
		b, err := regular(siteFile(name), 32<<10)
		if err != nil || json.Unmarshal(b, &r) != nil || !r.Site.Valid() || !ValidID(r.Task) || !r.Build.Valid() {
			return registration{}, false, errBinding
		}
		return r, true, nil
	}
	return registration{}, false, nil
}

func fields(ctx context.Context) (map[string]string, []byte, error) {
	keys := []string{"MainPID", "ActiveState", "LoadState", "User", "WorkingDirectory", "FragmentPath", "NeedDaemonReload", "DynamicUser"}
	args := []string{"show", "--no-pager"}
	for _, k := range keys {
		args = append(args, "-p", k)
	}
	raw, err := command(ctx, "systemctl", append(args, serviceName)...)
	if err != nil {
		return nil, nil, errService
	}
	info := map[string]string{}
	for _, l := range strings.Split(raw, "\n") {
		k, v, ok := strings.Cut(l, "=")
		if ok {
			info[k] = v
		}
	}
	if info["LoadState"] != "loaded" {
		return nil, nil, errService
	}
	if info["NeedDaemonReload"] == "yes" || info["DynamicUser"] == "yes" {
		return nil, nil, errLayout
	}
	if u := info["User"]; u != "" && u != "root" && u != "0" {
		return nil, nil, errUnsafe
	}
	if !trustedFile(info["FragmentPath"], false) {
		return nil, nil, errUnsafe
	}
	unit, err := command(ctx, "systemctl", "cat", "--no-pager", serviceName)
	if err != nil || unit == "" || len(unit) > unitLimit {
		return nil, nil, errLayout
	}
	return info, []byte(unit + "\n"), nil
}

// Extract only options used by the realmctl process itself, never shell or
// unit directives. Cross-check the resulting data directory with /overview.
func invocation(dir string, argv, env []byte) (string, error) {
	args := strings.Split(strings.TrimSuffix(string(argv), "\x00"), "\x00")
	if len(args) < 2 || args[0] != filepath.Join(dir, "realmctl") {
		return "", errLayout
	}
	data := ""
	serve := false
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "serve":
			if serve || i != 1 && data == "" {
				return "", errLayout
			}
			serve = true
		case "--data":
			if data != "" || i+1 == len(args) || args[i+1] == "" {
				return "", errLayout
			}
			i++
			data = args[i]
		default:
			key, _, inline := strings.Cut(args[i], "=")
			switch key {
			case "--api-accept-terms":
				if !serve {
					return "", errLayout
				}
			case "--listen", "--api-listen", "--api-origin", "--api-key", "--api-cert", "--api-tls":
				if !serve {
					return "", errLayout
				}
				if !inline {
					i++
					if i == len(args) {
						return "", errLayout
					}
				}
			default:
				return "", errLayout
			}
		}
	}
	if !serve {
		return "", errLayout
	}
	if data == "" {
		for value := range bytes.SplitSeq(env, []byte{0}) {
			if name, ok := bytes.CutPrefix(value, []byte("REALMCTL_DATA=")); ok {
				data = string(name)
				break
			}
		}
	}
	if data == "" {
		data = filepath.Join(dir, "data")
	}
	if !safeDirectory(data) {
		return "", errLayout
	}
	return data, nil
}

func runningData(dir string, pid int) (string, error) {
	proc := "/proc/" + strconv.Itoa(pid)
	file, e := os.Readlink(proc + "/exe")
	cwd, ce := os.Readlink(proc + "/cwd")
	if e != nil || ce != nil || file != filepath.Join(dir, "realmctl") || cwd != dir {
		return "", errLayout
	}
	raw, err := os.ReadFile(proc + "/cmdline")
	if err != nil || len(raw) > 64<<10 {
		return "", errLayout
	}
	env, err := os.ReadFile(proc + "/environ")
	defer clear(env)
	if err != nil || len(env) > 4<<20 {
		return "", errLayout
	}
	sockets, ok := meter.ProcessSockets(pid)
	if !ok || !sockets[8687].TCP {
		return "", errIdentity
	}
	return invocation(dir, raw, env)
}

func program(path string) (Image, error) {
	if !trustedFile(path, true) {
		return Image{}, errUnsafe
	}
	raw, err := regular(path, maxProgram)
	if err != nil {
		return Image{}, errLayout
	}
	inf, err := buildinfo.Read(bytes.NewReader(raw))
	if err != nil || inf.Path != "realmctl/cmd/realmctl" || inf.Main.Path != "realmctl" {
		return Image{}, errIdentity
	}
	// Do not execute a discovered binary during inspection.
	return Image{Hash: Digest(raw)}, nil
}

func inspect(ctx context.Context, rollback bool) (inspection, error) {
	var result inspection
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		return result, errService
	}
	reg, known, err := registered()
	if err != nil {
		return result, err
	}
	props, unit, err := fields(ctx)
	if err != nil {
		return result, err
	}
	s := Site{Dir: props["WorkingDirectory"], Unit: Digest(unit), Node: NodeID(), Registered: known}
	if !safeDirectory(s.Dir) || !trustedDirectory(s.Dir) || s.Dir == SiteBase {
		return result, errUnsafe
	}
	if !absent(filepath.Join(s.Dir, ".ssh-managed")) {
		return result, errors.New("该服务已由 SSH 安装器托管，请直接选择升级或回滚")
	}
	if s.Node == "" {
		return result, errIdentity
	}
	// A stopped service is only eligible for restoring a previously pinned
	// program. Never discover a new instance from an inactive unit.
	if !rollback || !known {
		pid, e := strconv.Atoi(props["MainPID"])
		if e != nil || pid <= 1 || props["ActiveState"] != "active" {
			return result, errService
		}
		s.PID = pid
		if s.Data, err = runningData(s.Dir, pid); err != nil {
			return result, err
		}
	} else {
		s.Data = reg.Site.Data
	}
	if s.Data == SiteBase || s.Data == filepath.Join(s.Dir, privateDir) || !trustedDirectory(s.Data) || !trustedFile(filepath.Join(s.Data, "state.json"), false) {
		return result, errUnsafe
	}
	identityPath := filepath.Join(s.Data, "peer-identity.pem")
	if !absent(identityPath) {
		s.Peer = ServerID(s.Data)
		if !ValidHash(s.Peer) || !trustedFile(identityPath, false) {
			return result, errIdentity
		}
	}
	if known && !reg.Site.sameInstallation(s) {
		return result, errBinding
	}
	t := transaction{root: s.Dir}
	if !absent(t.path(".")) && (!known || !privateRoot(t.path("."))) {
		return result, errHistory
	}
	active, err := program(t.program())
	if err != nil {
		return result, err
	}
	config, err := regular(filepath.Join(s.Data, "state.json"), stateLimit)
	var st model.State
	if err != nil || json.Unmarshal(config, &st) != nil || st.Settings.Token == "" {
		return result, errIdentity
	}
	s.Listen = st.Settings.PeerListen
	if s.Listen == "" {
		_, conflict := ops.PeerListen(st, "127.0.0.1:8688")
		s.PortConflict = conflict != nil
	}
	view := Inspection{Rules: len(st.Rules), ConfigBytes: uint64(len(config) + len(unit))}
	for _, slot := range []string{pending, previous} {
		b := t.backup(slot)
		if b.New.Hash == active.Hash && b.Matches(b.New) {
			view.Backup = b
			view.Interrupted = slot == pending
			break
		}
	}
	if rollback && known {
		if !view.Backup.Matches(view.Backup.New) || !matches(t.saved(view.Backup.Old), view.Backup.Old) {
			return result, errors.New("没有与当前程序匹配的回滚快照")
		}
		active.Version = view.Backup.New.Version
	} else {
		var o overview
		if localRead(ctx, "overview", st.Settings.Token, &o) != nil || !versionName.MatchString(o.Version) {
			return result, errIdentity
		}
		active.Version = o.Version
		if err = o.checkAt(active.Version, s.Data, st.Rules, true); err != nil {
			return result, err
		}
		if s.Listen != "" && s.Peer == "" {
			return result, errIdentity
		}
	}
	s.Stamp = Digest([]byte(ops.ConfigRevision(st) + "\x00" + active.Hash + "\x00" + s.Listen))
	if !s.Valid() || !active.Valid() {
		return result, errLayout
	}
	view.Site = s
	view.Active = active
	free, ok := storage.Free(s.Dir)
	if !ok {
		return result, errSpace
	}
	view.Free = free
	result.view, result.config, result.unit = view, config, unit
	return result, nil
}

// Only nonsecret identifiers and fixed diagnostics leave the target.
type Probe struct {
	Inspection
	Problem string `json:"problem,omitempty"`
}

func InspectService(rollback bool) Probe {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	r, err := inspect(ctx, rollback)
	if err != nil {
		return Probe{Problem: err.Error()}
	}
	return Probe{Inspection: r.view}
}

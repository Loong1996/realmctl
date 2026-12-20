package sshlink

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"realmctl/internal/store"
)

// Passing -J alone does not apply the target's command-line options to the
// front. A constant -F file applies our policy to both OpenSSH processes.
// User input is never part of this file or a shell/ProxyCommand string.
const jumpConfigName = "ssh_jump_v1.conf"
const jumpConfig = `Host *
    BatchMode yes
    StrictHostKeyChecking yes
    UpdateHostKeys no
    PasswordAuthentication no
    KbdInteractiveAuthentication no
    ForwardAgent no
    ClearAllForwardings yes
    PermitLocalCommand no
    ControlMaster no
    ControlPath none
    ForwardX11 no
    ConnectTimeout 8
    ServerAliveInterval 15
    ServerAliveCountMax 2
    LogLevel ERROR
    ProxyJump none
    Include ~/.ssh/config
Host *
    Include /etc/ssh/ssh_config
`
const jumpFile = "ssh_jumps.json"
const maxJumps = 512

var ErrChanged = errors.New("SSH 清单或跳板已变化，请重新读取")
var errRoute = errors.New("SSH 跳板配置异常，需核对本机数据文件")

type InventoryView struct {
	Profiles map[string]Profile `json:"profiles"`
	profiles map[string]sealedProfile
	Hosts    []string          `json:"hosts"`
	Jumps    map[string]string `json:"jumps"`
	Revision string            `json:"revision"`
}

func privateFile(dir, name string, max int64) ([]byte, error) {
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() < 1 || info.Size() > max {
		return nil, errRoute
	}
	b, err := os.ReadFile(path)
	if err != nil || int64(len(b)) != info.Size() {
		return nil, errRoute
	}
	return b, nil
}

func loadJumps(dir string) (map[string]string, error) {
	data, err := privateFile(dir, jumpFile, 512<<10)
	rows := map[string]string{}
	if err != nil || data != nil && (json.Unmarshal(data, &rows) != nil || rows == nil || len(rows) > maxJumps) {
		return nil, errRoute
	}
	for target, via := range rows {
		if _, e := arguments(target); e != nil {
			return nil, errRoute
		}
		if _, e := arguments(via); e != nil || strings.EqualFold(via, "none") || rows[via] != "" {
			return nil, errRoute
		}
	}
	return rows, nil
}

// A removed inventory item leaves a blocked binding. Do not downgrade an IX
// connection to a direct one when the intended jump host was deauthorized.
func Routes(dir string) (InventoryView, error) {
	var v InventoryView
	var err error
	if v.Hosts, err = legacyInventory(dir); err != nil {
		return v, err
	}
	if v.Jumps, err = loadJumps(dir); err != nil {
		return v, err
	}
	err = v.includeProfiles(dir)
	return v, err
}
func (v InventoryView) contains(target string) bool {
	_, ok := slices.BinarySearch(v.Hosts, target)
	return ok
}

func SetJump(dir, target, via, revision string) error {
	lock, err := inventoryLock(dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	v, err := Routes(dir)
	if err != nil {
		return err
	}
	if v.Revision != revision {
		return ErrChanged
	}
	if via == "" && v.Jumps[target] == "" {
		return errors.New("未登记该跳板关系")
	}
	if via != "" && !v.contains(target) {
		return errors.New("目标与跳板须为已登记的主机")
	}
	if err = v.checkVia(target, via, v.profiles[target].native()); err != nil {
		return err
	}
	if row, ok := v.profiles[target]; ok {
		row.Via = via
		v.profiles[target] = row
		if via != "" && !row.native() {
			if err = ensureJumpConfig(dir); err != nil {
				return err
			}
		}
		return saveProfiles(dir, v.profiles)
	}
	for name := range v.profiles {
		delete(v.Jumps, name)
	}
	if via == "" {
		delete(v.Jumps, target)
	} else {
		v.Jumps[target] = via
		if len(v.Jumps) > maxJumps {
			return errors.New("跳板关系不能超过 512 条")
		}
		if err = ensureJumpConfig(dir); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(v.Jumps)
	if err != nil || store.WritePrivate(filepath.Join(dir, jumpFile), raw) != nil {
		return errRoute
	}
	return nil
}

func ensureJumpConfig(dir string) error {
	config, err := privateFile(dir, jumpConfigName, 8192)
	if err != nil || config != nil && string(config) != jumpConfig {
		return errRoute
	}
	if config == nil {
		if err = store.WritePrivate(filepath.Join(dir, jumpConfigName), []byte(jumpConfig)); err != nil {
			return errRoute
		}
	}
	return nil
}

// Route validates both ends on every use, including pooled management reads.
func Route(dir, target string) (string, error) {
	v, err := Routes(dir)
	if err != nil {
		return "", err
	}
	return v.route(dir, target)
}

func (v InventoryView) route(dir, target string) (string, error) {
	if !v.contains(target) {
		return "", errors.New("该 SSH 主机未在本机授权清单中，请在管理端执行 realmctl ssh allow")
	}
	via := v.Jumps[target]
	if via != "" {
		if !v.contains(via) {
			return "", errors.New("跳板已从 SSH 清单移除，已阻止直接连接")
		}
		if v.profiles[target].native() {
			return via, nil
		}
		if v.profiles[via].native() {
			return "", errRoute
		}
		raw, err := privateFile(dir, jumpConfigName, 8192)
		if err != nil || string(raw) != jumpConfig {
			return "", errRoute
		}
	}
	return via, nil
}

// PinRoute checks any revision inherited from a deployment before choosing
// a pooled connection. A new connection also checks this snapshot at dial time.
// Changing a stored credential invalidates the pool key for that route.
func PinRoute(ctx context.Context, dir, target string) (context.Context, string, error) {
	v, err := Routes(dir)
	if err != nil {
		return ctx, "", err
	}
	if err = checkRevision(ctx, v); err != nil {
		return ctx, "", err
	}
	via, err := v.route(dir, target)
	if err != nil {
		return ctx, "", err
	}
	if _, ok := v.profiles[target]; ok || v.profiles[via].Name != "" {
		via += "#" + v.Revision
	}
	return PinInventory(ctx, v.Revision), via, nil
}

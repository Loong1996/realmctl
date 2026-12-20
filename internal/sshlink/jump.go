package sshlink

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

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
var routeWrite sync.Mutex

type InventoryView struct {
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
	if v.Hosts, err = Inventory(dir); err != nil {
		return v, err
	}
	if v.Jumps, err = loadJumps(dir); err != nil {
		return v, err
	}
	raw, _ := json.Marshal(v)
	sum := sha256.Sum256(raw)
	v.Revision = hex.EncodeToString(sum[:])
	return v, nil
}
func (v InventoryView) contains(target string) bool {
	_, ok := slices.BinarySearch(v.Hosts, target)
	return ok
}

func SetJump(dir, target, via, revision string) error {
	routeWrite.Lock()
	defer routeWrite.Unlock()
	v, err := Routes(dir)
	if err != nil {
		return err
	}
	if v.Revision != revision {
		return ErrChanged
	}
	if via == "" {
		if v.Jumps[target] == "" {
			return errors.New("未登记该跳板关系")
		}
		delete(v.Jumps, target)
	} else {
		if !v.contains(target) || !v.contains(via) || target == via || strings.EqualFold(via, "none") {
			return errors.New("目标与跳板须为清单内两台不同的授权主机")
		}
		if v.Jumps[via] != "" {
			return errors.New("这里只支持经单台前置机跳转")
		}
		for _, parent := range v.Jumps {
			if parent == target {
				return errors.New("请先解除使用该跳板的其他关系")
			}
		}
		v.Jumps[target] = via
		if len(v.Jumps) > maxJumps {
			return errors.New("跳板关系不能超过 512 条")
		}
		config, err := privateFile(dir, jumpConfigName, 8192)
		if err != nil || config != nil && string(config) != jumpConfig {
			return errRoute
		}
		if config == nil {
			if err = store.WritePrivate(filepath.Join(dir, jumpConfigName), []byte(jumpConfig)); err != nil {
				return errRoute
			}
		}
	}
	raw, err := json.Marshal(v.Jumps)
	if err != nil || store.WritePrivate(filepath.Join(dir, jumpFile), raw) != nil {
		return errRoute
	}
	return nil
}

// Route validates both ends on every use, including pooled management reads.
func Route(dir, target string) (string, error) {
	v, err := Routes(dir)
	if err != nil {
		return "", err
	}
	if !v.contains(target) {
		return "", errors.New("该 SSH 主机未在本机授权清单中，请在管理端执行 realmctl ssh allow")
	}
	via := v.Jumps[target]
	if via != "" {
		if !v.contains(via) {
			return "", errors.New("跳板已从 SSH 清单移除，已阻止直接连接")
		}
		raw, err := privateFile(dir, jumpConfigName, 8192)
		if err != nil || string(raw) != jumpConfig {
			return "", errRoute
		}
	}
	return via, nil
}

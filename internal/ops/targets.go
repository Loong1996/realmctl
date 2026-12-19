package ops

import (
	"errors"
	"fmt"
	"net"
	"strings"

	"realmctl/internal/model"
)

type TargetInfo struct {
	Host string `json:"host"`
	model.Target
	Revision string `json:"revision"`
}

type TargetIn struct {
	Host string `json:"host"`
	model.Target
	Ports     []PortIn `json:"ports"`
	RemoveIDs []string `json:"remove_ids"`
}

type PortIn struct {
	ID string `json:"id,omitempty"`
	RuleIn
}

// Exactly one action is selected by the HTTP method. An empty Host creates
// a new group. Other actions require the revision of the group as displayed.
type TargetChange struct {
	Host, Revision string
	Save           *TargetIn
	Enabled        *bool
	Delete         bool
}

type TargetResult struct {
	Host    string `json:"host"`
	Count   int    `json:"count"`
	Removed int    `json:"removed"`
}

var ErrStaleTarget = errors.New("这台机器的配置已变更，请刷新后重新核对端口。")

// The revision is scoped to a single machine. DNS refreshes, event log
// entries and unrelated edits won't invalidate a form that is still open.
func revision(profile model.Target, rules []model.Rule) string {
	return digest(struct {
		Profile model.Target
		Rules   []model.Rule
	}{profile, rules})
}

// Targets derives groups from existing rules, including disabled ports. Older
// state files and rules created by the CLI require no migration.
func Targets(st model.State) []TargetInfo {
	byHost := make(map[string][]model.Rule)
	out := make([]TargetInfo, 0)
	for _, rule := range st.Rules {
		host := rule.RemoteHost
		if _, ok := byHost[host]; !ok {
			out = append(out, TargetInfo{Host: host, Target: st.Targets[host]})
		}
		byHost[host] = append(byHost[host], rule)
	}
	for i := range out {
		out[i].Revision = revision(out[i].Target, byHost[out[i].Host])
	}
	return out
}

func forgetUnusedTarget(st *model.State, host string) {
	for _, rule := range st.Rules {
		if rule.RemoteHost == host {
			return
		}
	}
	delete(st.Targets, host)
}

func cleanTarget(in TargetIn) (string, model.Target, error) {
	var target model.Target
	host, err := cleanHost(in.Host)
	if err != nil {
		return "", target, fmt.Errorf("目标主机：%w", err)
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsUnspecified() || ip.IsMulticast()) {
		return "", target, fmt.Errorf("请填写目标机器的具体 IP 地址")
	}
	target.Name = strings.TrimSpace(in.Name)
	if err := cleanText(target.Name, 64); err != nil {
		return "", target, fmt.Errorf("机器名称：%w", err)
	}
	return host, target, nil
}

func ChangeTarget(st *model.State, change TargetChange) (TargetResult, error) {
	var group []model.Rule
	for _, rule := range st.Rules {
		if rule.RemoteHost == change.Host {
			group = append(group, rule)
		}
	}
	if change.Host != "" && (len(group) == 0 || change.Revision != revision(st.Targets[change.Host], group)) {
		return TargetResult{}, ErrStaleTarget
	}
	if change.Save != nil && change.Enabled == nil && !change.Delete {
		return saveTarget(st, change.Host, group, *change.Save)
	}
	if change.Host == "" || change.Save != nil || (change.Delete && change.Enabled != nil) || (!change.Delete && change.Enabled == nil) {
		return TargetResult{}, fmt.Errorf("请指定要保存、启停或删除的目标机器")
	}

	// Existing disabled rules may conflict with a panel port configured later.
	// Revalidate all of them before enabling any of them.
	next := make([]model.Rule, 0, len(st.Rules))
	for _, rule := range st.Rules {
		if rule.RemoteHost == change.Host {
			if change.Delete {
				continue
			}
			if *change.Enabled {
				if why, reserved := reservedPort(st, rule.ListenPort); reserved {
					return TargetResult{}, fmt.Errorf("监听端口 %d 是%s，不能启用整组", rule.ListenPort, why)
				}
			}
			rule.Enabled = *change.Enabled
		}
		next = append(next, rule)
	}
	st.Rules = next
	result := TargetResult{Host: change.Host, Count: len(group)}
	action := "停用"
	if change.Delete {
		delete(st.Targets, change.Host)
		result.Removed = len(group)
		action = "删除"
	} else if *change.Enabled {
		action = "启用"
	}
	model.AddEvent(st, "info", fmt.Sprintf("已%s目标 %s 的 %d 条转发", action, change.Host, len(group)))
	return result, nil
}

func saveTarget(st *model.State, previous string, group []model.Rule, in TargetIn) (TargetResult, error) {
	host, profile, err := cleanTarget(in)
	if err != nil {
		return TargetResult{}, err
	}
	// A port edit may retain a legacy address, never change a server setting.
	// Old panels also send entry_host when it was shown but left untouched.
	profile.EntryHost = st.Targets[previous].EntryHost
	if in.EntryHost != "" && in.EntryHost != profile.EntryHost && in.EntryHost != st.Settings.EntryHost {
		return TargetResult{}, fmt.Errorf("对外访问地址已移至服务器设置，请刷新面板后重试")
	}
	if len(in.Ports) == 0 {
		return TargetResult{}, fmt.Errorf("至少保留一组端口映射。移除整台机器请使用删除操作。")
	}
	// Reserve other machines' ports. Ports on this machine can be swapped in
	// one edit without an intermediate conflicting configuration.
	occupied := make(map[int]string)
	ids := make(map[string]bool)
	for _, item := range st.Allows {
		ids[item.ID] = true
	}
	for _, rule := range st.Rules {
		ids[rule.ID] = true
		if rule.RemoteHost == previous {
			continue
		}
		if rule.RemoteHost == host {
			return TargetResult{}, fmt.Errorf("目标 %s 已存在，请在这台机器上添加端口", host)
		}
		occupied[rule.ListenPort] = rule.RemoteHost
	}
	old := make(map[string]model.Rule, len(group))
	for _, rule := range group {
		old[rule.ID] = rule
	}
	for _, id := range in.RemoveIDs {
		if _, ok := old[id]; !ok {
			return TargetResult{}, fmt.Errorf("要移除的端口不属于此机器或重复选择")
		}
		delete(old, id)
	}

	updated := make(map[string]model.Rule, len(old))
	var added []model.Rule
	settings := model.State{Settings: st.Settings, Allows: st.Allows}
	created := model.Stamp(now())
	for i, row := range in.Ports {
		r := row.RuleIn
		if r.RemoteHost != "" && r.RemoteHost != host {
			return TargetResult{}, fmt.Errorf("第 %d 行的目标主机与机器配置不同", i+1)
		}
		r.RemoteHost = host
		if prev, ok := old[row.ID]; ok {
			inheritPreviousPolicy(&r, prev)
		}
		rule, err := normalizeRule(&settings, r, "")
		if err != nil {
			return TargetResult{}, fmt.Errorf("第 %d 行：%w", i+1, err)
		}
		if owner, used := occupied[rule.ListenPort]; used {
			return TargetResult{}, fmt.Errorf("第 %d 行：监听端口 %d 已被 %s 使用", i+1, rule.ListenPort, owner)
		}
		occupied[rule.ListenPort] = fmt.Sprintf("第 %d 行", i+1)
		if row.ID != "" {
			prev, ok := old[row.ID]
			if !ok {
				return TargetResult{}, fmt.Errorf("第 %d 行：规则不属于此机器或 ID 重复", i+1)
			}
			rule.ID, rule.Created = prev.ID, prev.Created
			updated[rule.ID] = rule
			delete(old, row.ID)
			continue
		}
		for rule.ID == "" || ids[rule.ID] {
			rule.ID = model.NewID()
		}
		ids[rule.ID] = true
		rule.Created = created
		added = append(added, rule)
	}
	if len(old) > 0 {
		return TargetResult{}, fmt.Errorf("有端口未包含在请求中。请明确选择要移除的端口。")
	}

	// No mutations until the complete set has passed validation. Preserve the
	// original ordering to avoid restarting realm for display-only changes.
	next := make([]model.Rule, 0, len(st.Rules)+len(added))
	for _, rule := range st.Rules {
		if rule.RemoteHost != previous {
			next = append(next, rule)
		} else if replacement, ok := updated[rule.ID]; ok {
			next = append(next, replacement)
		}
	}
	st.Rules = append(next, added...)
	delete(st.Targets, previous)
	if profile != (model.Target{}) {
		if st.Targets == nil {
			st.Targets = make(map[string]model.Target)
		}
		st.Targets[host] = profile
	}
	model.AddEvent(st, "info", fmt.Sprintf("已保存目标 %s 的 %d 条转发，新增 %d 条，移除 %d 条", host, len(in.Ports), len(added), len(in.RemoveIDs)))
	return TargetResult{Host: host, Count: len(in.Ports), Removed: len(in.RemoveIDs)}, nil
}

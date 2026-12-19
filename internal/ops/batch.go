package ops

import (
	"errors"
	"fmt"
	"net"
	"regexp"
	"strings"

	"realmctl/internal/model"
)

// A transfer carries only the selected rule definitions and their source
// entries. It never delegates trust to the sending server.
type Batch struct {
	Action    string        `json:"action"`
	IDs       []string      `json:"ids,omitempty"`
	Host      string        `json:"host,omitempty"`
	Policy    string        `json:"policy,omitempty"`
	SourceIDs []string      `json:"source_ids,omitempty"`
	Document  *model.Config `json:"document,omitempty"`
	HistoryID string        `json:"history_id,omitempty"`
	Preview   bool          `json:"preview"`
}

var idPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
var actions = map[string]string{"enable": "批量启用", "disable": "批量停用", "delete": "批量删除", "retarget": "修改目标主机", "policy": "设置来源策略", "copy": "接收转发规则", "import": "导入配置", "restore": "恢复版本"}

func (b Batch) Label() string { return actions[b.Action] }

func ruleInput(r model.Rule) RuleIn {
	return RuleIn{Name: r.Name, ListenAddr: r.ListenAddr, ListenPort: r.ListenPort, RemoteHost: r.RemoteHost, RemotePort: r.RemotePort, TCP: &r.TCP, UDP: &r.UDP, Enabled: &r.Enabled, Remark: r.Remark, Policy: r.Policy, SourceIDs: r.SourceIDs}
}

func allowInput(a model.Allow) AllowIn {
	return AllowIn{Kind: a.Kind, Value: a.Value, Remark: a.Remark, Enabled: &a.Enabled, Scoped: &a.Scoped}
}

// Validate portable documents against the receiving machine's reserved
// ports and settings. Rebuild rules via the ordinary validation code. Never
// trust resolver results, secrets, service paths or a serialized state.
func restore(st *model.State, doc *model.Config) error {
	if doc == nil || doc.Format != model.ConfigFormat || doc.Rules == nil || doc.Allows == nil {
		return errors.New("请选择完整的 realmctl 配置备份")
	}
	s := doc.Settings
	if len(s.Nameservers) == 0 {
		return errors.New("配置缺少 DNS 服务器")
	}
	st.Rules = []model.Rule{}
	st.Allows = []model.Allow{}
	st.Targets = nil
	_, err := UpdateSettings(st, SettingsIn{EntryHost: &s.EntryHost, Nameservers: s.Nameservers, LogLevel: &s.LogLevel, DNSIntervalSec: &s.DNSIntervalSec, TCPTimeout: &s.TCPTimeout, UDPTimeout: &s.UDPTimeout})
	if err != nil {
		return err
	}
	ids := map[string]bool{}
	check := func(id, created string) bool {
		if ids[id] || !idPattern.MatchString(id) || cleanText(created, 64) != nil {
			return false
		}
		ids[id] = true
		return true
	}
	for _, a := range doc.Allows {
		if !check(a.ID, a.Created) {
			return errors.New("备份中的来源 ID 或时间无效")
		}
		clean, err := normalizeAllow(st, allowInput(a), "")
		if err != nil {
			return err
		}
		clean.ID, clean.Created = a.ID, a.Created
		clean.Resolved = []string{}
		st.Allows = append(st.Allows, clean)
	}
	involved := map[string]bool{}
	for _, r := range doc.Rules {
		if !check(r.ID, r.Created) {
			return errors.New("备份中的规则 ID 或时间无效")
		}
		clean, err := normalizeRule(st, ruleInput(r), "")
		if err != nil {
			return err
		}
		clean.ID, clean.Created = r.ID, r.Created
		st.Rules = append(st.Rules, clean)
		involved[clean.RemoteHost] = true
	}
	for h, t := range doc.Targets {
		host, profile, err := cleanTarget(TargetIn{Host: h, Target: t})
		if err != nil || !involved[host] || host != h {
			return errors.New("目标机器资料与备份中的规则不匹配")
		}
		if s.EntryHost == "" {
			profile.EntryHost, err = cleanEntryHost(t.EntryHost)
			if err != nil {
				return err
			}
		}
		if profile != (model.Target{}) {
			if st.Targets == nil {
				st.Targets = map[string]model.Target{}
			}
			st.Targets[host] = profile
		}
	}
	return nil
}

func selection(ids []string) (map[string]bool, error) {
	if len(ids) == 0 {
		return nil, errors.New("请至少选择一条规则")
	}
	out := map[string]bool{}
	for _, id := range ids {
		if !idPattern.MatchString(id) || out[id] {
			return nil, errors.New("规则 ID 无效或重复")
		}
		out[id] = true
	}
	return out, nil
}

func merge(st *model.State, b Batch, selected map[string]bool) error {
	if b.Document == nil || b.Document.Format != model.ConfigFormat {
		return errors.New("缺少有效的来源配置")
	}
	if st.Settings.Firewall == "off" {
		return errors.New("接收端未管理防火墙，无法保证原来源范围。请先在接收端开启防火墙管理")
	}
	original := b.Document
	sources := map[string]model.Allow{}
	for _, a := range original.Allows {
		if !idPattern.MatchString(a.ID) || sources[a.ID].ID != "" {
			return errors.New("来源标识重复或无效")
		}
		sources[a.ID] = a
	}
	// Map by type and normalized value. New sources remain private, so
	// importing one port cannot open unrelated inherited ports.
	refs := map[string]string{}
	resolve := func(id string) (string, error) {
		if v := refs[id]; v != "" {
			return v, nil
		}
		a, ok := sources[id]
		if !ok {
			return "", errors.New("复制的规则引用了未知来源")
		}
		a.Scoped = true
		v, err := normalizeAllow(&model.State{}, allowInput(a), "")
		if err != nil {
			return "", err
		}
		for _, item := range st.Allows {
			if item.Kind != v.Kind || item.Value != v.Value {
				continue
			}
			if item.Enabled != v.Enabled {
				return "", fmt.Errorf("来源 %s 在两台服务器的启用状态不同，请先核对", v.Value)
			}
			refs[id] = item.ID
			return item.ID, nil
		}
		created, err := AddAllow(st, allowInput(v))
		if err != nil {
			return "", err
		}
		refs[id] = created.ID
		return created.ID, nil
	}
	for _, r := range original.Rules {
		if !selected[r.ID] {
			continue
		}
		delete(selected, r.ID)
		incoming := ruleInput(r)
		ids := r.SourceIDs
		if r.Policy == "" || r.Policy == "inherit" {
			ids = nil
			for _, a := range original.Allows {
				if !a.Scoped {
					ids = append(ids, a.ID)
				}
			}
		} else if r.Policy != "selected" {
			return errors.New("复制的来源策略无效")
		}
		incoming.Policy = "selected"
		incoming.SourceIDs = nil
		for _, id := range ids {
			mapped, err := resolve(id)
			if err != nil {
				return err
			}
			incoming.SourceIDs = append(incoming.SourceIDs, mapped)
		}
		added, err := AddRule(st, incoming)
		if err != nil {
			return err
		}
		if alias := strings.TrimSpace(original.Targets[r.RemoteHost].Name); alias != "" && st.Targets[added.RemoteHost].Name == "" {
			if err = cleanText(alias, 64); err != nil {
				return err
			}
			if st.Targets == nil {
				st.Targets = map[string]model.Target{}
			}
			profile := st.Targets[added.RemoteHost]
			profile.Name = alias
			st.Targets[added.RemoteHost] = profile
		}
	}
	if len(selected) != 0 {
		return errors.New("部分选中的规则不存在")
	}
	return nil
}

func apply(st *model.State, b Batch) error {
	if b.Label() == "" {
		return errors.New("未知批量操作")
	}
	if b.Action == "import" || b.Action == "restore" {
		return restore(st, b.Document)
	}
	selected, err := selection(b.IDs)
	if err != nil {
		return err
	}
	if b.Action == "copy" {
		return merge(st, b, selected)
	}
	if b.Action == "policy" && b.Policy != "inherit" && b.Policy != "selected" {
		return errors.New("请选择来源策略")
	}
	host := ""
	if b.Action == "retarget" {
		host, err = cleanHost(b.Host)
		if err != nil {
			return err
		}
		if ip := net.ParseIP(host); ip != nil && (ip.IsMulticast() || ip.IsUnspecified()) {
			return errors.New("请填写可连接的具体目标地址")
		}
	}
	keep := make([]model.Rule, 0, len(st.Rules))
	old := map[string]bool{}
	for _, r := range st.Rules {
		if selected[r.ID] {
			delete(selected, r.ID)
			switch b.Action {
			case "delete":
				old[r.RemoteHost] = true
				continue
			case "enable", "disable":
				r.Enabled = b.Action == "enable"
				if why, reserved := reservedPort(st, r.ListenPort); r.Enabled && reserved {
					return fmt.Errorf("%d 为%s", r.ListenPort, why)
				}
			case "retarget":
				old[r.RemoteHost] = true
				r.RemoteHost = host
			case "policy":
				r.Policy, r.SourceIDs, err = normalizePolicy(st, b.Policy, b.SourceIDs)
				if err != nil {
					return err
				}
			}
		}
		keep = append(keep, r)
	}
	if len(selected) > 0 {
		return ErrConflict
	}
	st.Rules = keep
	for h := range old {
		forgetUnusedTarget(st, h)
	}
	return nil
}

// Preview and commit run the same atomic, revision-checked validation.
func Prepare(st model.State, b Batch, revision string) (model.State, []model.Difference, error) {
	if revision == "" || ConfigRevision(st) != revision {
		return st, nil, ErrConflict
	}
	next := model.Clone(st)
	if err := apply(&next, b); err != nil {
		return st, nil, err
	}
	model.Normalize(&next)
	return next, model.Compare(model.Export(st), model.Export(next)), nil
}

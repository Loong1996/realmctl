package ops

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"

	"realmctl/internal/model"
)

var ErrConflict = errors.New("另一位管理者已修改这项配置。请刷新后核对，已保存的更改未被覆盖。")

func digest(value any) string {
	data, _ := json.Marshal(value)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func RuleRevision(rule model.Rule) string { return digest(rule) }

func AllowRevision(item model.Allow) string {
	// Resolution is runtime state, not a configuration edit.
	item.Resolved, item.ResolvedAt, item.ResolveError = nil, "", ""
	return digest(item)
}

// LegacyEntryHosts supplies the address choices when a server previously
// had different addresses across groups. Do not depend on map or row order.
func LegacyEntryHosts(st model.State) []string {
	hosts := []string{}
	if st.Settings.EntryHost == "" {
		seen := make(map[string]bool)
		for _, item := range st.Targets {
			if item.EntryHost != "" && !seen[item.EntryHost] {
				hosts = append(hosts, item.EntryHost)
				seen[item.EntryHost] = true
			}
		}
		sort.Strings(hosts)
	}
	return hosts
}

func SettingsRevision(st model.State) string {
	settings := st.Settings
	settings.Token, settings.PeerListen = "", ""
	// Clearing legacy addresses changes this form even when the server's
	// own address is empty both before and after the change.
	if old := LegacyEntryHosts(st); len(old) != 0 {
		return digest(struct {
			model.Settings
			Previous []string
		}{settings, old})
	}
	return digest(settings)
}

// Empty revisions are supported for local CLI and older panels. Every check
// takes place inside Store.Update, so compare and write cannot race.
func CheckRule(st *model.State, id, expected string) error {
	if expected != "" {
		i := ruleIndex(st, id)
		if i < 0 || RuleRevision(st.Rules[i]) != expected {
			return ErrConflict
		}
	}
	return nil
}

func CheckAllow(st *model.State, id, expected string) error {
	if expected != "" {
		i := allowIndex(st, id)
		if i < 0 || AllowRevision(st.Allows[i]) != expected {
			return ErrConflict
		}
	}
	return nil
}

// ConfigRevision tracks editable settings only. State here is a private
// snapshot; copy the allows before dropping the resolver's dynamic fields.
func ConfigRevision(st model.State) string {
	st.Settings.Token, st.Settings.PeerListen = "", ""
	st.LocalName = ""
	st.Operators = nil
	st.APIReceipts = nil
	st.Traffic = nil
	st.History = nil
	st.Callbacks = nil
	st.Events, st.Servers, st.Controllers, st.LastResolve = nil, nil, nil, ""
	st.Allows = append([]model.Allow(nil), st.Allows...)
	for i := range st.Allows {
		st.Allows[i].Resolved = nil
		st.Allows[i].ResolvedAt = ""
		st.Allows[i].ResolveError = ""
	}
	return digest(st)
}

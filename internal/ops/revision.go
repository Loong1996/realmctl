package ops

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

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

func SettingsRevision(settings model.Settings) string {
	settings.Token, settings.PeerListen = "", ""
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
	st.Events, st.Servers, st.Controllers, st.LastResolve = nil, nil, nil, ""
	st.Allows = append([]model.Allow(nil), st.Allows...)
	for i := range st.Allows {
		st.Allows[i].Resolved = nil
		st.Allows[i].ResolvedAt = ""
		st.Allows[i].ResolveError = ""
	}
	return digest(st)
}

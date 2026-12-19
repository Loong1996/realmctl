package ops

import (
	"fmt"
	"realmctl/internal/model"
	"sort"
)

// Only an explicit "inherit" can remove a selection. Older panels and
// enable/disable actions must not broaden a rule by omitting the policy.
func inheritPreviousPolicy(in *RuleIn, old model.Rule) {
	if in.Policy == "" && len(in.SourceIDs) == 0 {
		in.Policy, in.SourceIDs = old.Policy, old.SourceIDs
	}
}
func normalizePolicy(st *model.State, policy string, ids []string) (string, []string, error) {
	switch policy {
	case "", "inherit":
		if len(ids) > 0 {
			return "", nil, fmt.Errorf("继承全局白名单时不能指定来源")
		}
		return "", nil, nil
	case "selected":
		valid := map[string]bool{}
		for _, a := range st.Allows {
			if a.ID != "" {
				valid[a.ID] = true
			}
		}
		out := make([]string, 0, len(ids))
		for _, id := range ids {
			if !valid[id] {
				return "", nil, fmt.Errorf("指定的来源已被移除或重复，请刷新白名单")
			}
			delete(valid, id)
			out = append(out, id)
		}
		sort.Strings(out)
		if len(out) == 0 {
			out = nil
		}
		return policy, out, nil
	default:
		return "", nil, fmt.Errorf("白名单策略无效")
	}
}

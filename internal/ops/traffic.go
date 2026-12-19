package ops

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"

	"realmctl/internal/model"
)

var ifName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,14}$`)

func TrafficRevision(st model.State) string {
	return digest(struct {
		Policy  model.TrafficPolicy
		Enabled bool
		Rules   string
	}{st.TrafficConfig(), st.Settings.Metering, ConfigRevision(st)})
}

func ValidMetering(p model.TrafficPolicy, on bool) error {
	if !on {
		for _, q := range p.Quotas {
			if q.Side != "host" {
				return errors.New("存在转发配额，请先移除对应配额或保持端口计量开启")
			}
		}
	}
	return nil
}

// Validate both API and CLI changes inside the same state transaction.
func SetTraffic(st *model.State, p model.TrafficPolicy, on bool, rev string) error {
	if rev == "" || TrafficRevision(*st) != rev {
		return ErrConflict
	}
	if p.Backend == "" {
		p.Backend = "auto"
	}
	if p.Backend != "auto" && p.Backend != "nft" && p.Backend != "iptables" {
		return errors.New("计量后端应为 auto、nft 或 iptables")
	}
	if len(p.Interfaces) > 128 || len(p.Quotas) > 512 {
		return errors.New("已超过网卡或配额数量上限")
	}
	if len(p.Interfaces) > 0 && p.ExcludeVirtual {
		return errors.New("指定网卡和自动排除虚拟网卡只能选择一种")
	}
	sort.Strings(p.Interfaces)
	for i, name := range p.Interfaces {
		if !ifName.MatchString(name) || name == "lo" || i > 0 && name == p.Interfaces[i-1] {
			return errors.New("网卡名称无效、重复或为回环接口")
		}
	}
	seen := map[string]bool{}
	for i := range p.Quotas {
		q := &p.Quotas[i]
		if q.Bytes < 1 || q.Bytes > 9007199254740991 || q.ResetDay < 1 || q.ResetDay > 31 || q.Warn < 1 || q.Warn > 100 {
			return fmt.Errorf("第 %d 项配额的字节数、预警比例或重置日无效", i+1)
		}
		if q.Action != "warn" && q.Action != "pause" {
			return errors.New("请选择只告警或超额暂停")
		}
		if q.Direction != "both" && q.Direction != "rx" && q.Direction != "tx" {
			return errors.New("请选择统计方向")
		}
		if q.Side != "client" && q.Side != "upstream" && q.Side != "combined" && !(q.Side == "host" && q.Scope == "server") {
			return errors.New("无效的计量口径")
		}
		switch q.Scope {
		case "server":
			if q.Ref != "" {
				return errors.New("整机配额不需要目标或端口")
			}
		case "port":
			n, err := strconv.Atoi(q.Ref)
			if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != q.Ref {
				return errors.New("端口应为 1 到 65535 的整数")
			}
		case "target":
			host, err := cleanHost(q.Ref)
			if err != nil {
				return errors.New("配额目标主机格式不正确")
			}
			q.Ref = host
		default:
			return errors.New("配额范围应为服务器、目标主机或监听端口")
		}
		key := q.Key()
		if seen[key] {
			return errors.New("同一范围、计量口径和方向只能设置一条配额")
		}
		seen[key] = true
	}
	if err := ValidMetering(p, on); err != nil {
		return err
	}
	st.Traffic = &p
	st.Settings.Metering = on
	return nil
}

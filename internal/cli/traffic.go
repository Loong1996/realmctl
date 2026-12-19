package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"realmctl/internal/meter"
	"realmctl/internal/model"
	"realmctl/internal/ops"
)

const trafficUsage = `realmctl traffic [on|off]
  realmctl traffic settings [--backend auto|nft|iptables] [--interfaces all|physical|eth0,eth1]
  realmctl traffic report [--scope server|target|port|rule] [--ref 主机、端口或规则ID] [--side host|client|upstream|combined]
  realmctl traffic quota list
  realmctl traffic quota set --scope server|target|port [--ref 主机或端口] --limit 100GiB [--side host|client|upstream|combined] [--direction both|rx|tx] [--day 1] [--warn 80] [--action warn|pause]
  realmctl traffic quota remove --scope server|target|port [--ref 主机或端口] [--side 口径] [--direction 方向]`

var amountPattern = regexp.MustCompile(`^([0-9]{1,16}(?:\.[0-9]{1,12})?)\s*(B|[KMGT]I?B)?$`)

func quotaBytes(input string) (uint64, error) {
	invalid := errors.New("流量上限应为正整数字节或带单位的大小，例如 500MB、1.5GiB、2TiB")
	m := amountPattern.FindStringSubmatch(strings.ToUpper(strings.TrimSpace(input)))
	if m == nil {
		return 0, invalid
	}
	n, ok := new(big.Rat).SetString(m[1])
	if !ok {
		return 0, invalid
	}
	multiplier := int64(1000)
	if strings.Contains(m[2], "I") {
		multiplier = 1024
	}
	if len(m[2]) > 1 {
		for i := 0; i <= strings.IndexByte("KMGT", m[2][0]); i++ {
			n.Mul(n, big.NewRat(multiplier, 1))
		}
	}
	if n.Sign() <= 0 || !n.IsInt() || n.Num().BitLen() > 53 {
		return 0, invalid
	}
	return n.Num().Uint64(), nil
}

func scopeFlags(fs *flag.FlagSet, q *model.Quota) {
	fs.StringVar(&q.Scope, "scope", "server", "统计对象")
	fs.StringVar(&q.Ref, "ref", "", "主机、端口或规则 ID")
	fs.StringVar(&q.Side, "side", "", "计量口径")
}
func normalizeScope(q *model.Quota) error {
	if q.Scope == "target" {
		q.Ref = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(q.Ref), "."))
		if ip := net.ParseIP(strings.Trim(q.Ref, "[]")); ip != nil {
			q.Ref = ip.String()
		}
	}
	if q.Side == "" {
		q.Side = "client"
		if q.Scope == "server" {
			q.Side = "host"
		}
	}
	if (q.Scope == "server") != (q.Ref == "") || strings.ContainsAny(q.Ref, "/?#%\\") || q.Ref == "." || q.Ref == ".." {
		return errors.New("整机不需要 --ref，其他范围请填写 --ref")
	}
	return nil
}

func editTraffic(args []string, p *model.TrafficPolicy) error {
	fs := flag.NewFlagSet("traffic", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if args[0] == "settings" {
		names := fs.String("interfaces", "", "网卡")
		fs.StringVar(&p.Backend, "backend", p.Backend, "计量后端")
		if fs.Parse(args[1:]) != nil || fs.NArg() != 0 || fs.NFlag() == 0 {
			return errors.New(trafficUsage)
		}
		if *names != "" {
			p.Interfaces = nil
			p.ExcludeVirtual = *names == "physical"
			if *names != "all" && !p.ExcludeVirtual {
				p.Interfaces = strings.Split(*names, ",")
			}
		}
		return nil
	}
	if args[0] != "quota" || len(args) < 2 || (args[1] != "set" && args[1] != "remove") {
		return errors.New(trafficUsage)
	}
	var q model.Quota
	var limit string
	scopeFlags(fs, &q)
	fs.StringVar(&q.Direction, "direction", "both", "方向")
	if args[1] == "set" {
		fs.StringVar(&limit, "limit", "", "流量上限")
		fs.IntVar(&q.ResetDay, "day", 1, "重置日")
		fs.IntVar(&q.Warn, "warn", 80, "预警百分比")
		fs.StringVar(&q.Action, "action", "warn", "超额处理")
	}
	if fs.Parse(args[2:]) != nil || fs.NArg() != 0 || normalizeScope(&q) != nil {
		return errors.New(trafficUsage)
	}
	index := slices.IndexFunc(p.Quotas, func(v model.Quota) bool { return v.Key() == q.Key() })
	if args[1] == "remove" {
		if index < 0 {
			return errors.New("没有与范围、口径和方向匹配的配额")
		}
		p.Quotas = slices.Delete(p.Quotas, index, index+1)
		return nil
	}
	n, err := quotaBytes(limit)
	if err != nil {
		return err
	}
	q.Bytes = n
	if index >= 0 {
		p.Quotas[index] = q
	} else {
		p.Quotas = append(p.Quotas, q)
	}
	return nil
}

func (a *app) traffic(args []string) error {
	switch {
	case len(args) == 0:
		var live meter.Report
		if err := a.call("GET", "/api/metrics", nil, &live); err != nil {
			return err
		}
		return printJSON(live)
	case len(args) == 1 && (args[0] == "help" || args[0] == "--help" || args[0] == "-h"):
		fmt.Println(trafficUsage)
		return nil
	case len(args) == 1 && (args[0] == "on" || args[0] == "off"):
		on := args[0] == "on"
		if err := a.saveSettings(ops.SettingsIn{Metering: &on}); err != nil {
			return err
		}
		if a.json {
			return printJSON(map[string]bool{"metering": on})
		}
		fmt.Println("端口流量计量已设置为", args[0])
		return nil
	case args[0] == "report":
		var q model.Quota
		fs := flag.NewFlagSet("report", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		scopeFlags(fs, &q)
		if fs.Parse(args[1:]) != nil || fs.NArg() != 0 || normalizeScope(&q) != nil || !slices.Contains([]string{"server", "port", "target", "rule"}, q.Scope) || !slices.Contains([]string{"host", "client", "upstream", "combined"}, q.Side) {
			return errors.New(trafficUsage)
		}
		if q.Scope == "server" {
			q.Ref = "all"
		}
		var series meter.Series
		path := "/api/usage/" + q.Scope + "/" + url.PathEscape(q.Ref) + "/" + q.Side
		if err := a.call("GET", path, nil, &series); err != nil {
			return err
		}
		return printJSON(series)
	case args[0] == "quota" && (len(args) == 1 || len(args) == 2 && args[1] == "list"):
		var live meter.Live
		if err := a.call("GET", "/api/metrics", nil, &live); err != nil {
			return err
		}
		if live.Quotas == nil {
			live.Quotas = []meter.Usage{}
		}
		return printJSON(live.Quotas)
	case len(args) == 1 && args[0] == "settings":
		var cfg struct {
			Metering   bool                `json:"metering"`
			Policy     model.TrafficPolicy `json:"policy"`
			Interfaces []meter.Interface   `json:"interfaces"`
		}
		if err := a.call("GET", "/api/traffic", nil, &cfg); err != nil {
			return err
		}
		return printJSON(cfg)
	}
	st, err := a.read()
	if err != nil {
		return err
	}
	rev := ops.TrafficRevision(st)
	cfg := st.TrafficConfig()
	if err = editTraffic(args, &cfg); err != nil {
		return err
	}
	on := st.Settings.Metering
	request := map[string]any{"metering": on, "policy": cfg, "revision": rev}
	err = a.mutateJSON("PUT", "/api/traffic", request, nil, func(now *model.State) error {
		return ops.SetTraffic(now, cfg, on, rev)
	})
	if err != nil {
		return err
	}
	if a.json {
		return printJSON(cfg)
	}
	fmt.Println("已保存流量设置")
	return nil
}

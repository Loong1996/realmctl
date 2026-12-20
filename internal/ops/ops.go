package ops

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"realmctl/internal/model"
)

type RuleIn struct {
	Policy     string   `json:"policy,omitempty"`
	SourceIDs  []string `json:"source_ids,omitempty"`
	Name       string   `json:"name"`
	Enabled    *bool    `json:"enabled"`
	ListenAddr string   `json:"listen_addr"`
	ListenPort int      `json:"listen_port"`
	RemoteHost string   `json:"remote_host"`
	RemotePort int      `json:"remote_port"`
	TCP        *bool    `json:"tcp"`
	UDP        *bool    `json:"udp"`
	Remark     string   `json:"remark"`
}

type AllowIn struct {
	Scoped  *bool  `json:"scoped,omitempty"`
	Kind    string `json:"kind"`
	Value   string `json:"value"`
	Enabled *bool  `json:"enabled"`
	Remark  string `json:"remark"`
}

type SettingsIn struct {
	ReloadMode     *string  `json:"reload_mode"`
	Monitor        *bool    `json:"monitor"`
	Metering       *bool    `json:"metering"`
	PanelHTTPS     *bool    `json:"panel_https"`
	EntryHost      *string  `json:"entry_host"`
	APIListen      *string  `json:"api_listen"`
	Token          *string  `json:"token"`
	RealmBin       *string  `json:"realm_bin"`
	LogLevel       *string  `json:"log_level"`
	DNSIntervalSec *int     `json:"dns_interval_sec"`
	Nameservers    []string `json:"nameservers"`
	Firewall       *string  `json:"firewall"`
	TCPTimeout     *int     `json:"tcp_timeout"`
	UDPTimeout     *int     `json:"udp_timeout"`
}

func AddRule(st *model.State, in RuleIn) (model.Rule, error) {
	rule, err := normalizeRule(st, in, "")
	if err != nil {
		return model.Rule{}, err
	}
	rule.ID = freeID(st)
	rule.Created = model.Stamp(now())
	st.Rules = append(st.Rules, rule)
	return rule, nil
}

func UpdateRule(st *model.State, id string, in RuleIn) (model.Rule, error) {
	idx := ruleIndex(st, id)
	if idx < 0 {
		return model.Rule{}, fmt.Errorf("没有这条转发")
	}
	inheritPreviousPolicy(&in, st.Rules[idx])
	rule, err := normalizeRule(st, in, id)
	if err != nil {
		return model.Rule{}, err
	}
	rule.ID = id
	rule.Created = st.Rules[idx].Created
	previous := st.Rules[idx].RemoteHost
	st.Rules[idx] = rule
	if previous != rule.RemoteHost {
		forgetUnusedTarget(st, previous)
	}
	return rule, nil
}

func DeleteRule(st *model.State, id string) error {
	idx := ruleIndex(st, id)
	if idx < 0 {
		return fmt.Errorf("没有这条转发")
	}
	host := st.Rules[idx].RemoteHost
	st.Rules = append(st.Rules[:idx], st.Rules[idx+1:]...)
	forgetUnusedTarget(st, host)
	return nil
}

func SetRuleEnabled(st *model.State, id string, enabled bool) (model.Rule, error) {
	idx := ruleIndex(st, id)
	if idx < 0 {
		return model.Rule{}, fmt.Errorf("没有这条转发")
	}
	cur := st.Rules[idx]
	in := RuleIn{
		Name:       cur.Name,
		ListenAddr: cur.ListenAddr,
		ListenPort: cur.ListenPort,
		RemoteHost: cur.RemoteHost,
		RemotePort: cur.RemotePort,
		Remark:     cur.Remark,
		Enabled:    boolPtr(enabled),
		TCP:        boolPtr(cur.TCP),
		UDP:        boolPtr(cur.UDP),
	}
	return UpdateRule(st, id, in)
}

func AddAllow(st *model.State, in AllowIn) (model.Allow, error) {
	item, err := normalizeAllow(st, in, "")
	if err != nil {
		return model.Allow{}, err
	}
	item.ID = freeID(st)
	item.Created = model.Stamp(now())
	item.Resolved = []string{}
	st.Allows = append(st.Allows, item)
	return item, nil
}

func UpdateAllow(st *model.State, id string, in AllowIn) (model.Allow, error) {
	idx := allowIndex(st, id)
	if idx < 0 {
		return model.Allow{}, fmt.Errorf("没有这条白名单")
	}
	if in.Scoped == nil {
		in.Scoped = &st.Allows[idx].Scoped
	}
	item, err := normalizeAllow(st, in, id)
	if err != nil {
		return model.Allow{}, err
	}
	prev := st.Allows[idx]
	item.ID = id
	item.Created = prev.Created
	if item.Kind == prev.Kind && item.Value == prev.Value {
		item.Resolved = append([]string(nil), prev.Resolved...)
		item.ResolvedAt = prev.ResolvedAt
		item.ResolveError = prev.ResolveError
	} else {
		item.Resolved = []string{}
	}
	st.Allows[idx] = item
	return item, nil
}

func DeleteAllow(st *model.State, id string) error {
	idx := allowIndex(st, id)
	if idx < 0 {
		return fmt.Errorf("没有这条白名单")
	}
	for _, r := range st.Rules {
		for _, ref := range r.SourceIDs {
			if ref == id {
				return fmt.Errorf("监听端口 %d 仍使用此来源，请先调整其白名单或停用该来源", r.ListenPort)
			}
		}
	}
	st.Allows = append(st.Allows[:idx], st.Allows[idx+1:]...)
	return nil
}

func SetAllowEnabled(st *model.State, id string, enabled bool) (model.Allow, error) {
	idx := allowIndex(st, id)
	if idx < 0 {
		return model.Allow{}, fmt.Errorf("没有这条白名单")
	}
	cur := st.Allows[idx]
	in := AllowIn{Kind: cur.Kind, Value: cur.Value, Remark: cur.Remark, Enabled: boolPtr(enabled)}
	return UpdateAllow(st, id, in)
}

func UpdateSettings(st *model.State, in SettingsIn) (bool, error) {
	restartListen := false
	if in.ReloadMode != nil {
		switch *in.ReloadMode {
		case "auto", "single", "ports":
			st.Settings.ReloadMode = *in.ReloadMode
		default:
			return false, fmt.Errorf("更新模式应为 auto、ports 或 single")
		}
	}
	if in.Monitor != nil {
		st.Settings.Monitor = *in.Monitor
	}
	if in.Metering != nil {
		if err := ValidMetering(st.TrafficConfig(), *in.Metering); err != nil {
			return false, err
		}
		st.Settings.Metering = *in.Metering
	}
	if in.PanelHTTPS != nil && st.Settings.PanelHTTPS != *in.PanelHTTPS {
		restartListen = true
		st.Settings.PanelHTTPS = *in.PanelHTTPS
		if !*in.PanelHTTPS {
			st.Settings.PanelCert, st.Settings.PanelKey, st.Settings.PanelName = "", "", ""
		}
	}
	if in.APIListen != nil {
		addr, err := splitListen(*in.APIListen)
		if err != nil {
			return false, fmt.Errorf("面板地址：%w", err)
		}
		if addr != st.Settings.APIListen {
			restartListen = true
		}
		port, err := portOf(addr)
		if err != nil {
			return false, fmt.Errorf("面板地址：%w", err)
		}
		if port == st.IntegrationPort {
			return false, fmt.Errorf("端口 %d 已用于第三方接口", port)
		}
		if port == controlPort() {
			return false, fmt.Errorf("面板端口不能用本机控制端口 %d", port)
		}
		if peerPort, err := portOf(st.Settings.PeerListen); err == nil && peerPort == port {
			return false, fmt.Errorf("面板端口 %d 和服务器管理端口冲突", port)
		}
		for _, rule := range st.Rules {
			if rule.Enabled && rule.ListenPort == port {
				return false, fmt.Errorf("面板端口 %d 和已有转发冲突", port)
			}
		}
		st.Settings.APIListen = addr
	}
	if in.Token != nil && strings.TrimSpace(*in.Token) != "" {
		tok := strings.TrimSpace(*in.Token)
		if len(tok) < 8 {
			return false, fmt.Errorf("密码至少 8 位")
		}
		if strings.ContainsAny(tok, " \t\r\n") {
			return false, fmt.Errorf("密码不能有空白")
		}
		st.Settings.Token = tok
	}
	if in.RealmBin != nil {
		st.Settings.RealmBin = strings.TrimSpace(*in.RealmBin)
	}
	if in.LogLevel != nil {
		switch *in.LogLevel {
		case "off", "error", "warn", "info", "debug":
			st.Settings.LogLevel = *in.LogLevel
		default:
			return false, fmt.Errorf("日志级别要是 off、error、warn、info、debug")
		}
	}
	if in.DNSIntervalSec != nil {
		if *in.DNSIntervalSec < 15 || *in.DNSIntervalSec > 86400 {
			return false, fmt.Errorf("解析间隔要在 15 秒到 1 天之间")
		}
		st.Settings.DNSIntervalSec = *in.DNSIntervalSec
	}
	if in.Nameservers != nil {
		servers, err := cleanNameservers(in.Nameservers)
		if err != nil {
			return false, err
		}
		st.Settings.Nameservers = servers
		st.Settings.NameserversSet = true
	}
	if in.Firewall != nil {
		switch *in.Firewall {
		case "auto", "nft", "iptables", "off":
			st.Settings.Firewall = *in.Firewall
		default:
			return false, fmt.Errorf("防火墙要是 auto、nft、iptables 或 off")
		}
	}
	if in.TCPTimeout != nil {
		if *in.TCPTimeout < 1 || *in.TCPTimeout > 86400 {
			return false, fmt.Errorf("TCP 超时不合理")
		}
		st.Settings.TCPTimeout = *in.TCPTimeout
	}
	if in.UDPTimeout != nil {
		if *in.UDPTimeout < 1 || *in.UDPTimeout > 86400 {
			return false, fmt.Errorf("UDP 超时不合理")
		}
		st.Settings.UDPTimeout = *in.UDPTimeout
	}
	if in.EntryHost != nil {
		host, err := cleanEntryHost(*in.EntryHost)
		if err != nil {
			return false, err
		}
		st.SetEntryHost(host)
	}
	return restartListen, nil
}

func cleanEntryHost(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if strings.HasPrefix(raw, "[") && strings.HasSuffix(raw, "]") && strings.Contains(raw, ":") {
		raw = raw[1 : len(raw)-1]
	}
	if ip := net.ParseIP(raw); ip != nil {
		if ip.IsUnspecified() || ip.IsMulticast() {
			return "", fmt.Errorf("对外访问地址请填写客户端可连接的具体 IP 或域名")
		}
		return ip.String(), nil
	}
	host, err := cleanDomain(raw)
	if err != nil || strings.Trim(host, "0123456789.") == "" {
		return "", fmt.Errorf("对外访问地址只填 IP 或域名，请去掉协议、端口和路径")
	}
	return host, nil
}

func normalizeRule(st *model.State, in RuleIn, ignoreID string) (model.Rule, error) {
	addr, err := cleanIP(in.ListenAddr)
	if err != nil {
		return model.Rule{}, fmt.Errorf("监听地址：%w", err)
	}
	if in.ListenPort < 1 || in.ListenPort > 65535 {
		return model.Rule{}, fmt.Errorf("监听端口要在 1 到 65535")
	}
	if why, ok := reservedPort(st, in.ListenPort); ok {
		return model.Rule{}, fmt.Errorf("监听端口 %d 是%s，不能用来转发", in.ListenPort, why)
	}
	for _, rule := range st.Rules {
		if rule.ID == ignoreID {
			continue
		}
		if rule.ListenPort == in.ListenPort {
			return model.Rule{}, fmt.Errorf("端口 %d 已经有转发", in.ListenPort)
		}
	}
	host, err := cleanHost(in.RemoteHost)
	if err != nil {
		return model.Rule{}, fmt.Errorf("下一跳：%w", err)
	}
	if in.RemotePort < 1 || in.RemotePort > 65535 {
		return model.Rule{}, fmt.Errorf("下一跳端口要在 1 到 65535")
	}
	tcp := true
	if in.TCP != nil {
		tcp = *in.TCP
	}
	udp := true
	if in.UDP != nil {
		udp = *in.UDP
	}
	if !tcp && !udp {
		return model.Rule{}, fmt.Errorf("TCP 和 UDP 至少开一个")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = strconv.Itoa(in.ListenPort)
	}
	if err := cleanText(name, 64); err != nil {
		return model.Rule{}, fmt.Errorf("名称：%w", err)
	}
	remark := strings.TrimSpace(in.Remark)
	if err := cleanText(remark, 200); err != nil {
		return model.Rule{}, fmt.Errorf("备注：%w", err)
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	policy, ids, err := normalizePolicy(st, in.Policy, in.SourceIDs)
	if err != nil {
		return model.Rule{}, err
	}
	return model.Rule{
		Policy: policy, SourceIDs: ids,
		Name:       name,
		Enabled:    enabled,
		ListenAddr: addr,
		ListenPort: in.ListenPort,
		RemoteHost: host,
		RemotePort: in.RemotePort,
		TCP:        tcp,
		UDP:        udp,
		Remark:     remark,
	}, nil
}

func normalizeAllow(st *model.State, in AllowIn, ignoreID string) (model.Allow, error) {
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	raw := strings.TrimSpace(in.Value)
	var value string
	var err error
	switch kind {
	case "ip":
		value, err = cleanIP(raw)
	case "cidr":
		value, err = cleanCIDR(raw)
	case "domain":
		value, err = cleanDomain(raw)
	default:
		return model.Allow{}, fmt.Errorf("类型要是 ip、cidr 或 domain。转发端口写在规则的监听端口上")
	}
	if err != nil {
		return model.Allow{}, err
	}
	for _, item := range st.Allows {
		if item.ID == ignoreID {
			continue
		}
		if item.Kind == kind && strings.EqualFold(item.Value, value) {
			return model.Allow{}, fmt.Errorf("白名单里已经有 %s", value)
		}
	}
	remark := strings.TrimSpace(in.Remark)
	if err := cleanText(remark, 200); err != nil {
		return model.Allow{}, fmt.Errorf("备注：%w", err)
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	return model.Allow{Kind: kind, Value: value, Enabled: enabled, Remark: remark, Scoped: in.Scoped != nil && *in.Scoped}, nil
}

func cleanIP(raw string) (string, error) {
	raw = strings.Trim(strings.TrimSpace(raw), "[]")
	ip := net.ParseIP(raw)
	if ip == nil {
		return "", fmt.Errorf("不是 IP 地址")
	}
	if v4 := ip.To4(); v4 != nil {
		return v4.String(), nil
	}
	return ip.String(), nil
}

func cleanCIDR(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	_, netw, err := net.ParseCIDR(raw)
	if err != nil {
		return "", fmt.Errorf("不是网段")
	}
	return netw.String(), nil
}

func cleanHost(raw string) (string, error) {
	raw = strings.Trim(strings.TrimSpace(raw), "[]")
	if raw == "" {
		return "", fmt.Errorf("主机是空的")
	}
	if ip := net.ParseIP(raw); ip != nil {
		return cleanIP(raw)
	}
	return cleanDomain(raw)
}

func cleanDomain(raw string) (string, error) {
	return cleanHostname(raw, false)
}

func cleanHostname(raw string, allowSingleLabel bool) (string, error) {
	raw = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(raw), "."))
	if raw == "" {
		return "", fmt.Errorf("域名是空的")
	}
	if net.ParseIP(raw) != nil {
		return "", fmt.Errorf("这是 IP，不是域名")
	}
	if len(raw) > 253 || (!allowSingleLabel && !strings.Contains(raw, ".")) {
		return "", fmt.Errorf("域名不对")
	}
	for _, label := range strings.Split(raw, ".") {
		if len(label) == 0 || len(label) > 63 {
			return "", fmt.Errorf("域名不对")
		}
		for _, r := range label {
			if r != '-' && (r < 'a' || r > 'z') && (r < '0' || r > '9') {
				return "", fmt.Errorf("域名不对")
			}
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return "", fmt.Errorf("域名不对")
		}
	}
	return raw, nil
}

func cleanNameservers(in []string) ([]string, error) {
	if len(in) == 0 {
		return nil, fmt.Errorf("至少填一个 DNS")
	}
	var out []string
	for _, item := range in {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		host := item
		port := "53"
		if h, p, err := net.SplitHostPort(item); err == nil {
			host, port = h, p
		}
		ip, err := cleanIP(host)
		if err != nil {
			return nil, fmt.Errorf("DNS %s：%w", item, err)
		}
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return nil, fmt.Errorf("DNS 端口不对")
		}
		out = append(out, net.JoinHostPort(ip, strconv.Itoa(n)))
		if len(out) > 4 {
			return nil, fmt.Errorf("DNS 最多 4 个")
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("至少填一个 DNS")
	}
	return out, nil
}

func cleanText(s string, max int) error {
	if len([]rune(s)) > max {
		return fmt.Errorf("太长")
	}
	for _, r := range s {
		if r < 0x20 {
			return fmt.Errorf("含有控制字符")
		}
	}
	return nil
}

func splitListen(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	host, port, err := net.SplitHostPort(raw)
	if err != nil {
		return "", fmt.Errorf("写成 0.0.0.0:8686")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return "", fmt.Errorf("端口不对")
	}
	if host == "" {
		host = "127.0.0.1"
	}
	if host != "0.0.0.0" && host != "::" {
		ip, err := cleanIP(host)
		if err != nil {
			return "", err
		}
		host = ip
	}
	return net.JoinHostPort(host, strconv.Itoa(n)), nil
}

func controlPort() int {
	port, err := portOf(model.ControlListen)
	if err != nil {
		return 8687
	}
	return port
}

func reservedPort(st *model.State, port int) (string, bool) {
	if port > 0 && port == st.IntegrationPort {
		return "第三方接口端口", true
	}
	if port == 22 {
		return "SSH 端口", true
	}
	if port == controlPort() {
		return "本机控制端口", true
	}
	if peerPort, err := portOf(st.Settings.PeerListen); err == nil && peerPort == port {
		return "服务器管理端口", true
	}
	apiPort, err := portOf(st.Settings.APIListen)
	if err == nil && apiPort == port {
		return "面板端口", true
	}
	return "", false
}

func portOf(listen string) (int, error) {
	_, port, err := net.SplitHostPort(listen)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(port)
}

func ruleIndex(st *model.State, id string) int {
	for i, rule := range st.Rules {
		if rule.ID == id {
			return i
		}
	}
	return -1
}

func allowIndex(st *model.State, id string) int {
	for i, item := range st.Allows {
		if item.ID == id {
			return i
		}
	}
	return -1
}

func freeID(st *model.State) string {
	for {
		id := model.NewID()
		if ruleIndex(st, id) < 0 && allowIndex(st, id) < 0 {
			return id
		}
	}
}

func boolPtr(v bool) *bool { return &v }

func now() time.Time { return time.Now() }

func ParseRemote(remote string) (string, int, error) {
	host, port, err := net.SplitHostPort(strings.TrimSpace(remote))
	if err != nil {
		return "", 0, fmt.Errorf("下一跳写成 主机:端口，IPv6 加方括号")
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return "", 0, fmt.Errorf("下一跳端口不对")
	}
	return host, n, nil
}

func ParseListen(listen string) (string, int, error) {
	host, port, err := net.SplitHostPort(strings.TrimSpace(listen))
	if err != nil {
		return "", 0, fmt.Errorf("监听写成 0.0.0.0:443")
	}
	n, err := strconv.Atoi(port)
	if err != nil {
		return "", 0, err
	}
	return host, n, nil
}

// PeerListen validates the optional TLS management listener separately from
// both the short-lived web panel and the loopback-only control API.
func PeerListen(st model.State, raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	addr, err := splitListen(raw)
	if err != nil {
		return "", fmt.Errorf("管理监听地址：%w", err)
	}
	port, _ := portOf(addr)
	st.Settings.PeerListen = ""
	if why, reserved := reservedPort(&st, port); reserved {
		return "", fmt.Errorf("管理端口 %d 是%s，请更换端口", port, why)
	}
	for _, rule := range st.Rules {
		if rule.ListenPort == port {
			return "", fmt.Errorf("管理端口 %d 已用于转发", port)
		}
	}
	return addr, nil
}

// PeerAddress accepts only a concrete hostname or IP plus a numeric port.
// Pairing codes cannot select the URL scheme, userinfo, path or query.
func PeerAddress(raw string) (string, error) {
	host, port, err := ParseRemote(raw)
	if err != nil {
		return "", fmt.Errorf("连接地址应为主机:端口，IPv6 需加方括号")
	}
	if ip := net.ParseIP(host); ip != nil {
		host = ip.String()
	} else {
		// The Go resolver can use local search domains for management hosts.
		host, err = cleanHostname(host, true)
		if err != nil {
			return "", fmt.Errorf("连接地址：%w", err)
		}
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsUnspecified() || ip.IsMulticast()) {
		return "", fmt.Errorf("请填写管理端可达的具体地址")
	}
	return net.JoinHostPort(host, strconv.Itoa(port)), nil
}

// BusinessHost shares the rule editor's canonicalization. Wildcards are
// valid for binds only and cannot designate an upstream.
func BusinessHost(raw string) (string, error) {
	v, err := cleanHost(raw)
	if err == nil {
		if ip := net.ParseIP(v); ip != nil && (ip.IsUnspecified() || ip.IsMulticast()) {
			return "", fmt.Errorf("目标地址不能是通配地址或多播地址")
		}
	}
	return v, err
}

func SystemPorts(st model.State) []int {
	out := []int{22, controlPort()}
	peer, _ := portOf(st.Settings.PeerListen)
	panel, _ := portOf(st.Settings.APIListen)
	for _, p := range []int{peer, panel, st.IntegrationPort} {
		if p > 0 {
			out = append(out, p)
		}
	}
	return out
}

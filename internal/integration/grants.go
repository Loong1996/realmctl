package integration

import (
	"errors"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"realmctl/internal/model"
)

var (
	ServerID  = regexp.MustCompile(`^(local|[0-9a-f]{64})$`)
	RuleID    = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
	ObjectID  = regexp.MustCompile(`^[a-f0-9]{32}$`)
	tenantID  = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,64}$`)
	AllScopes = []string{"servers:read", "rules:read", "targets:read", "metrics:read", "alerts:read", "events:read", "rules:toggle", "rules:write",
		"rules:create", "rules:update", "rules:delete", "rules:manage_own", "paths:read", "paths:write", "health:read", "health:check",
		"proposals:read", "proposals:submit", "proposals:cancel", "business:read", "ports:read", "test-points:read"}
)

type Grant struct {
	Mode    string   `json:"mode,omitempty"`
	Group   string   `json:"server_group,omitempty"`
	Paths   []string `json:"path_ids,omitempty"`
	OwnOnly bool     `json:"own_only,omitempty"`
	// Keep explicit ID selections binding even when all API scopes, including
	// creation and management of owned rules, have been granted.
	ListedOnly bool     `json:"listed_only,omitempty"`
	MaxRules   int      `json:"max_rules,omitempty"`
	MaxPaths   int      `json:"max_paths,omitempty"`
	Policies   []Policy `json:"policies,omitempty"`
	// Derived for the current snapshot only. Never supplied by callers.
	Internal bool            `json:"-"`
	Visible  map[string]bool `json:"-"`
	Owned    map[string]bool `json:"-"`
	Server   string          `json:"server_id"`
	Scopes   []string        `json:"scopes"`
	Rules    []string        `json:"rule_ids,omitempty"`
	Write    []string        `json:"write_ids,omitempty"`
}
type Registration struct {
	Name      string    `json:"name"`
	Kind      string    `json:"kind"`
	Tenant    string    `json:"tenant,omitempty"`
	Subject   string    `json:"subject,omitempty"`
	Redirect  string    `json:"redirect_uri,omitempty"`
	Grants    []Grant   `json:"grants"`
	Expires   time.Time `json:"expires_at,omitzero"`
	Permanent bool      `json:"permanent,omitempty"`
	Relay     string    `json:"connector_url,omitempty"`
}

// ValidAt deliberately fails closed for a missing expiry. Only an explicit
// permanent registration without a conflicting timestamp has no deadline.
func (r Registration) ValidAt(now time.Time) bool {
	if r.Permanent {
		return r.Expires.IsZero()
	}
	return r.Expires.After(now)
}

// LimitDeadline never removes a request timeout or an OAuth token lifetime.
func (r Registration) LimitDeadline(end time.Time) time.Time {
	if !r.Permanent && r.Expires.Before(end) {
		return r.Expires
	}
	return end
}

type Application struct {
	Paused bool `json:"paused,omitempty"`
	Registration
	ID         string    `json:"id"`
	KeyID      string    `json:"key_id"`
	Created    time.Time `json:"created_at"`
	Hook       string    `json:"webhook_url,omitempty"`
	HookKeyID  string    `json:"webhook_key_id,omitempty"`
	HookEvents []string  `json:"webhook_events,omitempty"`
}

// Entry must never be encoded into an HTTP response.
type Entry struct {
	Application
	Hash        string
	Generation  string
	HookSecret  string
	RelaySecret string
	Bindings    map[string]string
}
type Principal struct {
	TokenExpires time.Time `json:"-"`
	UserVersion  string
	Entry
	Scopes []string
	Family string
	Source string
}

func (g Grant) Has(scope string) bool { return slices.Contains(g.Scopes, scope) }
func (g Grant) Sees(id string) bool {
	if g.Visible != nil {
		return g.Visible[id]
	}
	return g.Has("rules:read") && (len(g.Rules) == 0 || slices.Contains(g.Rules, id))
}
func (g Grant) Allows(id, scope string) bool {
	if !g.Has(scope) {
		return false
	}
	if id == "" {
		return len(g.Rules) == 0 && len(g.Write) == 0 && scope == "rules:write"
	}
	return g.Sees(id) && (len(g.Write) == 0 || slices.Contains(g.Write, id))
}
func (a Application) Scopes() []string {
	out := []string{}
	for _, scope := range AllScopes {
		for _, g := range a.Grants {
			if g.Has(scope) {
				out = append(out, scope)
				break
			}
		}
	}
	return out
}
func (p Principal) Grant(id string) (Grant, bool) {
	for _, g := range p.Grants {
		if g.Server != id {
			continue
		}
		g.Scopes = intersection(g.Scopes, p.Scopes)
		return g, g.Has("servers:read")
	}
	return Grant{}, false
}
func intersection(a, b []string) []string {
	out := []string{}
	for _, s := range a {
		if slices.Contains(b, s) {
			out = append(out, s)
		}
	}
	return out
}
func ValidScopes(list []string) bool {
	if len(list) == 0 || len(list) > len(AllScopes) {
		return false
	}
	seen := map[string]bool{}
	for _, v := range list {
		if seen[v] || !slices.Contains(AllScopes, v) {
			return false
		}
		seen[v] = true
	}
	for _, key := range []string{"rules:create", "rules:update", "rules:manage_own"} {
		if seen[key] && !seen["targets:read"] {
			return false
		}
	}
	if seen["rules:delete"] && !seen["rules:read"] || seen["paths:write"] && (!seen["paths:read"] || !seen["targets:read"]) ||
		(seen["proposals:submit"] || seen["proposals:cancel"]) && !seen["proposals:read"] || seen["health:check"] && !seen["health:read"] ||
		(seen["health:read"] || seen["test-points:read"]) && !seen["paths:read"] {
		return false
	}
	return seen["servers:read"] && (!seen["targets:read"] && !seen["rules:toggle"] || seen["rules:read"]) &&
		(!seen["rules:write"] || seen["rules:toggle"] && seen["targets:read"])
}
func validateGrant(g Grant) error {
	if err := g.validatePolicy(); err != nil {
		return err
	}
	if !ServerID.MatchString(g.Server) || !ValidScopes(g.Scopes) {
		return errors.New("节点或权限组合无效。启停需要读规则，编辑还需查看目标和启停权限")
	}
	if len(g.Rules) > 0 && !g.Has("rules:read") || len(g.Write) > 0 && !g.Has("rules:toggle") && !g.Has("rules:update") && !g.Has("rules:delete") {
		return errors.New("规则范围缺少对应权限")
	}
	if g.ListedOnly && len(g.Rules)+len(g.Write) == 0 {
		return errors.New("限定现有规则时必须指定可见或可操作的规则 ID")
	}
	// An explicitly empty list must not silently broaden a grant to all rules.
	for _, ids := range [][]string{g.Rules, g.Write} {
		if ids != nil && len(ids) == 0 || len(ids) > 256 {
			return errors.New("请指定 1 到 256 条规则，授权全部时省略规则范围")
		}
		seen := map[string]bool{}
		for _, id := range ids {
			if !RuleID.MatchString(id) || seen[id] || !g.Sees(id) {
				return errors.New("规则 ID 无效、重复或超出可见范围")
			}
			seen[id] = true
		}
	}
	return nil
}

var redirectAuthority = regexp.MustCompile(`^[a-zA-Z0-9.\[\]:-]+$`)

func ValidateRedirect(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 1024 || u.Hostname() == "" || !redirectAuthority.MatchString(u.Host) || u.User != nil || u.Opaque != "" || strings.ContainsAny(raw, "#\\\r\n\t ") || u.RawQuery != "" || u.ForceQuery {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	return u.Scheme == "https" || u.Scheme == "http" && ip != nil && ip.IsLoopback()
}
func Subject(st model.State, id string) (model.Operator, bool) {
	if id == "owner" {
		return model.Operator{ID: id, Name: "本机管理员", Role: "admin"}, true
	}
	for _, a := range st.Operators {
		if a.ID == id {
			return a, true
		}
	}
	return model.Operator{}, false
}
func (a *Registration) Validate(st model.State, now time.Time) error {
	a.Name = strings.TrimSpace(a.Name)
	if a.Name == "" || len([]rune(a.Name)) > 40 || strings.IndexFunc(a.Name, unicode.IsControl) >= 0 {
		return errors.New("应用名称需要 1 到 40 个字符")
	}
	if a.Kind == "" {
		a.Kind = "service"
	}
	if a.Tenant == "" {
		a.Tenant = "default"
	}
	if !tenantID.MatchString(a.Tenant) {
		return errors.New("租户 ID 只能使用字母、数字及 ._-")
	}
	if a.Subject == "" {
		a.Subject = "owner"
	}
	if a.Kind != "oauth" && (a.Redirect != "" || a.Subject != "owner") {
		return errors.New("仅 OAuth 客户端允许指定回调地址和用户")
	}
	if a.Kind != "connector" && a.Relay != "" {
		return errors.New("仅出站连接器允许配置接收端")
	}
	switch a.Kind {
	case "service":
	case "oauth":
		if !ValidateRedirect(a.Redirect) {
			return errors.New("OAuth 回调须为固定的 HTTPS 地址，禁止查询串和片段。开发时可用回环 HTTP")
		}
	case "connector":
		if !ValidDestination(a.Relay) {
			return errors.New("请输入安全的 HTTPS 接收地址")
		}
	default:
		return errors.New("类型应为 service、oauth 或 connector")
	}
	if a.Permanent && !a.Expires.IsZero() {
		return errors.New("永久有效的应用不能同时设置到期时间")
	}
	if !a.ValidAt(now) || a.Expires.After(now.Add(366*24*time.Hour)) {
		return errors.New("请选择永久有效，或设置未来 366 天内的到期时间")
	}
	if len(a.Grants) < 1 || len(a.Grants) > 128 {
		return errors.New("请选择 1 到 128 个节点")
	}
	subject, ok := Subject(st, a.Subject)
	if !ok {
		return ErrGrant
	}
	valid := map[string]bool{"local": true}
	for _, s := range st.Servers {
		valid[s.ID] = true
	}
	for _, g := range a.Grants {
		if !valid[g.Server] || !subjectAllows(subject, g) {
			return errors.New("节点不存在、重复或超出用户权限")
		}
		delete(valid, g.Server)
		if err := validateGrant(g); err != nil {
			return err
		}
	}
	return nil
}
func subjectAllows(w model.Operator, g Grant) bool {
	if w.Role == "admin" {
		return true
	}
	if !slices.Contains(w.Servers, g.Server) {
		return false
	}
	switch w.Role {
	case "read":
		return !g.CanChange()
	case "operate":
		return !(g.Has("rules:write") || g.Has("rules:create") || g.Has("rules:update") || g.Has("rules:delete") || g.Has("rules:manage_own") || g.Has("paths:write") || g.Has("proposals:submit") || g.Has("health:check"))
	case "manage":
		return true
	}
	return false
}
func (a Application) SubjectValid(st model.State) bool {
	w, ok := Subject(st, a.Subject)
	if !ok {
		return false
	}
	for _, g := range a.Grants {
		if !subjectAllows(w, g) {
			return false
		}
	}
	return true
}
func (a *Entry) Rotate() string {
	prefix := map[string]string{"service": "rci_", "oauth": "rco_", "connector": "rcc_"}[a.Kind]
	secret := Secret(prefix)
	a.Hash = Digest(secret)
	a.KeyID = Random(12)
	a.Generation = Random(16)
	if a.Kind == "connector" {
		a.RelaySecret = secret
	}
	return secret
}
func (s *State) ClearAuthorization(app string) {
	for k, v := range s.Tokens {
		if v.AppID == app {
			delete(s.Tokens, k)
		}
	}
	for k, v := range s.Authorizations {
		if v.AppID == app {
			delete(s.Authorizations, k)
		}
	}
}
func (s *State) ClearEvents(app string) {
	for k := range s.Observed {
		if strings.HasPrefix(k, app+"/") {
			delete(s.Observed, k)
		}
	}
	s.Deliveries = slices.DeleteFunc(s.Deliveries, func(d Delivery) bool { return d.Event.AppID == app })
}
func (s State) Authenticate(secret, audience string, now time.Time) (Principal, bool) {
	if len(secret) > 160 {
		return Principal{}, false
	}
	h := Digest(secret)
	if strings.HasPrefix(secret, "rci_") {
		for _, a := range s.Apps {
			if !a.Paused && a.Kind == "service" && a.ValidAt(now) && Equal(a.Hash, h) {
				return Principal{Entry: a, Scopes: a.Scopes(), Source: "service"}, true
			}
		}
	}
	if strings.HasPrefix(secret, "rca_") {
		if t, ok := s.Tokens[h]; ok && t.Audience == audience && t.Expires.After(now) && Equal(t.AccessHash, h) {
			if a, ok := s.Apps[t.AppID]; ok && !a.Paused && a.Kind == "oauth" && a.KeyID == t.KeyID && a.Subject == t.Subject && a.ValidAt(now) {
				return Principal{Entry: a, TokenExpires: t.Expires, Scopes: t.Scopes, Family: t.Family, UserVersion: t.UserVersion, Source: "oauth"}, true
			}
		}
	}
	return Principal{}, false
}

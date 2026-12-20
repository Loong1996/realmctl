package api

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/web"
)

const deviceGrant = "urn:ietf:params:oauth:grant-type:device_code"
const metadataPath = "/.well-known/oauth-authorization-server"

var verifierPattern = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)

func isIntegrationPath(path string) bool {
	return strings.HasPrefix(path, v1Root+"/") || strings.HasPrefix(path, "/oauth/") || path == metadataPath
}

// IntegrationHandler is the only handler exposed on the optional TLS listener.
// Do not proxy the control mux. Do not infer the issuer from an untrusted Host.
func (s *Server) IntegrationHandler(origin string) (http.Handler, error) {
	if origin != "" {
		u, err := url.Parse(origin)
		if err != nil || !integration.ValidateRedirect(origin) || u.Scheme != "https" || u.RawPath != "" || u.Path != "" && u.Path != "/" {
			return nil, errors.New("请设置不含路径的 HTTPS 接口地址")
		}
		s.portal.origin = "https://" + u.Host
	}
	return http.HandlerFunc(s.serveIntegration), nil
}

func (s *Server) serveIntegration(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	if r.Method == "GET" && r.URL.Path == v1Root+"/openapi.yaml" {
		doc, e := web.File("openapi.yaml")
		if e != nil {
			http.NotFound(w, r)
			return
		}
		h.Set("Content-Type", "application/yaml")
		h.Set("Content-Disposition", `attachment; filename="realmctl-v1.yaml"`)
		_, _ = w.Write(doc)
		return
	}
	if strings.HasPrefix(r.URL.Path, v1Root+"/") {
		s.external(w, r)
		return
	}
	if !isIntegrationPath(r.URL.Path) || r.URL.RawPath != "" || r.URL.IsAbs() {
		http.NotFound(w, r)
		return
	}
	if r.URL.Path == metadataPath && r.Method == "GET" {
		o := s.portal.origin
		writeJSON(w, 200, map[string]any{"issuer": o, "authorization_endpoint": o + "/oauth/authorize", "token_endpoint": o + "/oauth/token",
			"revocation_endpoint": o + "/oauth/revoke", "device_authorization_endpoint": o + "/oauth/device_authorization",
			"response_types_supported": []string{"code"}, "code_challenge_methods_supported": []string{"S256"},
			"grant_types_supported": []string{"authorization_code", "refresh_token", deviceGrant},
			"scopes_supported":      integration.AllScopes, "token_endpoint_auth_methods_supported": []string{"client_secret_basic"},
			"revocation_endpoint_auth_methods_supported": []string{"client_secret_basic"}, "authorization_response_iss_parameter_supported": true})
		return
	}
	release, ok := s.portal.admit("oauth")
	if !ok {
		w.Header().Set("Retry-After", "60")
		writeErr(w, 429, "temporarily_unavailable")
		return
	}
	defer release()
	if s.apps.Err() != nil {
		writeErr(w, 503, "temporarily_unavailable")
		return
	}
	form, ok := oauthParams(r)
	if !ok {
		writeErr(w, 400, "invalid_request")
		return
	}
	switch r.Method + " " + r.URL.Path {
	case "GET /oauth/authorize":
		s.startAuthorization(w, form, false)
	case "GET /oauth/device":
		renderApproval(w, approvalPage{Device: true})
	case "POST /oauth/finish":
		s.finishAuthorization(w, r, form)
	case "POST /oauth/device_authorization", "POST /oauth/token", "POST /oauth/revoke":
		id, secret, ok := r.BasicAuth()
		app, exists := s.apps.Read().Apps[id]
		if !ok || len(r.Header.Values("Authorization")) != 1 || !exists || app.Paused || app.Kind != "oauth" || !app.Expires.After(time.Now()) ||
			!integration.Equal(app.Hash, integration.Digest(secret)) || !app.SubjectValid(s.Engine.Store.Snapshot()) ||
			form.Has("client_id") && form.Get("client_id") != id || form.Has("client_secret") {
			w.Header().Set("WWW-Authenticate", `Basic realm="realmctl-oauth"`)
			writeErr(w, 401, "invalid_client")
			return
		}
		if form.Has("resource") && form.Get("resource") != s.apiAudience() {
			writeErr(w, 400, "invalid_target")
			return
		}
		switch r.URL.Path {
		case "/oauth/device_authorization":
			form.Set("client_id", id)
			s.startAuthorization(w, form, true)
		case "/oauth/token":
			s.exchange(w, app, form)
		case "/oauth/revoke":
			s.revokeToken(w, app, form.Get("token"))
		}
	default:
		http.NotFound(w, r)
	}
}
func oauthParams(r *http.Request) (url.Values, bool) {
	raw := r.URL.RawQuery
	if r.Method == "POST" {
		typ, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || typ != "application/x-www-form-urlencoded" || raw != "" {
			return nil, false
		}
		defer r.Body.Close()
		buf, err := io.ReadAll(io.LimitReader(r.Body, 16385))
		if err != nil {
			return nil, false
		}
		raw = string(buf)
	}
	if len(raw) > 16384 {
		return nil, false
	}
	form, err := url.ParseQuery(raw)
	if err != nil {
		return nil, false
	}
	for _, list := range form {
		if len(list) != 1 || len(list[0]) > 2048 {
			return nil, false
		}
	}
	return form, true
}
func subjectVersion(st model.State, subject string) string {
	user, ok := integration.Subject(st, subject)
	if !ok {
		return ""
	}
	raw, _ := json.Marshal(user)
	return integration.Digest(string(raw))
}
func requested(scope string, allowed []string) ([]string, bool) {
	if scope == "" {
		return allowed, true
	}
	values := strings.Fields(scope)
	if !integration.ValidScopes(values) {
		return nil, false
	}
	for _, v := range values {
		if !slices.Contains(allowed, v) {
			return nil, false
		}
	}
	return values, true
}
func codeChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
func (s *Server) startAuthorization(w http.ResponseWriter, f url.Values, device bool) {
	now := time.Now().UTC()
	a, ok := s.apps.Read().Apps[f.Get("client_id")]
	st := s.Engine.Store.Snapshot()
	if !ok || a.Paused || a.Kind != "oauth" || !now.Before(a.Expires) || !a.SubjectValid(st) {
		writeErr(w, 400, "invalid_client")
		return
	}
	if f.Has("resource") && f.Get("resource") != s.apiAudience() {
		writeErr(w, 400, "invalid_target")
		return
	}
	scopes, ok := requested(f.Get("scope"), a.Scopes())
	if !ok {
		writeErr(w, 400, "invalid_scope")
		return
	}
	code := strings.ToUpper(integration.Random(5))
	code = code[:5] + "-" + code[5:]
	pending := integration.Authorization{AppID: a.ID, KeyID: a.KeyID, Subject: a.Subject, Audience: s.apiAudience(), Scopes: scopes, Expires: now.Add(10 * time.Minute),
		Status: "pending", UserCode: integration.Digest(code), UserHint: code[len(code)-4:], UserVersion: subjectVersion(st, a.Subject)}
	var ticket, deviceCode string
	if device {
		deviceCode = integration.Secret("rcd_")
		pending.DeviceHash = integration.Digest(deviceCode)
		pending.Interval = 5
	} else {
		challenge := f.Get("code_challenge")
		decoded, err := base64.RawURLEncoding.Strict().DecodeString(challenge)
		if f.Get("response_type") != "code" || f.Get("redirect_uri") != a.Redirect || f.Get("state") == "" || len(f.Get("state")) > 512 ||
			f.Get("code_challenge_method") != "S256" || err != nil || len(decoded) != 32 || len(challenge) != 43 {
			writeErr(w, 400, "invalid_request")
			return
		}
		ticket = integration.Secret("rcb_")
		pending.Challenge, pending.State, pending.BrowserHash = challenge, f.Get("state"), integration.Digest(ticket)
	}
	err := s.apps.Update(func(state *integration.State) error {
		if state.Apps[a.ID].Generation != a.Generation {
			return integration.ErrGrant
		}
		if len(state.Authorizations) >= 256 {
			return integration.ErrLimit
		}
		n := 0
		for _, v := range state.Authorizations {
			if v.AppID == a.ID {
				n++
			}
			if v.UserCode == pending.UserCode {
				return integration.ErrLimit
			}
		}
		if n >= 32 {
			return integration.ErrLimit
		}
		state.Authorizations[integration.Random(16)] = pending
		return nil
	})
	if err != nil {
		writeErr(w, 503, "temporarily_unavailable")
		return
	}
	if device {
		writeJSON(w, 200, map[string]any{"device_code": deviceCode, "user_code": code, "verification_uri": s.portal.origin + "/oauth/device", "expires_in": 600, "interval": 5})
		return
	}
	renderApproval(w, approvalPage{Name: a.Name, Code: code, Ticket: ticket, Scope: strings.Join(scopes, " "), Redirect: a.Redirect})
}

type approvalPage struct {
	Name, Code, Ticket, Scope, Redirect string
	Device, Waiting                     bool
}

var consent = template.Must(template.New("consent").Parse(`<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>realmctl 应用授权</title><style>
*{box-sizing:border-box}body{margin:0;display:grid;place-items:center;min-height:100svh;background:linear-gradient(155deg,#e9f6ff,#bcd7ff 55%,#b1eee0);font:16px/1.6 system-ui,sans-serif;color:#1c2d46;padding:20px}
main{padding:30px;width:min(460px,100%);border-radius:29px;background:#ffffffdb;border:1px solid #fff;box-shadow:0 22px 65px #21529233;overflow-wrap:anywhere}h1{font-size:23px;line-height:1.35}small{color:#435877}strong{display:block;font:600 25px/2.4 ui-monospace,monospace;text-align:center;letter-spacing:.08em;background:#e7f1ff;border-radius:14px}button{background:#0066d5;color:white;width:100%;padding:12px;font:inherit;border:0;border-radius:24px;cursor:pointer}</style></head>
<body><main><small>realmctl · 应用授权</small>{{if .Device}}<h1>核对你的设备授权码</h1><p>在可信管理端的「应用接入」中输入设备显示的授权码，核对应用与权限后确认。管理员也可使用 realmctl app approve 命令。</p>{{else}}
<h1>授权 {{.Name}}</h1><small>回调至 {{.Redirect}}</small><p>{{.Scope}}</p>
{{if .Waiting}}<p>正在等待授权确认。请核对授权码，再继续。</p>{{end}}{{if .Code}}<strong>{{.Code}}</strong><p>在可信管理端的「应用接入」中核对请求并输入上方代码。管理员也可在管理端执行以下命令。</p><code>realmctl app approve {{.Code}}</code>{{end}}
<p>仅批准自己发起的请求。请勿向第三方提供账号密码或管理令牌。</p>
<form action="/oauth/finish" method="post"><input type="hidden" name="ticket" value="{{.Ticket}}"><input type="hidden" name="user_code" value="{{.Code}}"><button>已确认，返回应用</button></form>{{end}}</main></body></html>`))

func renderApproval(w http.ResponseWriter, page approvalPage) {
	// Browsers enforce form-action on the final 303 redirect as well. Allow
	// only the registered, validated origin in addition to this page itself.
	if integration.ValidateRedirect(page.Redirect) {
		target, _ := url.Parse(page.Redirect)
		policy := w.Header().Get("Content-Security-Policy")
		w.Header().Set("Content-Security-Policy", strings.Replace(policy, "form-action 'self'", "form-action 'self' "+target.Scheme+"://"+target.Host, 1))
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = consent.Execute(w, page)
}
func (s *Server) finishAuthorization(w http.ResponseWriter, r *http.Request, f url.Values) {
	ticket := f.Get("ticket")
	if ticket == "" {
		writeErr(w, 400, "invalid_request")
		return
	}
	var destination string
	var page approvalPage
	err := s.apps.Update(func(st *integration.State) error {
		for id, q := range st.Authorizations {
			if !integration.Equal(q.BrowserHash, integration.Digest(ticket)) || q.Audience != s.apiAudience() {
				continue
			}
			app, ok := st.Apps[q.AppID]
			if !ok || app.KeyID != q.KeyID || !app.Expires.After(time.Now()) || q.UserVersion != subjectVersion(s.Engine.Store.Snapshot(), app.Subject) {
				return integration.ErrGrant
			}
			params := url.Values{"state": {q.State}, "iss": {s.portal.origin}}
			switch q.Status {
			case "pending":
				page = approvalPage{Name: app.Name, Ticket: ticket, Waiting: true, Scope: strings.Join(q.Scopes, " "), Redirect: app.Redirect}
				if integration.Equal(q.UserCode, integration.Digest(f.Get("user_code"))) {
					page.Code = f.Get("user_code")
				}
				return integration.ErrSkip
			case "denied":
				params.Set("error", "access_denied")
				delete(st.Authorizations, id)
			case "approved":
				code := integration.Secret("rccode_")
				q.CodeHash, q.BrowserHash, q.Status = integration.Digest(code), "", "issued"
				q.Expires = time.Now().UTC().Add(90 * time.Second)
				st.Authorizations[id] = q
				params.Set("code", code)
			default:
				return integration.ErrGrant
			}
			destination = app.Redirect + "?" + params.Encode()
			return nil
		}
		return integration.ErrGrant
	})
	if errors.Is(err, integration.ErrSkip) {
		renderApproval(w, page)
		return
	}
	if err != nil {
		writeErr(w, 400, "invalid_grant")
		return
	}
	http.Redirect(w, r, destination, http.StatusSeeOther)
}

func (s *Server) exchange(w http.ResponseWriter, a integration.Entry, f url.Values) {
	now := time.Now().UTC()
	access, refresh := integration.Secret("rca_"), integration.Secret("rcr_")
	var issued integration.Token
	reason := "invalid_grant"
	who := subjectVersion(s.Engine.Store.Snapshot(), a.Subject)
	err := s.apps.Update(func(st *integration.State) error {
		if st.Apps[a.ID].Generation != a.Generation || who == "" {
			return integration.ErrGrant
		}
		token := integration.Token{AppID: a.ID, KeyID: a.KeyID, Subject: a.Subject, Audience: s.apiAudience(), UserVersion: who, Family: integration.Random(16),
			RefreshExpires: now.Add(30 * 24 * time.Hour)}
		if token.RefreshExpires.After(a.Expires) {
			token.RefreshExpires = a.Expires
		}
		kind := f.Get("grant_type")
		switch kind {
		case "authorization_code", deviceGrant:
			hash := integration.Digest(f.Get("code"))
			if kind == deviceGrant {
				hash = integration.Digest(f.Get("device_code"))
			}
			for id, q := range st.Authorizations {
				if q.AppID != a.ID || q.Audience != s.apiAudience() || q.KeyID != a.KeyID || q.Subject != a.Subject || q.UserVersion != who {
					continue
				}
				if kind == deviceGrant {
					if !integration.Equal(q.DeviceHash, hash) {
						continue
					}
					if now.Before(q.NextPoll) {
						q.Interval = min(q.Interval+5, 60)
						q.NextPoll = now.Add(time.Duration(q.Interval) * time.Second)
						st.Authorizations[id] = q
						reason = "slow_down"
						return nil
					}
					switch q.Status {
					case "denied":
						delete(st.Authorizations, id)
						reason = "access_denied"
						return nil
					case "pending":
						q.NextPoll = now.Add(time.Duration(q.Interval) * time.Second)
						st.Authorizations[id] = q
						reason = "authorization_pending"
						return nil
					case "approved":
					default:
						return integration.ErrGrant
					}
				} else {
					if q.Status != "issued" || !integration.Equal(q.CodeHash, hash) {
						continue
					}
					verifier := f.Get("code_verifier")
					if a.Redirect != f.Get("redirect_uri") || !verifierPattern.MatchString(verifier) || !integration.Equal(q.Challenge, codeChallenge(verifier)) {
						delete(st.Authorizations, id)
						return nil
					}
					token.CodeHash = hash
				}
				token.Scopes = q.Scopes
				delete(st.Authorizations, id)
				break
			}
			if len(token.Scopes) == 0 {
				if kind == deviceGrant {
					reason = "expired_token"
				} else {
					for k, t := range st.Tokens {
						if t.AppID == a.ID && integration.Equal(t.CodeHash, hash) {
							delete(st.Tokens, k)
							return nil
						}
					}
				}
				return integration.ErrGrant
			}
		case "refresh_token":
			hash := integration.Digest(f.Get("refresh_token"))
			var found bool
			for k, t := range st.Tokens {
				if t.AppID != a.ID || t.KeyID != a.KeyID || t.Subject != a.Subject || t.Audience != s.apiAudience() || t.UserVersion != who {
					continue
				}
				if slices.Contains(t.Used, hash) {
					delete(st.Tokens, k)
					return nil
				}
				if !integration.Equal(t.RefreshHash, hash) {
					continue
				}
				if len(t.Used) >= 4096 {
					delete(st.Tokens, k)
					return nil
				}
				scopes, ok := requested(f.Get("scope"), t.Scopes)
				if !ok {
					reason = "invalid_scope"
					return integration.ErrGrant
				}
				token = t
				token.Scopes = scopes
				token.Used = append(t.Used, hash)
				delete(st.Tokens, k)
				found = true
				break
			}
			if !found {
				return integration.ErrGrant
			}
		default:
			reason = "unsupported_grant_type"
			return integration.ErrGrant
		}
		if len(st.Tokens) >= 512 {
			return integration.ErrLimit
		}
		token.AccessHash, token.RefreshHash = integration.Digest(access), integration.Digest(refresh)
		token.Expires = now.Add(10 * time.Minute)
		if token.Expires.After(token.RefreshExpires) {
			token.Expires = token.RefreshExpires
		}
		if token.Expires.Sub(now) < time.Second {
			return integration.ErrGrant
		}
		st.Tokens[token.AccessHash] = token
		issued = token
		return nil
	})
	if err != nil && !errors.Is(err, integration.ErrGrant) {
		writeErr(w, 503, "temporarily_unavailable")
		return
	}
	if issued.AccessHash == "" || err != nil {
		writeErr(w, 400, reason)
		return
	}
	_ = s.apps.Record(integration.Audit{App: a.ID, Key: a.KeyID, Subject: a.Subject, Action: "oauth." + f.Get("grant_type"), Code: 200})
	w.Header().Set("Pragma", "no-cache")
	writeJSON(w, 200, map[string]any{"token_type": "Bearer", "access_token": access, "refresh_token": refresh, "expires_in": int(issued.Expires.Sub(now).Seconds()), "scope": strings.Join(issued.Scopes, " ")})
}
func (s *Server) revokeToken(w http.ResponseWriter, a integration.Entry, token string) {
	if token == "" {
		writeErr(w, 400, "invalid_request")
		return
	}
	hash := integration.Digest(token)
	err := s.apps.Update(func(st *integration.State) error {
		for k, t := range st.Tokens {
			if t.AppID == a.ID && t.KeyID == a.KeyID && (integration.Equal(t.AccessHash, hash) || integration.Equal(t.RefreshHash, hash) || slices.Contains(t.Used, hash)) {
				delete(st.Tokens, k)
				return nil
			}
		}
		return integration.ErrSkip
	})
	if err != nil && !errors.Is(err, integration.ErrSkip) {
		writeErr(w, 503, "temporarily_unavailable")
		return
	}
	if err == nil {
		s.portal.invalidate(a.ID)
	}
	_ = s.apps.Record(integration.Audit{App: a.ID, Subject: a.Subject, Key: a.KeyID, Action: "oauth.revoke", Code: 200})
	w.WriteHeader(200)
}
func (s *Server) mountAuthorization(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/authorizations", s.auth(s.authorizations))
	for _, path := range []string{"approve", "deny", "disconnect"} {
		mux.HandleFunc("POST /api/authorizations/"+path, s.auth(s.authorizations))
	}
}
func (s *Server) authorizations(w http.ResponseWriter, r *http.Request) {
	who := operator(r)
	now := time.Now()
	state := s.apps.Read()
	if r.Method == "GET" {
		local := s.Engine.Store.Snapshot()
		version := subjectVersion(local, who.ID)
		pending := []map[string]any{}
		active := []map[string]any{}
		for _, q := range state.Authorizations {
			a, ok := state.Apps[q.AppID]
			if !ok || a.Subject != who.ID || q.UserVersion != version || !a.SubjectValid(local) || !q.Expires.After(now) || q.Status != "pending" || !a.Expires.After(now) || q.Audience != s.apiAudience() {
				continue
			}
			pending = append(pending, map[string]any{"app_id": a.ID, "name": a.Name, "tenant": a.Tenant, "scopes": q.Scopes, "grants": a.Grants, "code_suffix": q.UserHint, "expires_at": q.Expires, "redirect_uri": a.Redirect, "device": q.DeviceHash != ""})
		}
		for _, t := range state.Tokens {
			a, ok := state.Apps[t.AppID]
			if !ok || a.Subject != who.ID || t.UserVersion != version || !a.SubjectValid(local) || !t.RefreshExpires.After(now) || !a.Expires.After(now) || t.Audience != s.apiAudience() {
				continue
			}
			active = append(active, map[string]any{"app_id": a.ID, "name": a.Name, "tenant": a.Tenant, "session_id": t.Family, "scopes": t.Scopes, "expires_at": t.RefreshExpires})
		}
		sort.Slice(pending, func(i, j int) bool {
			return pending[i]["expires_at"].(time.Time).Before(pending[j]["expires_at"].(time.Time))
		})
		writeJSON(w, 200, map[string]any{"pending": pending, "active": active})
		return
	}
	var input struct {
		AppID   string `json:"app_id"`
		Code    string `json:"code"`
		Session string `json:"session_id"`
	}
	if appBody(r, &input, 1024) != 0 {
		writeErr(w, 400, "请核对授权请求")
		return
	}
	action := strings.TrimPrefix(r.URL.Path, "/api/authorizations/")
	var appID string
	code := strings.ToUpper(strings.TrimSpace(input.Code))
	if len(code) == 10 {
		code = code[:5] + "-" + code[5:]
	}
	err := s.apps.Update(func(st *integration.State) error {
		if action == "disconnect" {
			for k, t := range st.Tokens {
				if t.Subject == who.ID && t.Family == input.Session {
					appID = t.AppID
					delete(st.Tokens, k)
					return nil
				}
			}
			return integration.ErrGrant
		}
		for id, q := range st.Authorizations {
			if input.AppID != "" && input.AppID != q.AppID || q.Status != "pending" || q.Subject != who.ID || q.Audience != s.apiAudience() || !integration.Equal(q.UserCode, integration.Digest(code)) {
				continue
			}
			a, ok := st.Apps[q.AppID]
			local := s.Engine.Store.Snapshot()
			if !ok || q.KeyID != a.KeyID || !a.Expires.After(now) || q.UserVersion != subjectVersion(local, a.Subject) || !a.SubjectValid(local) {
				return integration.ErrGrant
			}
			q.Status = "denied"
			if action == "approve" {
				q.Status = "approved"
			}
			q.UserCode = ""
			st.Authorizations[id] = q
			appID = a.ID
			return nil
		}
		return integration.ErrGrant
	})
	if err != nil {
		writeErr(w, 400, "授权码或会话无效、已使用或已过期")
		return
	}
	if action == "disconnect" {
		s.portal.invalidate(appID)
	}
	_ = s.apps.Record(integration.Audit{App: appID, Subject: who.ID, Action: "oauth." + action, Code: 200})
	writeJSON(w, 200, map[string]any{"app_id": appID, "ok": true})
}

// Downgrading and later restoring a user's permissions must never reactivate
// old sessions. The subject version is also checked on every authenticated call.
func (s *Server) clearDelegations(subject string) {
	var ids []string
	for _, a := range s.apps.Read().Apps {
		if a.Subject == subject {
			ids = append(ids, a.ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	_ = s.apps.Update(func(st *integration.State) error {
		for _, id := range ids {
			st.ClearAuthorization(id)
		}
		return nil
	})
	for _, id := range ids {
		s.portal.invalidate(id)
	}
}

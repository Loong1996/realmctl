package control

import (
	"bytes"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Loong1996/HopAxis/v2/internal/federation"
	"github.com/Loong1996/HopAxis/v2/internal/identity"
	"github.com/Loong1996/HopAxis/v2/internal/persist"
	"github.com/pquerna/otp/totp"
)

func (h *accessSite) bindTelegram(t *testing.T, user string) tgLink {
	t.Helper()
	file := filepath.Join(t.TempDir(), "telegram")
	if e := os.WriteFile(file, []byte("123456789:synthetic_QA_bot_credential"), 0600); e != nil {
		t.Fatal(e)
	}
	t.Setenv("HOPAXIS_TELEGRAM_BOT_TOKEN_FILE", file)
	chat := "87654321"
	link := tgLink{Chat: identity.Hash("telegram/" + chat), Recipient: protectBotRecipient("telegram", user, chat), Generation: identity.Random()}
	if e := persist.Save(h.db, tgChatKey+link.Chat, user); e != nil {
		t.Fatal(e)
	}
	if e := persist.Save(h.db, tgAccountKey+user, link); e != nil {
		t.Fatal(e)
	}
	return link
}
func cookieSetter(cookie *http.Cookie) func(r *http.Request) {
	return func(r *http.Request) { r.AddCookie(cookie) }
}

func TestPortalRecoveryAndVerifiedEmail(t *testing.T) {
	h := accessFixture(t)
	address := "old@example.test"
	user := h.customer(t, address)
	other := h.loginCustomer(t, address)
	h.config.RecoverEmail = true
	h.config.RecoverTelegram = true
	h.save(t)
	req := securityCodeRequest{Email: address, Channel: "email", Purpose: "recover"}
	h.sendCode(t, h.guest, req, false) // unverified legacy email
	h.sendCode(t, h.guest, securityCodeRequest{Email: "unknown@example.test", Channel: "email", Purpose: "recover"}, false)
	verify := func(email string) {
		q := securityCodeRequest{Email: email, Account: user, Password: accessPassword, Channel: "email", Purpose: "verify"}
		proof, cookie := h.sendCode(t, other, q, true)
		payload := map[string]string{"email": email, "account": user, "password": accessPassword, "verification_id": proof.VerificationID, "verification_code": proof.VerificationCode}
		other.call(t, "POST /portal/security/verify", accessJSON(payload), 200, cookieSetter(cookie))
		other.call(t, "GET /portal/state", "", 401)
	}
	verify(address)
	other = h.loginCustomer(t, address)
	key := securityCodeKey("recover", address)
	h.resetLimit("resend/" + key)
	proof, cookie := h.sendCode(t, h.guest, req, true)
	body := func(email string, p emailChallenge) string {
		return accessJSON(map[string]string{"email": email, "password": "newly-reset-password", "verification_id": p.VerificationID, "verification_code": p.VerificationCode})
	}
	fresh := "new@example.test"
	const credit = 1234
	settlementCheck(t, h.db.Update(func(tx *sql.Tx) error {
		return commerceMove(tx, user, "before-email-change", "adjust", "synthetic", credit)
	}))
	secondDevice := h.loginCustomer(t, address)
	verify(fresh)
	secondDevice.call(t, "GET /portal/state", "", 401)
	h.guest.call(t, "POST /portal/security/reset", body(address, proof), 403, cookieSetter(cookie))
	h.guest.call(t, "POST /portal/login", accessJSON(commerceLogin{Email: address, Password: accessPassword}), 401)
	other = h.loginCustomer(t, fresh)
	raw, _ := other.call(t, "GET /portal/state", "", 200)
	state := accessRead[struct {
		Accounts []directoryCustomer
		Ledger   []struct {
			Account string
			Delta   int64
		}
	}](t, raw)
	if len(state.Accounts) != 1 || state.Accounts[0].ID != user || state.Accounts[0].Email != fresh || state.Accounts[0].Cents != credit {
		t.Fatal("changing the email must preserve the original account ID and balance")
	}
	if len(state.Ledger) != 1 || state.Ledger[0].Account != user || state.Ledger[0].Delta != credit {
		t.Fatal("the original ledger must stay with the account after an email change")
	}
	directory := func(query string) customerPage {
		t.Helper()
		body, _ := h.admin.call(t, "POST /commerce/directory", accessJSON(map[string]string{"query": query}), 200)
		return accessRead[customerPage](t, body)
	}
	for _, query := range []string{user, fresh} {
		found := directory(query)
		if found.Total != 1 || len(found.Items) != 1 || found.Items[0].ID != user || found.Items[0].Email != fresh {
			t.Fatal("the account ID and the new email must locate the same customer")
		}
	}
	if directory(address).Total != 0 {
		t.Fatal("the old address should no longer match this customer")
	}
	req.Email = fresh
	key = securityCodeKey("recover", fresh)
	// A recovery challenge is revoked even if the account was re-enabled.
	proof, cookie = h.sendCode(t, h.guest, req, true)
	for _, enabled := range []bool{false, true} {
		h.admin.call(t, "POST /commerce/action", accessJSON(commerceCommand{Action: "account", Account: user, Enabled: enabled}), 200)
	}
	h.guest.call(t, "POST /portal/security/reset", body(fresh, proof), 403, cookieSetter(cookie))
	other = h.loginCustomer(t, fresh)
	h.resetLimit("resend/" + key)
	link := h.bindTelegram(t, user)
	req.Channel = "telegram"
	proof, cookie = h.sendCode(t, h.guest, req, true)
	link.Generation = identity.Random()
	if e := persist.Save(h.db, tgAccountKey+user, link); e != nil {
		t.Fatal(e)
	}
	h.guest.call(t, "POST /portal/security/reset", body(fresh, proof), 403, cookieSetter(cookie))
	h.resetLimit("resend/" + key)
	secret := "JBSWY3DPEHPK3PXP"
	if _, e := h.db.Exec("INSERT INTO portal_totp(account,secret,recovery,last_step) VALUES(?,?,?,?) ON CONFLICT DO NOTHING", user, secret, "", 0); e != nil {
		t.Fatal(e)
	}
	proof, cookie = h.sendCode(t, h.guest, req, true)
	h.guest.call(t, "POST /portal/security/reset", body(fresh, proof), 200, cookieSetter(cookie))
	h.guest.call(t, "POST /portal/security/reset", body(fresh, proof), 403, cookieSetter(cookie))
	other.call(t, "GET /portal/state", "", 401)
	login := commerceLogin{Email: fresh, Password: accessPassword}
	h.guest.call(t, "POST /portal/login", accessJSON(login), 401)
	login.Password = "newly-reset-password"
	h.guest.call(t, "POST /portal/login", accessJSON(login), 403)
	login.Code, _ = totp.GenerateCode(secret, time.Now())
	h.guest.call(t, "POST /portal/login", accessJSON(login), 200)
	// The verified mailbox can independently complete a second reset.
	h.resetLimit("resend/" + key)
	req.Channel = "email"
	proof, cookie = h.sendCode(t, h.guest, req, true)
	h.guest.call(t, "POST /portal/security/reset", body(fresh, proof), 200, cookieSetter(cookie))
}

func TestPortalSingleSessionAndBot(t *testing.T) {
	h := accessFixture(t)
	address := "devices@example.test"
	user := h.customer(t, address)
	a := h.loginCustomer(t, address)
	b := h.loginCustomer(t, address)
	a.call(t, "GET /portal/state", "", 200)
	h.config.SingleSession = true
	h.admin.call(t, "POST /commerce/access", accessJSON(map[string]any{"policy": h.config}), 409)
	b.call(t, "GET /portal/state", "", 200)
	h.save(t)
	a.call(t, "GET /portal/state", "", 401)
	b.call(t, "GET /portal/state", "", 401)
	a = h.loginCustomer(t, address)
	b = h.loginCustomer(t, address)
	a.call(t, "GET /portal/state", "", 401)
	b.call(t, "GET /portal/state", "", 200)
	chatPolicyOn(t, h.Server, "telegram", botChannel{Personal: true, Login: true})
	allow := func() tgLink {
		v := h.bindTelegram(t, user)
		v.Login = true
		settlementCheck(t, persist.Save(h.db, tgAccountKey+user, v))
		return v
	}
	link := allow()
	issue := func() string {
		var token string
		err := h.db.Update(func(tx *sql.Tx) error {
			var err error
			token, err = h.commerceBotLogin(tx, user, "telegram", link.Generation)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	token := issue()
	body := accessJSON(map[string]string{"token": token})
	_, res := h.guest.call(t, "POST /portal/login/once", body, 200)
	h.guest.call(t, "POST /portal/login/once", body, 403)
	b.call(t, "GET /portal/state", "", 401)
	b.cookie = res.Cookies()[0]
	b.call(t, "GET /portal/state", "", 200)
	token = issue()
	h.mutateProof("bot/"+identity.Hash(token), func(f *portalProof) { f.Expires = 0 })
	h.guest.call(t, "POST /portal/login/once", accessJSON(map[string]string{"token": token}), 403)
	token = issue()
	if err := persist.Save(h.db, tgAccountKey+user, tgLink{}); err != nil {
		t.Fatal(err)
	}
	h.guest.call(t, "POST /portal/login/once", accessJSON(map[string]string{"token": token}), 403)
	b.call(t, "GET /portal/state", "", 200)
	link = allow()
	if _, e := h.db.Exec("INSERT INTO portal_totp(account,secret,recovery,last_step) VALUES(?,?,?,?) ON CONFLICT DO NOTHING", user, "JBSWY3DPEHPK3PXP", "", 0); e != nil {
		t.Fatal(e)
	}
	h.guest.call(t, "POST /portal/login/once", accessJSON(map[string]string{"token": issue()}), 403)
}

func TestPortalBotConsentRechecked(t *testing.T) {
	for _, channel := range []string{"telegram", "discord"} {
		t.Run(channel, func(t *testing.T) {
			h := accessFixture(t)
			h.stop()
			h.workers.Wait()
			chatEnvironment(t, channel, true)
			user := h.customer(t, "approval@example.test")
			generation := bindChat(t, h.Server, channel, user, botTestUser, true)
			issue := func(allowed bool) string {
				var token string
				e := h.db.Update(func(tx *sql.Tx) error {
					var err error
					token, err = h.commerceBotLogin(tx, user, channel, generation)
					return err
				})
				if (e == nil) != allowed || (token != "") != allowed {
					t.Fatal("wrong issuance decision", allowed, e)
				}
				return token
			}
			issue(false)
			chatPolicyOn(t, h.Server, channel, botChannel{Personal: true, Login: true})
			token := issue(true)
			// Deliberately leave generation and all server policy data intact:
			// the consent field alone must be checked again.
			if channel == "telegram" {
				var link tgLink
				settlementCheck(t, persist.Load(h.db, tgAccountKey+user, &link))
				link.Login = false
				settlementCheck(t, persist.Save(h.db, tgAccountKey+user, link))
			} else {
				var links map[string]discordLink
				settlementCheck(t, persist.Load(h.db, discordLinksKey, &links))
				link := links[user]
				link.Login = false
				links[user] = link
				settlementCheck(t, persist.Save(h.db, discordLinksKey, links))
			}
			issue(false)
			h.guest.call(t, "POST /portal/login/once", accessJSON(map[string]string{"token": token}), 403)
		})
	}
}

func TestPortalTemporarySupport(t *testing.T) {
	h := accessFixture(t)
	uid := h.customer(t, "buyer@example.test")
	personal := h.loginCustomer(t, "buyer@example.test")
	h.config.Support = true
	h.config.SupportActions = []string{"stop"}
	h.save(t)
	otherAdmin := h.guest.login(t)
	create := func(actions []string, status int) string {
		body := accessJSON(map[string]any{"account": uid, "actions": actions, "reason": "diagnose unavailable subscription", "revision": h.config.Revision})
		raw, _ := h.admin.call(t, "POST /commerce/support", body, status)
		return accessRead[struct{ Entry string }](t, raw).Entry
	}
	create([]string{"withdraw"}, 403)
	wrong := accessJSON(map[string]string{"entry": create(nil, 200)})
	otherAdmin.call(t, "POST /portal/support/enter", wrong, 403)
	enter := func(actions []string) (string, *http.Cookie) {
		body := accessJSON(map[string]string{"entry": create(actions, 200)})
		raw, res := h.admin.call(t, "POST /portal/support/enter", body, 200)
		h.admin.call(t, "POST /portal/support/enter", body, 403)
		tab := accessRead[struct{ Tab string }](t, raw).Tab
		cookie := res.Cookies()[0]
		if !cookie.HttpOnly || !cookie.Secure || cookie.Name != supportCookie+tab {
			t.Fatal("missing dedicated scoped proof")
		}
		return tab, cookie
	}
	tab, proof := enter(nil)
	with := func(r *http.Request) { r.AddCookie(proof); r.Header.Set(supportHeader, tab) }
	raw, _ := h.admin.call(t, "GET /portal/state", "", 200, with)
	if !bytes.Contains(raw, []byte("buyer@example.test")) || !bytes.Contains(raw, []byte(`"support":`)) || bytes.Contains(raw, []byte(`"invite":`)) {
		t.Fatal("wrong support projection")
	}
	h.admin.call(t, "GET /portal/selfservice", "", 200, with)
	h.admin.call(t, "GET /state", "", 403, with)
	h.admin.call(t, "POST /portal/selfservice", `{"action":"stop"}`, 403, with)
	h.admin.call(t, "POST /portal/action", `{"action":"purchase"}`, 403, with)
	h.admin.call(t, "GET /pay", "", 403, with)
	h.admin.call(t, "GET /portal/federation/status", "", 403, with)
	otherAdmin.call(t, "GET /portal/state", "", 401, with)
	personal.call(t, "GET /portal/state", "", 401, with)
	personal.call(t, "GET /portal/state", "", 200)
	h.admin.call(t, "POST /portal/support/leave", "{}", 200, with)
	h.admin.call(t, "GET /portal/state", "", 401, with)
	tab, proof = enter([]string{"stop"})
	h.admin.call(t, "POST /portal/selfservice", `{"action":"delete"}`, 403, with)
	h.admin.call(t, "GET /portal/state", "", 200, with)
	h.config.SupportActions = nil
	h.save(t)
	h.admin.call(t, "GET /portal/state", "", 401, with)
	tab, proof = enter(nil)
	h.mutateProof("support/"+identity.Hash(proof.Value), func(f *portalProof) { f.Expires = 0 })
	h.admin.call(t, "GET /portal/state", "", 401, with)
	tab, proof = enter(nil)
	h.admin.call(t, "POST /logout", "{}", 200)
	h.admin.call(t, "GET /portal/state", "", 401, with)
	personal.call(t, "GET /portal/state", "", 200)
}

func TestPortalGoogleExplicitSignup(t *testing.T) {
	h := accessFixture(t)
	h.config.GoogleRegistration = true
	h.config.RequireEmail = true
	h.config.Domains = []string{"example.test"}
	h.save(t)
	l := loginServices{providers: map[string]*federation.Provider{"google": {Origin: "https://panel.test", ID: "google"}}}
	flow := externalFlow{Provider: "google", Subject: "oidc-first", Signup: true, Email: "new@example.test", Expires: time.Now().Add(time.Minute), Policy: h.config.Revision}
	handoff := func(f externalFlow, signup bool) (*httptest.ResponseRecorder, error) {
		k := identity.Random()
		if !l.pending.put(k, f) {
			t.Fatal("flow not recorded")
		}
		r := httptest.NewRequest("POST", "https://panel.test"+federation.Path+"finish", strings.NewReader("{}"))
		r.AddCookie(&http.Cookie{Name: flowCookie, Value: k})
		w := httptest.NewRecorder()
		return w, l.finish(h.Server, w, r, loginRequest{Signup: signup, Password: accessPassword})
	}
	bad := flow
	bad.Email = "bad@other.test"
	if _, err := handoff(bad, true); err == nil {
		t.Fatal("ignored domain policy")
	}
	if _, err := handoff(flow, false); err == nil {
		t.Fatal("no explicit consent")
	}
	if err := persist.Save(h.db, "commerce-config", commerceSettings{}); err != nil {
		t.Fatal(err)
	}
	if _, err := handoff(flow, true); err == nil {
		t.Fatal("created account after registration disabled")
	}
	if err := persist.Save(h.db, "commerce-config", commerceSettings{Registration: true}); err != nil {
		t.Fatal(err)
	}
	w, err := handoff(flow, true)
	if err != nil {
		t.Fatal(err)
	}
	c := h.guest
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == commerceCookie {
			c.cookie = cookie
		}
	}
	raw, _ := c.call(t, "GET /portal/state", "", 200)
	if !bytes.Contains(raw, []byte(`"email_verified":true`)) {
		t.Fatal("verification not retained")
	}
	other := flow
	other.Subject = "other-subject"
	if _, err := handoff(other, true); err == nil {
		t.Fatal("auto-linked existing email")
	}
	other = flow
	other.Email = "another@example.test"
	if _, err := handoff(other, true); err == nil {
		t.Fatal("same identity assigned twice")
	}
	var n int
	if err := h.db.QueryRow("SELECT count(*) FROM commerce_accounts WHERE email=?", other.Email).Scan(&n); err != nil || n != 0 {
		t.Fatal("orphan account")
	}
}

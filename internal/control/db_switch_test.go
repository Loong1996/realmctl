package control

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Loong1996/HopAxis/v2/internal/persist"
	"github.com/Loong1996/HopAxis/v2/internal/spec"
)

const switchPassword = "testing-credential-2026"
const switchSecret = "portable-snapshot-test-key"

func databaseJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func databaseApprove(t *testing.T, web webClient, action, target string, backup []byte, otp ...string) databaseJob {
	t.Helper()
	req := map[string]any{"action": action, "target": target}
	if backup != nil {
		req["sha256"] = fmt.Sprintf("%x", sha256.Sum256(backup))
	}
	b, _ := web.call(t, "POST /database/test", databaseJSON(req), 200)
	var result struct{ Ticket string }
	if err := json.Unmarshal(b, &result); err != nil || result.Ticket == "" {
		t.Fatal(string(b))
	}
	if backup != nil {
		upload := func(r *http.Request) {
			r.Header.Set("Content-Type", "application/octet-stream")
			r.Header.Set("X-HopAxis-Ticket", result.Ticket)
		}
		web.call(t, "POST /database/upload", "corrupt", 422, upload)
		web.call(t, "POST /database/upload", string(backup), 200, upload)
	}
	payload := map[string]any{"action": action, "target": target, "ticket": result.Ticket, "password": switchPassword, "passphrase": switchSecret, "confirm": true}
	if len(otp) > 0 {
		web.call(t, "POST /database/apply", databaseJSON(payload), 403)
		payload["otp"] = otp[0]
	}
	b, _ = web.call(t, "POST /database/apply", databaseJSON(payload), 200)
	var j databaseJob
	if err := json.Unmarshal(b, &j); err != nil || j.ID == "" {
		t.Fatal(string(b))
	}
	limit := time.Now().Add(90 * time.Second)
	for time.Now().Before(limit) {
		b, _ = web.call(t, "GET /database/job", "", 200)
		if err := json.Unmarshal(b, &j); err != nil {
			t.Fatal(err)
		}
		switch j.Phase {
		case "restarting", "ready":
			return j
		case "failed":
			t.Fatalf("database task: %s", b)
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("job timed out", j)
	return j
}

func databaseExport(t *testing.T, web webClient) []byte {
	t.Helper()
	j := databaseApprove(t, web, "export", "", nil)
	snapshot, resp := web.call(t, "GET /database/download/"+j.ID, "", 200)
	if !bytes.HasPrefix(snapshot, []byte("age-encryption.org/v1")) || bytes.Contains(snapshot, []byte("testing-credential")) || fmt.Sprintf("%x", sha256.Sum256(snapshot)) != j.SHA256 || resp.Header.Get("X-HopAxis-SHA256") != j.SHA256 {
		t.Fatal("unsupported or unverified encrypted export")
	}
	return snapshot
}

func reopenPrimary(t *testing.T, s *Server, web webClient, target string, backup []byte, otp ...string) *Server {
	t.Helper()
	signal := s.DatabaseRestart()
	dir := s.options.DataDir
	fingerprint := s.fingerprint
	action := "copy"
	if backup != nil {
		action = "restore"
	}
	j := databaseApprove(t, web, action, target, backup, otp...)
	if j.Phase != "restarting" || j.Total < 30 || j.Tables != j.Total || j.Rows < 4 {
		t.Fatal(j)
	}
	select {
	case <-signal:
	default:
		t.Fatal("restart not requested")
	}
	web.call(t, "GET /state", "", 503)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	next, err := Open(Options{DataDir: dir, Version: s.options.Version})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { next.Close() })
	p, job, err := next.db.Primary()
	if err != nil || p.Name != target || job != j.ID || next.fingerprint != fingerprint {
		t.Fatal("binding, receipt or identity drift", p, job, err)
	}
	if info := next.databaseReceipt(job); info == nil || info.Rows != j.Rows {
		t.Fatal("receipt missing")
	}
	if other, err := Open(Options{DataDir: dir}); err == nil {
		other.Close()
		t.Fatal("second writer")
	}
	return next
}

func TestDatabaseSwitchHTTP(t *testing.T) {
	selectFixtureStore(t)
	s, _ := fixture(t)
	web := testConsole(t, s)
	web.call(t, "GET /database/job", "", 401)
	web.call(t, "GET /database/health", "", 401)
	web.call(t, "POST /database/test", "{}", 401)
	web.call(t, "POST /database/upload", "bad", 403)
	web.call(t, "GET /database/download/bad", "", 403)
	admin := web.login(t)
	admin.call(t, "GET /database/health", "", 200)
	key, _ := admin.call(t, "POST /keys", `{"name":"db-test","scope":"write"}`, 200)
	var api struct {
		Token string
		Key   struct{ ID string }
	}
	if json.Unmarshal(key, &api) != nil || api.Token == "" {
		t.Fatal("test key unavailable")
	}
	writer := admin
	writer.token = api.Token
	writer.call(t, "GET /database/job", "", 401)
	writer.call(t, "GET /database/health", "", 403)
	writer.call(t, "POST /database/test", "{}", 403)
	writer.call(t, "POST /database/apply", "{}", 403)
	writer.call(t, "POST /database/upload", "bad", 403)
	admin.call(t, "POST /database/test", `{"action":"copy","target":"../bad.mysql.dsn"}`, 409)
	admin.call(t, "POST /database/test", `{"action":"copy","target":"sqlite","dsn":"ignored"}`, 400)
	admin.call(t, "POST /database/apply", `{"confirm":false}`, 422)
	b, _ := admin.call(t, "POST /database/test", `{"action":"copy","target":"sqlite"}`, 200)
	var ticket struct{ Ticket string }
	if json.Unmarshal(b, &ticket) != nil || ticket.Ticket == "" {
		t.Fatal(string(b))
	}
	params := map[string]any{"action": "copy", "target": "sqlite", "ticket": ticket.Ticket, "password": switchPassword, "confirm": true}
	admin.call(t, "POST /database/apply", databaseJSON(params), 409) // no restart supervisor
	s.DatabaseRestart()
	web.login(t).call(t, "POST /database/apply", databaseJSON(params), 409)
	params["target"] = "different"
	admin.call(t, "POST /database/apply", databaseJSON(params), 409)
	params["target"] = "sqlite"
	params["password"] = "invalid"
	admin.call(t, "POST /database/apply", databaseJSON(params), 403)
	if err := persist.Save(s.db, "database-canary", "before"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("UPDATE sqlite_sequence SET seq=45 WHERE name='jobs'"); err != nil {
		t.Fatal(err)
	}
	snapshot := databaseExport(t, admin)
	admin.call(t, "DELETE /keys/"+api.Key.ID, "", 200)
	newKey, _ := admin.call(t, "POST /keys", `{"name":"current-key","scope":"read"}`, 200)
	var after struct{ Key struct{ ID string } }
	if json.Unmarshal(newKey, &after) != nil || after.Key.ID == "" {
		t.Fatal("no current key")
	}
	if err := persist.Save(s.db, "database-canary", "after"); err != nil {
		t.Fatal(err)
	}
	// Enabling MFA after the snapshot must survive recovery. A token consumed
	// by the recovery itself must not become valid a second time.
	factor := adminFactor{Mode: "enabled", Secret: "JBSWY3DPEHPK3PXP", LastStep: time.Now().Unix() / 30}
	codes := factor.issueCodes()
	if err := persist.Save(s.db, adminFactorKey, factor); err != nil {
		t.Fatal(err)
	}
	restored := reopenPrimary(t, s, admin, "sqlite", snapshot, codes[0])
	var canary string
	var seq int64
	if err := persist.Load(restored.db, "database-canary", &canary); err != nil || canary != "before" {
		t.Fatal("snapshot not restored", err, canary)
	}
	if err := restored.db.QueryRow("SELECT seq FROM sqlite_sequence WHERE name='jobs'").Scan(&seq); err != nil || seq != 45 {
		t.Fatal("counter", err, seq)
	}
	var kept string
	var count int
	if err := restored.db.QueryRow("SELECT count(*),min(id) FROM api_keys").Scan(&count, &kept); err != nil || count != 1 || kept != after.Key.ID {
		t.Fatal("restoration did not retain the current API access list", err)
	}
	stale := testConsole(t, restored)
	stale.cookie = admin.cookie
	stale.call(t, "GET /database/job", "", 401)
	stale.call(t, "POST /login", factorCredentials(codes[0]), 403)
	stale.call(t, "POST /login", factorCredentials(codes[1]), 200)
	if err := restored.Close(); err != nil {
		t.Fatal(err)
	}
	// Recover into an isolated empty directory even after the original panel
	// and its managed primary are no longer available.
	dir := t.TempDir()
	from := filepath.Join(t.TempDir(), "portable.age")
	if err := os.WriteFile(from, snapshot, 0600); err != nil {
		t.Fatal(err)
	}
	sum := fmt.Sprintf("%x", sha256.Sum256(snapshot))
	for _, tc := range [][3]string{
		{switchSecret, strings.Repeat("0", 64), s.fingerprint},
		{switchSecret + "bad", sum, s.fingerprint},
		{switchSecret, sum, strings.Repeat("0", 64)},
	} {
		if _, err := RestorePrimary(t.Context(), from, dir, tc[0], tc[1], tc[2], "", ""); err == nil {
			t.Fatal("accepted invalid offline recovery")
		}
		if _, err := os.Stat(filepath.Join(dir, "controller.db")); !os.IsNotExist(err) {
			t.Fatal("published invalid snapshot")
		}
	}
	if rev, err := RestorePrimary(t.Context(), from, dir, switchSecret, sum, s.fingerprint, "", ""); err != nil || rev != 1 {
		t.Fatal(rev, err)
	}
	fresh, err := Open(Options{DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	if fresh.fingerprint != s.fingerprint {
		t.Fatal("offline identity")
	}
	testConsole(t, fresh).login(t)
}

func TestDatabaseSwitchDocker(t *testing.T) {
	key := os.Getenv("HOPAXIS_SWITCH_FIXTURE")
	if !regexp.MustCompile("^[0-9a-f]{40}$").MatchString(key) {
		t.Skip("requires disposable loopback MySQL 8.4 and PostgreSQL 17 databases")
	}
	selectFixtureStore(t)
	s, _ := fixture(t)
	dir := s.options.DataDir
	profiles := filepath.Join(dir, "database-targets")
	if err := os.Mkdir(profiles, 0700); err != nil {
		t.Fatal(err)
	}
	for _, driver := range []string{"mysql", "postgres"} {
		port := os.Getenv("HOPAXIS_SWITCH_" + strings.ToUpper(driver))
		if !regexp.MustCompile("^[0-9]{4,5}$").MatchString(port) {
			t.Fatal("invalid loopback port")
		}
		dsn := "root:" + key + "@tcp(127.0.0.1:" + port + ")/hopaxis_switch?timeout=5s"
		if driver == "postgres" {
			dsn = "postgres://hopaxis_test:" + key + "@127.0.0.1:" + port + "/hopaxis_switch?sslmode=disable&connect_timeout=5"
		}
		for prefix, connection := range map[string]string{"lab": dsn, "reverse": strings.Replace(dsn, "hopaxis_switch", "hopaxis_reverse", 1)} {
			if err := os.WriteFile(filepath.Join(profiles, prefix+"."+driver+".dsn"), []byte(connection), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, a := range [][]any{{"z", "z@host", []byte{0xff, 0}, "z-ref", nil, int64(1)}, {"a", "a@host", []byte{}, "a-ref", "z", int64(9007199254740993)}} {
		if _, err := s.db.Exec("INSERT INTO commerce_accounts(id,email,password,enabled,invite,sponsor,created) VALUES(?,?,?,1,?,?,?)", a...); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.db.Exec("UPDATE sqlite_sequence SET seq=45 WHERE name='jobs'"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("INSERT INTO commerce_sessions(digest,account,expires) VALUES(?,?,?)", "test-session", "a", time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	primary := testConsole(t, s).login(t)
	primary.call(t, "POST /keys", `{"name":"multi-engine","scope":"read"}`, 200)
	keepSession := true
	if err := persist.Save(s.db, "canary", "multi-engine"); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"lab.mysql.dsn", "lab.postgres.dsn", "sqlite", "reverse.postgres.dsn", "reverse.mysql.dsn", "sqlite"} {
		var backup []byte
		admin := testConsole(t, s).login(t)
		health, _ := admin.call(t, "GET /database/health", "", 200)
		if bytes.Contains(health, []byte(key)) || !bytes.Contains(health, []byte(`"code":"ok"`)) {
			t.Fatal("credential leaked or unhealthy writer")
		}
		if s.db.External() {
			p, _, _ := s.db.Primary()
			b, _ := admin.call(t, "POST /database/test", databaseJSON(map[string]any{"action": "copy", "target": p.Name}), 409)
			if !bytes.Contains(b, []byte("writer")) {
				t.Fatal(string(b))
			}
			if target == "sqlite" {
				backup = databaseExport(t, admin)
			}
		}
		if target == "reverse.postgres.dsn" {
			backup = databaseExport(t, admin)
		}
		t.Log("switch", target)
		s = reopenPrimary(t, s, admin, target, backup)
		if len(backup) > 0 {
			keepSession = false
		}
		keys, err := list[spec.APIKey](s.db, "SELECT body FROM api_keys ORDER BY rowid DESC")
		if err != nil || len(keys) != 1 || keys[0].Name != "multi-engine" {
			t.Fatal("current API key list changed", target, err)
		}
		var account string
		err = s.db.QueryRow("SELECT a.id FROM commerce_sessions s JOIN commerce_accounts a ON a.id=s.account WHERE s.digest=? AND s.expires>? AND a.enabled=1", "test-session", time.Now().Unix()).Scan(&account)
		if keepSession && (err != nil || account != "a") || !keepSession && err != sql.ErrNoRows {
			t.Fatal("unexpected portal session state", target, err)
		}
		var value string
		if err := persist.Load(s.db, "canary", &value); err != nil || value != "multi-engine" {
			t.Fatal("canary", err)
		}
	}
	var seq, created int64
	if err := s.db.QueryRow("SELECT seq FROM sqlite_sequence WHERE name='jobs'").Scan(&seq); err != nil || seq != 45 {
		t.Fatal("counter", err, seq)
	}
	if err := s.db.QueryRow("SELECT created FROM commerce_accounts WHERE id='a'").Scan(&created); err != nil || created != 9007199254740993 {
		t.Fatal("64-bit values", err, created)
	}
	admin := testConsole(t, s).login(t)
	for _, driver := range []string{"mysql", "postgres"} {
		body, _ := admin.call(t, "POST /database/test", databaseJSON(map[string]any{"action": "copy", "target": "lab." + driver + ".dsn"}), 409)
		if !bytes.Contains(body, []byte("nonempty")) || bytes.Contains(body, []byte(key)) {
			t.Fatal("nonempty target check", string(body))
		}
		// An old controller starting with an independent data directory
		// must not adopt the retired source even after its write lock is gone.
		t.Run("retired-"+driver, func(t *testing.T) {
			t.Setenv("HOPAXIS_DB_DRIVER", driver)
			t.Setenv("HOPAXIS_DB_DSN_FILE", filepath.Join(profiles, "lab."+driver+".dsn"))
			if stale, err := Open(Options{DataDir: t.TempDir(), Password: switchPassword}); err == nil {
				stale.Close()
				t.Fatal("retired native database was writable")
			} else if !strings.Contains(err.Error(), "非空") {
				t.Fatal("wrong retirement guard", err)
			}
		})
	}

	t.Run("environment-bound-source", func(t *testing.T) {
		old := filepath.Join(profiles, "lab.mysql.dsn")
		dsn, err := os.ReadFile(old)
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(t.TempDir(), "initial.dsn")
		if err = os.WriteFile(file, bytes.Replace(dsn, []byte("hopaxis_switch"), []byte("hopaxis_initial"), 1), 0600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("HOPAXIS_DB_DRIVER", "mysql")
		t.Setenv("HOPAXIS_DB_DSN_FILE", file)
		src, _ := fixture(t)
		local := reopenPrimary(t, src, testConsole(t, src).login(t), "sqlite", nil)
		dir := local.options.DataDir
		if local.db.External() || persist.ExternalController(dir) {
			t.Fatal("old environment overrode approved target")
		}
		if err = local.Close(); err != nil {
			t.Fatal(err)
		}
		t.Setenv("HOPAXIS_DB_DSN_FILE", old)
		if stale, e := Open(Options{DataDir: dir}); e == nil {
			stale.Close()
			t.Fatal("unexpected environment accepted")
		}
		t.Setenv("HOPAXIS_DB_DRIVER", "")
		t.Setenv("HOPAXIS_DB_DSN_FILE", "")
		restarted, e := Open(Options{DataDir: dir})
		if e != nil {
			t.Fatal(e)
		}
		defer restarted.Close()
		if restarted.fingerprint != local.fingerprint {
			t.Fatal("lost identity after clearing old environment")
		}
	})
}

func TestDatabaseSwitchInterrupted(t *testing.T) {
	selectFixtureStore(t)
	s, _ := fixture(t)
	s.DatabaseRestart()
	admin := testConsole(t, s).login(t)
	j := databaseApprove(t, admin, "copy", "sqlite", nil)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	dir := s.options.DataDir
	path := filepath.Join(dir, "controller.db")
	raw, err := os.ReadFile(path + ".switch")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(switchPassword)) {
		t.Fatal("secret in journal")
	}
	if err = os.WriteFile(path+".switch", []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if db, err := Open(Options{DataDir: dir}); err == nil {
		db.Close()
		t.Fatal("opened writer behind damaged journal")
	}
	if err = os.WriteFile(path+".switch", raw, 0600); err != nil {
		t.Fatal(err)
	}
	// Simulate a crash after both SQLite renames, before publishing the binding.
	stage := filepath.Join(dir, "database-history", j.ID)
	if err = os.Rename(path, filepath.Join(stage, "old.db")); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(filepath.Join(stage, "next.db"), path); err != nil {
		t.Fatal(err)
	}
	next, err := Open(Options{DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if p, job, err := next.db.Primary(); err != nil || p.Driver != "sqlite" || j.ID != job || next.fingerprint != s.fingerprint {
		t.Fatalf("recovery drift %v %v %v", p, job, err)
	}
	if _, err = next.db.Exec("DELETE FROM kv WHERE k='auth'"); err != nil {
		t.Fatal(err)
	}
	if err = next.Close(); err != nil {
		t.Fatal(err)
	}
	if db, err := Open(Options{DataDir: dir, Password: switchPassword}); err == nil {
		db.Close()
		t.Fatal("provisioned new identity in a damaged primary")
	}
	// Substituting the old SQLite file must not silently roll back identity.
	if err = os.Rename(filepath.Join(stage, "old.db"), path); err != nil {
		t.Fatal(err)
	}
	if db, err := Open(Options{DataDir: dir}); err == nil {
		db.Close()
		t.Fatal("accepted stale SQLite primary")
	}
}

func TestDatabaseSwitchFailureResumesSource(t *testing.T) {
	selectFixtureStore(t)
	s, _ := fixture(t)
	restart := s.DatabaseRestart()
	admin := testConsole(t, s).login(t)
	// This worker must be able to acquire one final handoff read lease after
	// cancellation, like a DNS lookup finishing during a switch.
	ctx := s.remote.context
	s.workers.Go(func() { <-ctx.Done(); s.handoff.gate.RLock(); s.handoff.gate.RUnlock() })
	if _, err := s.db.Exec("CREATE TABLE unreviewed(id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	b, _ := admin.call(t, "POST /database/test", `{"action":"copy","target":"sqlite"}`, 200)
	var ticket struct{ Ticket string }
	if json.Unmarshal(b, &ticket) != nil || ticket.Ticket == "" {
		t.Fatal(string(b))
	}
	payload := databaseJSON(map[string]any{"action": "copy", "ticket": ticket.Ticket, "target": "sqlite", "password": switchPassword, "confirm": true})
	admin.call(t, "POST /database/apply", payload, 200)
	limit := time.Now().Add(12 * time.Second)
	for {
		b, _ = admin.call(t, "GET /database/job", "", 200)
		var j databaseJob
		if json.Unmarshal(b, &j) != nil {
			t.Fatal(string(b))
		}
		if j.Phase == "failed" {
			break
		}
		if time.Now().After(limit) {
			t.Fatal("worker drain blocked")
		}
		time.Sleep(20 * time.Millisecond)
	}
	select {
	case <-restart:
		t.Fatal("unexpected restart")
	default:
	}
	admin.call(t, "POST /database/apply", payload, 409)
	admin.call(t, "GET /state", "", 200)
	if err := persist.Save(s.db, "still-running", true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(s.options.DataDir, "controller.db.switch")); !os.IsNotExist(err) {
		t.Fatal("unexpected journal")
	}
}

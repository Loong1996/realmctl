package upgrade

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"realmctl/internal/model"
)

func file(t *testing.T, p, b string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(b), 0700); err != nil {
		t.Fatal(err)
	}
}
func image(v string) Image { return Image{Version: v, Hash: Digest([]byte(v))} }
func fixture(t *testing.T) (transaction, Request) {
	t.Helper()
	root := t.TempDir()
	tx := transaction{root: root,
		version: func(ctx context.Context, path string) (string, error) { v, e := os.ReadFile(path); return string(v), e },
		healthy: func(context.Context, string) error { return nil },
		restart: func(context.Context, string) error { return nil },
	}
	if err := os.Mkdir(tx.path("."), 0700); err != nil {
		t.Fatal(err)
	}
	tx.stage = t.TempDir()
	req := Request{ID: model.NewToken(), Action: Upgrade, Server: Digest([]byte("b")), From: image("v0.2.0"), To: image("v0.3.0")}
	file(t, tx.program(), req.From.Version)
	file(t, filepath.Join(tx.stage, "candidate"), req.To.Version)
	return tx, req
}

func TestUpgradeThenManualRollbackKeepsUserData(t *testing.T) {
	tx, req := fixture(t)
	file(t, filepath.Join(tx.root, "settings"), "untouched")
	if got := tx.execute(context.Background(), req); got.State != "succeeded" || !matches(tx.program(), req.To) || !tx.backup(previous).Matches(req.To) {
		t.Fatal(got)
	}
	tx.stage = t.TempDir()
	req.From, req.To, req.Action = req.To, req.From, Rollback
	tx.healthy = func(context.Context, string) error { return errors.New("deliberately offline") }
	if got := tx.execute(context.Background(), req); got.State != "succeeded" || !matches(tx.program(), req.To) {
		t.Fatal(got)
	}
	if b, err := os.ReadFile(filepath.Join(tx.root, "settings")); err != nil || string(b) != "untouched" {
		t.Fatal("data changed")
	}
	if paths, _ := filepath.Glob(tx.path("image-*")); len(paths) != 0 {
		t.Fatal(paths)
	}
}
func TestFailedUpgradeKeepsPreviousRollback(t *testing.T) {
	tx, r := fixture(t)
	if got := tx.execute(context.Background(), r); got.State != "succeeded" {
		t.Fatal(got)
	}
	tx.stage = t.TempDir()
	r.From, r.To = r.To, image("v0.4.0")
	file(t, filepath.Join(tx.stage, "candidate"), r.To.Version)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tx.restart = func(c context.Context, v string) error {
		if v == r.To.Version {
			cancel()
			return errors.New("bad build")
		}
		if c.Err() != nil || v != r.From.Version {
			t.Fatal("recovery inherited canceled context")
		}
		return nil
	}
	got := tx.execute(ctx, r)
	if got.State != "rolled_back" || !got.Valid(r.ID) || !matches(tx.program(), r.From) || !tx.backup(previous).Matches(r.From) {
		t.Fatal(got)
	}
	paths, _ := filepath.Glob(tx.path("image-*"))
	if len(paths) != 1 || !matches(paths[0], image("v0.2.0")) {
		t.Fatal(paths)
	}
}
func TestCannotSwitchUnverifiedOrChangedBuild(t *testing.T) {
	for _, tc := range []string{"changed", "bad hash", "symlink", "version", "offline", "downgrade", "missing backup", "swapped", "same", "rollback failure"} {
		t.Run(tc, func(t *testing.T) {
			tx, r := fixture(t)
			original := r.From
			called := 0
			tx.restart = func(context.Context, string) error { called++; return errors.New("failed") }
			want := "failed"
			path := filepath.Join(tx.stage, "candidate")
			switch tc {
			case "changed":
				r.From = image("v0.1.0")
			case "bad hash":
				file(t, path, "unexpected program")
			case "symlink":
				if err := os.Rename(path, path+".orig"); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(path+".orig", path); err != nil {
					t.Fatal(err)
				}
			case "version":
				tx.version = func(context.Context, string) (string, error) { return "unverified", nil }
			case "offline":
				tx.healthy = func(context.Context, string) error { return errors.New("offline") }
			case "downgrade":
				r.To = image("v0.1.2")
				file(t, path, r.To.Version)
			case "missing backup":
				r.Action = Rollback
			case "swapped":
				tx.healthy = func(context.Context, string) error {
					original = image("v0.8.0")
					file(t, tx.program(), original.Version)
					return nil
				}
			case "same":
				r.To = r.From
				want = "unchanged"
			case "rollback failure":
				want = "rollback_failed"
			}
			out := tx.execute(context.Background(), r)
			if out.State != want || !out.Valid(r.ID) || !matches(tx.program(), original) || (called > 0) != (tc == "rollback failure") {
				t.Fatal(out, called)
			}
		})
	}
}

func TestInterruptedUpdateCanOnlyRecoverBoundBackup(t *testing.T) {
	tx, r := fixture(t)
	if err := tx.save(r); err != nil {
		t.Fatal(err)
	}
	if err := tx.swap(filepath.Join(tx.stage, "candidate"), r.To); err != nil {
		t.Fatal(err)
	}
	tx.stage = t.TempDir()
	r.From, r.To = r.To, image("v0.4.0")
	file(t, filepath.Join(tx.stage, "candidate"), r.To.Version)
	if got := tx.execute(context.Background(), r); got.State != "failed" || !matches(tx.program(), r.From) {
		t.Fatal(got)
	}
	r.Action, r.To = Rollback, image("v0.2.0")
	if got := tx.execute(context.Background(), r); got.State != "succeeded" || !matches(tx.program(), r.To) {
		t.Fatal(got)
	}
}

func (o overview) check(version string, rules []model.Rule) error {
	return o.checkAt(version, managedRoot+"/data", rules, false)
}

func TestServiceHealthChecksListenersAndQuota(t *testing.T) {
	ports := 1
	o := overview{Version: "v1", Sync: "now", DataDir: managedRoot + "/data", Ports: &ports, Running: true}
	o.Live.Rules = map[string]struct {
		Listen string `json:"listen"`
	}{"a": {"ready"}, "b": {"paused"}}
	rules := []model.Rule{{ID: "a", Enabled: true}, {ID: "b", Enabled: true}, {ID: "c"}}
	if err := o.check("v1", rules); err != nil {
		t.Fatal(err)
	}
	if o.check("v2", rules) == nil {
		t.Fatal("version not checked")
	}
	o.Reload.Failed = []int{18314}
	if err := o.check("v1", rules); err == nil || !strings.Contains(err.Error(), "18314") {
		t.Fatal(err)
	}
	o.Reload.Failed = nil
	delete(o.Live.Rules, "b")
	if err := o.check("v1", rules); err == nil {
		t.Fatal("missing listener accepted")
	}
	if o.check("v1", nil) == nil {
		t.Fatal("port mismatch accepted")
	}
	o.FirewallError = "not ready"
	if err := o.check("v1", rules[:1]); err == nil || !strings.Contains(err.Error(), "防火墙") {
		t.Fatal(err)
	}
}

func TestProtocol(t *testing.T) {
	if !older("v0.9.1", "v0.10.0") || older("v12.0.0", "v9.2.0") || older("v0.1.0", "dev") {
		t.Fatal("bad version comparison")
	}
	for _, v := range []string{"v0.1.0+dev", "https://invalid/", "v1.0", "../../abc", "latest\n"} {
		if ValidVersion(v) {
			t.Fatal(v)
		}
	}
	id := model.NewToken()
	for _, res := range []Result{{State: "succeeded"}, {ID: id, State: "unknown"}, {ID: id, State: "failed", Problem: "line\nbreak"}, {ID: id, State: "succeeded", Problem: "oops"}} {
		if res.Valid(id) {
			t.Fatal(res)
		}
	}
}

func TestWorkerKeepsOnlyRecentResultsAndDoesNotAcceptDirectExecution(t *testing.T) {
	if err := RunWorker(); err == nil {
		t.Fatal("invoked outside managed directory")
	}
	base := t.TempDir()
	for i := 0; i < 12; i++ {
		file(t, filepath.Join(base, model.NewToken()+".json"), "result")
	}
	file(t, filepath.Join(base, previous), "keep")
	file(t, filepath.Join(base, pending), "keep")
	file(t, filepath.Join(base, "unrelated.json"), "untouched")
	pruneResults(base)
	entries, err := os.ReadDir(base)
	if err != nil || len(entries) != 10 {
		t.Fatal(len(entries), err)
	}
	for _, p := range []string{previous, pending, "unrelated.json"} {
		if _, err = os.Stat(filepath.Join(base, p)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHealthWindowKeepsLastCompletedProbe(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	conflict := errors.New("port conflict")
	count := 0
	err := waitStable(ctx, 0, time.Second, func() (int, error) {
		count++
		if count == 1 {
			return 0, conflict
		}
		cancel()
		return 0, errors.New("process check interrupted")
	})
	if !errors.Is(err, conflict) {
		t.Fatal(err)
	}
	count = 0
	err = waitStable(context.Background(), 0, 0, func() (int, error) {
		count++
		return min(count, 2), nil
	})
	if count != 3 || err != nil {
		t.Fatal("PID change did not reset window", count, err)
	}
}

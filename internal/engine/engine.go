package engine

import (
	"context"
	"sync"

	"realmctl/internal/firewall"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/supervise"
)

type LookupFunc func(ctx context.Context, host string, servers []string) ([]string, error)

type ApplyFunc func(ctx context.Context, plan firewall.Plan, backend, dataDir string) firewall.Status

type Store interface {
	Dir() string
	Snapshot() model.State
	Update(func(*model.State) error) error
}

type Runner interface {
	Reconcile(spec supervise.RunSpec) supervise.RunStatus
	Stop()
}

type Engine struct {
	DataDir string
	ExeDir  string
	Store   Store
	Lookup  LookupFunc
	Runner  Runner
	Apply   ApplyFunc

	mu     sync.Mutex
	status Status
	memo   memo
}

type Status struct {
	RealmRunning    bool
	RealmPID        int
	RealmBin        string
	RealmBinOK      bool
	ConfigPath      string
	LastSync        string
	FirewallBackend string
	FirewallError   string
	FirewallDetail  string
	RealmError      string
	DataDir         string
}

type memo struct {
	realmErr string
	fwErr    string
	fwSig    string
}

type Result struct {
	RealmRestarted  bool     `json:"realm_restarted"`
	FirewallApplied bool     `json:"firewall_applied"`
	FirewallError   string   `json:"firewall_error"`
	RealmError      string   `json:"realm_error"`
	Warnings        []string `json:"warnings"`
}

func New(dataDir, exeDir string, st Store, lookup LookupFunc, run Runner) *Engine {
	if run == nil {
		run = supervise.New()
	}
	if lookup == nil {
		lookup = func(context.Context, string, []string) ([]string, error) { return nil, nil }
	}
	return &Engine{
		DataDir: dataDir,
		ExeDir:  exeDir,
		Store:   st,
		Lookup:  lookup,
		Runner:  run,
		Apply:   firewall.Apply,
	}
}

func (e *Engine) ForceSync(ctx context.Context) Result {
	e.mu.Lock()
	e.memo.fwSig = ""
	e.mu.Unlock()
	return e.Sync(ctx)
}

func (e *Engine) Status() Status {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := e.status
	out.DataDir = e.DataDir
	return out
}

func (e *Engine) StopRealm() {
	if e.Runner != nil {
		e.Runner.Stop()
	}
}

func (e *Engine) AddRule(in ops.RuleIn) (model.Rule, error) {
	var out model.Rule
	err := e.Store.Update(func(st *model.State) error {
		rule, err := ops.AddRule(st, in)
		out = rule
		return err
	})
	if err != nil {
		return model.Rule{}, err
	}
	e.Sync(context.Background())
	return out, nil
}

func (e *Engine) UpdateRule(id string, in ops.RuleIn) (model.Rule, error) {
	var out model.Rule
	err := e.Store.Update(func(st *model.State) error {
		rule, err := ops.UpdateRule(st, id, in)
		out = rule
		return err
	})
	if err != nil {
		return model.Rule{}, err
	}
	e.Sync(context.Background())
	return out, nil
}

func (e *Engine) DeleteRule(id string) error {
	if err := e.Store.Update(func(st *model.State) error { return ops.DeleteRule(st, id) }); err != nil {
		return err
	}
	e.Sync(context.Background())
	return nil
}

func (e *Engine) SetRuleEnabled(id string, enabled bool) (model.Rule, error) {
	var out model.Rule
	err := e.Store.Update(func(st *model.State) error {
		rule, err := ops.SetRuleEnabled(st, id, enabled)
		out = rule
		return err
	})
	if err != nil {
		return model.Rule{}, err
	}
	e.Sync(context.Background())
	return out, nil
}

func (e *Engine) AddAllow(in ops.AllowIn) (model.Allow, error) {
	var out model.Allow
	err := e.Store.Update(func(st *model.State) error {
		item, err := ops.AddAllow(st, in)
		out = item
		return err
	})
	if err != nil {
		return model.Allow{}, err
	}
	e.Sync(context.Background())
	return out, nil
}

func (e *Engine) UpdateAllow(id string, in ops.AllowIn) (model.Allow, error) {
	var out model.Allow
	err := e.Store.Update(func(st *model.State) error {
		item, err := ops.UpdateAllow(st, id, in)
		out = item
		return err
	})
	if err != nil {
		return model.Allow{}, err
	}
	e.Sync(context.Background())
	return out, nil
}

func (e *Engine) DeleteAllow(id string) error {
	if err := e.Store.Update(func(st *model.State) error { return ops.DeleteAllow(st, id) }); err != nil {
		return err
	}
	e.Sync(context.Background())
	return nil
}

func (e *Engine) SetAllowEnabled(id string, enabled bool) (model.Allow, error) {
	var out model.Allow
	err := e.Store.Update(func(st *model.State) error {
		item, err := ops.SetAllowEnabled(st, id, enabled)
		out = item
		return err
	})
	if err != nil {
		return model.Allow{}, err
	}
	e.Sync(context.Background())
	return out, nil
}

func (e *Engine) UpdateSettings(in ops.SettingsIn) (bool, error) {
	var restart bool
	err := e.Store.Update(func(st *model.State) error {
		changed, err := ops.UpdateSettings(st, in)
		restart = changed
		return err
	})
	if err != nil {
		return false, err
	}
	e.Sync(context.Background())
	return restart, nil
}

package engine

import (
	"context"
	"reflect"
	"sync"

	"realmctl/internal/firewall"
	"realmctl/internal/meter"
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
	Traffic      *meter.Collector
	suspended    map[string]bool
	retryTraffic bool
	DataDir      string
	ExeDir       string
	Store        Store
	Lookup       LookupFunc
	Runner       Runner
	Apply        ApplyFunc

	mu     sync.Mutex
	status Status
	memo   memo
}

type Status struct {
	PIDs            []int
	PortPIDs        map[int]int
	Reload          Reload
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
	autoSingle bool
	realmErr   string
	realmSig   string
	fwErr      string
	plan       firewall.Plan
	havePlan   bool
}

type Result struct {
	Reload          Reload   `json:"reload"`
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
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.Runner != nil {
		e.Runner.Stop()
	}
	if e.Traffic != nil {
		e.Traffic.Close()
	}
}

func (e *Engine) AddRule(in ops.RuleIn, who ...model.Change) (model.Rule, error) {
	var out model.Rule
	err := e.update(who, func(st *model.State) error {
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

func (e *Engine) UpdateRule(id string, in ops.RuleIn, expected string, who ...model.Change) (model.Rule, error) {
	var out model.Rule
	err := e.update(who, func(st *model.State) error {
		if err := ops.CheckRule(st, id, expected); err != nil {
			return err
		}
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

func (e *Engine) DeleteRule(id, expected string, who ...model.Change) error {
	if err := e.update(who, func(st *model.State) error {
		if err := ops.CheckRule(st, id, expected); err != nil {
			return err
		}
		return ops.DeleteRule(st, id)
	}); err != nil {
		return err
	}
	e.Sync(context.Background())
	return nil
}

func (e *Engine) SetRuleEnabled(id string, enabled bool, who ...model.Change) (model.Rule, error) {
	var out model.Rule
	err := e.update(who, func(st *model.State) error {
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

func (e *Engine) AddAllow(in ops.AllowIn, who ...model.Change) (model.Allow, error) {
	var out model.Allow
	err := e.update(who, func(st *model.State) error {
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

func (e *Engine) UpdateAllow(id string, in ops.AllowIn, expected string, who ...model.Change) (model.Allow, error) {
	var out model.Allow
	err := e.update(who, func(st *model.State) error {
		if err := ops.CheckAllow(st, id, expected); err != nil {
			return err
		}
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

func (e *Engine) DeleteAllow(id, expected string, who ...model.Change) error {
	if err := e.update(who, func(st *model.State) error {
		if err := ops.CheckAllow(st, id, expected); err != nil {
			return err
		}
		return ops.DeleteAllow(st, id)
	}); err != nil {
		return err
	}
	e.Sync(context.Background())
	return nil
}

func (e *Engine) SetAllowEnabled(id string, enabled bool, who ...model.Change) (model.Allow, error) {
	var out model.Allow
	err := e.update(who, func(st *model.State) error {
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

func (e *Engine) UpdateSettings(in ops.SettingsIn, expected string, who ...model.Change) (bool, error) {
	var restart, displayOnly bool
	err := e.update(who, func(st *model.State) error {
		if expected != "" && ops.SettingsRevision(*st) != expected {
			return ops.ErrConflict
		}
		before := st.Settings
		changed, err := ops.UpdateSettings(st, in)
		before.EntryHost, before.PanelHTTPS = st.Settings.EntryHost, st.Settings.PanelHTTPS
		before.Metering, before.Monitor = st.Settings.Metering, st.Settings.Monitor
		displayOnly = (in.EntryHost != nil || in.PanelHTTPS != nil || in.Metering != nil || in.Monitor != nil) && reflect.DeepEqual(before, st.Settings)
		restart = changed
		return err
	})
	if err != nil {
		return false, err
	}
	if !displayOnly {
		e.Sync(context.Background())
	} else if in.Metering != nil {
		e.SampleTraffic(context.Background())
	}
	return restart, nil
}

// ChangeTarget persists all of the machine's mappings in one transaction and
// reconciles the resulting configuration once, even for a large port change.
func (e *Engine) ChangeTarget(change ops.TargetChange, who ...model.Change) (ops.TargetResult, Result, error) {
	var result ops.TargetResult
	err := e.update(who, func(st *model.State) error {
		var err error
		result, err = ops.ChangeTarget(st, change)
		return err
	})
	if err != nil {
		return ops.TargetResult{}, Result{}, err
	}
	return result, e.Sync(context.Background()), nil
}

func (e *Engine) update(who []model.Change, fn func(*model.State) error) error {
	return e.Store.Update(func(st *model.State) error {
		if len(who) > 0 {
			st.Change = who[0]
		}
		return fn(st)
	})
}

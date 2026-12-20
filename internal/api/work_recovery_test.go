package api

import (
	"context"
	"sync"
	"testing"
	"time"

	"realmctl/internal/firewall"
	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/workflow"
)

func TestReceiptRecoveryAfterLostReply(t *testing.T) {
	for _, lost := range []bool{true, false} {
		name := "before-send"
		if lost {
			name = "after-write"
		}
		t.Run(name, func(t *testing.T) {
			n := newNode(t)
			appProfile(t, n, "local", inventory("edge.example.org"))
			c := newClient(n, scopedGrant("local"))
			in := singleRequest(21001)
			row := submitTicket(t, c, "changes", in, planned(t, c, "changes", in, 200), integration.Random(12), 202)
			s := n.api
			j, e := s.flows.Change(row.ID, row.Revision, time.Now().UTC(), func(j *workflow.Job) error {
				j.Status = "executing"
				j.Plan.Steps[0].State = "sending"
				j.Plan.Steps[0].Transaction = integration.Random(16)
				return nil
			})
			if e != nil {
				t.Fatal(e)
			}
			step := j.Plan.Steps[0]
			if lost {
				if _, code := s.commitRules(context.Background(), ruleTransaction{ID: step.Transaction, Batch: step.Batch}, step.Revision, model.Change{}); code != 200 {
					t.Fatal(code)
				}
			}
			count := n.syncs.Load()
			s.flows = workflow.Open(s.Engine.DataDir)
			if lost {
				execute(t, n, j.ID, "verify", "success")
				if len(s.flows.Read().Owners) != 1 {
					t.Fatal("did not recover binding")
				}
			} else {
				got := execute(t, n, j.ID, "verify", "outcome_unknown")
				owner(n).request("POST", "/api/work/requests/"+j.ID+"/recover", map[string]any{"action": "continue", "confirm": true}, `"`+got.Revision+`"`, "", 409)
				if _, err := s.flows.Clean(time.Now().Add(40*24*time.Hour), true); err != nil {
					t.Fatal(err)
				}
				if _, err := s.flows.Get(j.ID); err != nil {
					t.Fatal("lost uncertain intent")
				}
			}
			if n.syncs.Load() != count {
				t.Fatal("recovery sent an additional command")
			}
		})
	}
}

func TestMidflightDisconnectAndConditionalRollback(t *testing.T) {
	for _, mode := range []string{"continue", "undo", "protect"} {
		t.Run(mode, func(t *testing.T) {
			l := newLab(t, "direct")
			in := workflow.Intent{Paths: []workflow.PathEdit{hopPath(l.edgeID, l.relayID, "p", 21001, 30001)}}
			row := submitTicket(t, l.client, "paths", in, planned(t, l.client, "paths", in, 200), integration.Random(14), 202)
			prior := l.ix.api.Engine.Apply
			once := true
			l.ix.api.Engine.Apply = func(ctx context.Context, plan firewall.Plan, backend, dir string) firewall.Status {
				if once {
					once = false
					l.second.api.Peers.Close()
				}
				return prior(ctx, plan, backend, dir)
			}
			j := execute(t, l.hub, row.ID, "start", "partial")
			if j.Plan.Steps[0].State != "verified" || j.Plan.Steps[1].Transaction != "" || len(l.ix.api.Engine.Store.Snapshot().Rules) != 1 || len(l.second.api.Engine.Store.Snapshot().Rules) != 0 {
				t.Fatal(j.Reason)
			}
			l.hub.api.flows = workflow.Open(l.hub.api.Engine.DataDir)
			if mode == "continue" {
				if err := l.second.api.Peers.Start(); err != nil {
					t.Fatal(err)
				}
				count := l.ix.syncs.Load()
				owner(l.hub).request("POST", "/api/work/requests/"+j.ID+"/recover", map[string]any{"action": "continue", "confirm": true}, `"`+j.Revision+`"`, "", 202)
				execute(t, l.hub, row.ID, "continue", "success")
				if l.ix.syncs.Load() != count || len(l.second.api.Engine.Store.Snapshot().Rules) != 1 {
					t.Fatal("resume replayed the completed step")
				}
				return
			}
			if mode == "protect" {
				if err := l.ix.api.Engine.Store.Update(func(st *model.State) error { st.Rules[0].Remark = "change by administrator"; return nil }); err != nil {
					t.Fatal(err)
				}
			}
			owner(l.hub).request("POST", "/api/work/requests/"+j.ID+"/recover", map[string]any{"action": "rollback", "confirm": true}, `"`+j.Revision+`"`, "", 202)
			if mode == "undo" {
				execute(t, l.hub, j.ID, "rollback", "rolled_back")
				if len(l.ix.api.Engine.Store.Snapshot().Rules) != 0 {
					t.Fatal("orphaned generated rule")
				}
			} else {
				execute(t, l.hub, j.ID, "rollback", "rollback_failed")
				if l.ix.api.Engine.Store.Snapshot().Rules[0].Remark != "change by administrator" {
					t.Fatal("subsequent change lost")
				}
			}
		})
	}
}
func TestWorkerRestartAndStop(t *testing.T) {
	n := newNode(t)
	appProfile(t, n, "local", inventory("edge.example.org"))
	c := newClient(n, scopedGrant("local"))
	in := singleRequest(21002)
	r := submitTicket(t, c, "changes", in, planned(t, c, "changes", in, 200), integration.Random(12), 202)
	n.api.flows = workflow.Open(n.api.Engine.DataDir)
	for run := 0; run < 2; run++ {
		ctx, stop := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { defer close(done); n.api.workLoop(ctx) }()
		expiry := time.Now().Add(4 * time.Second)
		for time.Now().Before(expiry) {
			j, _ := n.api.flows.Get(r.ID)
			if j.Status == "success" {
				break
			}
			time.Sleep(time.Millisecond * 5)
		}
		stop()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("worker leak")
		}
		if n.syncs.Load() != 1 || len(n.api.Engine.Store.Snapshot().Rules) != 1 {
			t.Fatal("wrong number of executions")
		}
	}
}

func TestWorkerContinuesOnIndependentServer(t *testing.T) {
	l := newLab(t, "direct")
	hub := l.hub
	appProfile(t, hub, "local", inventory("fast.example.org"))
	fast := newClient(hub, scopedGrant("local"))
	slowBody := singleRequest(30190)
	slowBody.Rules[0].Server = l.relayID
	one := submitTicket(t, l.client, "changes", slowBody, planned(t, l.client, "changes", slowBody, 200), integration.Random(12), 202)
	blocked, unblock := make(chan struct{}), make(chan struct{})
	var once sync.Once
	prior := l.ix.api.Engine.Apply
	l.ix.api.Engine.Apply = func(ctx context.Context, p firewall.Plan, backend, dir string) firewall.Status {
		once.Do(func() { close(blocked); <-unblock })
		return prior(ctx, p, backend, dir)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); hub.api.workLoop(ctx) }()
	defer func() {
		select {
		case <-unblock:
		default:
			close(unblock)
		}
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("worker did not stop")
		}
	}()
	select {
	case <-blocked:
	case <-time.After(5 * time.Second):
		t.Fatal("device was never called")
	}
	body := singleRequest(21090)
	two := submitTicket(t, fast, "changes", body, planned(t, fast, "changes", body, 200), integration.Random(12), 202)
	wait := func(id string) {
		t.Helper()
		end := time.Now().Add(6 * time.Second)
		for time.Now().Before(end) {
			j, e := hub.api.flows.Get(id)
			if e != nil {
				t.Fatal(e)
			}
			if j.Status == "success" {
				return
			}
			if !j.Active() {
				t.Fatal(j.Status, j.Reason)
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("blocked by unrelated device")
	}
	wait(two.ID)
	row, _ := hub.api.flows.Get(one.ID)
	if row.Status != "executing" {
		t.Fatal(row.Status)
	}
	close(unblock)
	wait(one.ID)
}

func TestDeviceLocksDoNotLeakCancelledWaiters(t *testing.T) {
	var guard workLocks
	release, ok := guard.acquire(context.Background(), "b", "a", "b")
	if !ok {
		t.Fatal("first claim")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, ok := guard.acquire(ctx, "0", "b"); ok {
		t.Fatal("cancelled context acquired")
	}
	other, ok := guard.acquire(context.Background(), "0")
	if !ok {
		t.Fatal("blocked unrelated node")
	}
	release()
	other()
	if len(guard.slots) != 0 {
		t.Fatal("retained lock slots")
	}
}

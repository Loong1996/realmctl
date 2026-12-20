package meter

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"
)

// Each ledger binds absolute counter offsets to the rules and target names
// that owned the packets. It is written in the same checkpoint as the totals.
type ledger struct {
	Slots map[string]slot   `json:"slots"`
	Last  map[string]uint64 `json:"last"`
}

func newLedger() *ledger { return &ledger{Slots: map[string]slot{}, Last: map[string]uint64{}} }

func kernelFor(name string) (kernel, int) {
	switch name {
	case "iptables4":
		return iptDriver{}, 4
	case "iptables6":
		return iptDriver{}, 6
	}
	return nftDriver{}, 0
}
func bucket(kind, ref string) string {
	switch kind {
	case "server":
		return "@server"
	case "target":
		return "@target/" + ref
	case "port":
		return "@port/" + ref
	case "rule":
		return ref
	}
	return ""
}
func leg(id string, upstream bool) string {
	if upstream {
		return ">" + id
	}
	return id
}
func (s slot) keys() []string {
	ids := []string{bucket("server", "")}
	if s.Rule != "" {
		ids = append(ids, s.Rule, fmt.Sprintf("@port/%d", s.Port))
	}
	if s.Target != "" {
		ids = append(ids, bucket("target", s.Target))
	}
	if s.Upstream {
		for i := range ids {
			ids[i] = leg(ids[i], true)
		}
	}
	return ids
}
func (c *Collector) credit(now time.Time, id string, delta Bytes) {
	if delta != (Bytes{}) {
		c.pending[id] = c.pending[id].add(delta)
	}
	c.increments[id] = c.increments[id].add(delta)
	c.record(now, id, delta, true)
}
func (c *Collector) collect(now time.Time, l *ledger, r reading) {
	for key, s := range l.Slots {
		var change Bytes
		for _, d := range []string{"rx", "tx"} {
			name := d + key
			cur, ok := r.raw[name]
			if !ok {
				delete(l.Last, name)
				continue
			}
			old := l.Last[name]
			l.Last[name] = cur
			if cur < old {
				// A reset loses the old tail but subsequent increments belong
				// to the new counter. Never subtract unsigned values blindly.
				old = 0
				c.kernelGap = true
				c.addProblem("系统计数器已重置，部分流量可能缺失")
			}
			if d == "rx" {
				change.RX = cur - old
			} else {
				change.TX = cur - old
			}
		}
		for _, id := range s.keys() {
			c.credit(now, id, change)
		}
	}
}
func matches(r reading, slots map[string]slot) bool {
	if !r.ready || len(r.raw) != len(slots)*2 {
		return false
	}
	for key := range slots {
		if _, ok := r.raw["rx"+key]; !ok || r.refs["rx"+key] != 1 {
			return false
		}
		if _, ok := r.raw["tx"+key]; !ok || r.refs["tx"+key] != 1 {
			return false
		}
	}
	return true
}

func (c *Collector) syncKernel(ctx context.Context, now time.Time, name string, want map[string]slot) error {
	k, fam := kernelFor(name)
	l := c.data.Kernels[name]
	before, err := k.read(ctx, fam)
	if err != nil {
		delete(c.installed, name)
		return err
	}
	if l == nil {
		// Check support for the match and named-counter syntax before
		// creating a ledger. Old nft versions may only support list tables.
		if name == "nft" && len(want) > 0 {
			if _, err = command(ctx, "nft", nftProgram(want, before), "-c", "-f", "-"); err != nil {
				return err
			}
		}
		l = newLedger()
		c.data.Kernels[name] = l
	}
	if len(l.Last) > 0 && len(want) > 0 && !matches(before, l.Slots) {
		c.kernelGap = true
		c.addProblem("系统计量规则发生变化，已尝试修复，期间可能漏计")
	}
	c.collect(now, l, before)
	if c.installed[name] && matches(before, want) && reflect.DeepEqual(l.Slots, want) {
		return nil
	}
	delete(c.installed, name)
	// Save the union before changing hooks. Both sides of a crash during
	// replacement are then recoverable; the raw offset is replayed only once.
	for key, v := range want {
		if _, known := l.Slots[key]; !known {
			for _, d := range []string{"rx", "tx"} {
				l.Last[d+key] = before.raw[d+key]
			}
		}
		l.Slots[key] = v
	}
	if err = c.persist(); err != nil {
		return err
	}
	if err = k.replace(ctx, fam, want, before); err != nil {
		return err
	}
	after, err := k.read(ctx, fam)
	if err != nil {
		return err
	}
	// Old objects are now detached. Include packets that arrived while the
	// kernel transaction was being prepared before removing those counters.
	c.collect(now, l, after)
	if err = c.persist(); err != nil {
		return err
	}
	c.reconfigured = true
	if err = k.prune(ctx, fam, want, after); err != nil {
		return err
	}
	for key := range l.Slots {
		if _, ok := want[key]; !ok {
			delete(l.Slots, key)
			delete(l.Last, "rx"+key)
			delete(l.Last, "tx"+key)
		}
	}
	if len(want) == 0 {
		delete(c.data.Kernels, name)
		return nil
	}
	for key := range l.Slots {
		if _, ok := after.raw["rx"+key]; !ok || after.refs["rx"+key] != 1 {
			return errors.New("接收计数器缺失")
		}
		if _, ok := after.raw["tx"+key]; !ok || after.refs["tx"+key] != 1 {
			return errors.New("发送计数器缺失")
		}
	}
	if !after.ready {
		return errors.New("计量链不可用")
	}
	c.installed[name] = true
	return nil
}

func splitPlan(backend string, desired map[string]slot) map[string]map[string]slot {
	out := map[string]map[string]slot{}
	for key, v := range desired {
		name := backend
		if backend == "iptables" {
			name += fmt.Sprint(v.Family)
		}
		if out[name] == nil {
			out[name] = map[string]slot{}
		}
		out[name][key] = v
	}
	return out
}
func (c *Collector) reconcile(ctx context.Context, now time.Time, backend string, desired map[string]slot) error {
	groups := splitPlan(backend, desired)
	for _, name := range sortedKeys(c.data.Kernels) {
		if groups[name] != nil {
			continue
		}
		if err := c.syncKernel(ctx, now, name, nil); err != nil {
			return fmt.Errorf("结算旧 %s 计量表失败，%w", name, err)
		}
	}
	for _, name := range sortedKeys(groups) {
		if err := c.syncKernel(ctx, now, name, groups[name]); err != nil {
			return fmt.Errorf("%s 计量不可用，%w", name, err)
		}
	}
	return nil
}
func (c *Collector) updateKernel(ctx context.Context, now time.Time, backend string, p plan) bool {
	if c.loadErr || c.failed.Load() {
		return false
	}
	if len(p.slots) == 0 && len(c.data.Kernels) == 0 {
		c.backend = ""
		return false
	}
	auto := backend == "" || backend == "auto"
	if auto {
		backend = c.backend
		if backend == "" {
			for k := range c.data.Kernels {
				if strings.HasPrefix(k, "iptables") {
					backend = "iptables"
				}
			}
			if backend == "" {
				backend = "nft"
			}
		}
	}
	err := c.reconcile(ctx, now, backend, p.slots)
	if err != nil && auto && backend == "nft" && len(p.slots) > 0 && ctx.Err() == nil {
		// A failed initial probe must not prevent a pure iptables host from
		// being metered. Never double-count two working backends in parallel.
		if len(c.data.Kernels) == 0 {
			backend = "iptables"
			err = c.reconcile(ctx, now, backend, p.slots)
		}
	}
	if err != nil {
		c.addProblem("端口流量暂不可用，请检查计量工具和网络管理权限（" + err.Error() + "）")
		return false
	}
	c.backend = backend
	if len(p.slots) == 0 {
		c.backend = ""
		return false
	}
	return true
}

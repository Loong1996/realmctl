package meter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

const table = "realmctl_meter"

var validCounter = regexp.MustCompile(`^(rx|tx)[0-9]{1,5}_[a-f0-9]{16}$`)

type reading struct {
	raw   map[string]uint64
	refs  map[string]int
	ready bool
	// Only the iptables driver needs chain metadata.
	chains map[string]bool
	jumps  map[string]bool
}

func emptyReading() reading {
	return reading{raw: map[string]uint64{}, refs: map[string]int{}, chains: map[string]bool{}, jumps: map[string]bool{}}
}

type kernel interface {
	read(context.Context, int) (reading, error)
	replace(context.Context, int, map[string]slot, reading) error
	prune(context.Context, int, map[string]slot, reading) error
}

func command(ctx context.Context, bin, input string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	return cmd.Output()
}

type nftDriver struct{}

func (nftDriver) read(ctx context.Context, _ int) (reading, error) {
	r := emptyReading()
	raw, err := command(ctx, "nft", "", "-j", "list", "table", "inet", table)
	if err != nil {
		if _, probe := command(ctx, "nft", "", "-j", "list", "tables"); probe == nil {
			var exit *exec.ExitError
			if errors.As(err, &exit) && strings.Contains(string(exit.Stderr), "No such file") {
				return r, nil
			}
		}
		return r, err
	}
	r, err = parseCounters(raw)
	if err != nil {
		return r, err
	}
	for name := range r.raw {
		if !validCounter.MatchString(name) {
			delete(r.raw, name)
		}
	}
	return r, nil
}
func parseCounters(raw []byte) (reading, error) {
	var doc struct {
		Entries []struct {
			Counter *struct {
				Name, Table string
				Bytes       uint64
			} `json:"counter"`
			Chain *struct{ Name, Table string } `json:"chain"`
			Rule  *struct {
				Table, Chain string
				Expr         []struct {
					Counter json.RawMessage `json:"counter"`
				} `json:"expr"`
			} `json:"rule"`
		} `json:"nftables"`
	}
	r := emptyReading()
	if err := json.Unmarshal(raw, &doc); err != nil {
		return r, err
	}
	if doc.Entries == nil {
		return r, errors.New("invalid nft JSON")
	}
	for _, entry := range doc.Entries {
		if c := entry.Counter; c != nil && c.Table == table {
			r.raw[c.Name] = c.Bytes
		}
		if ch := entry.Chain; ch != nil && ch.Table == table {
			r.chains[ch.Name] = true
		}
		if rule := entry.Rule; rule != nil && rule.Table == table {
			for _, expr := range rule.Expr {
				if len(expr.Counter) == 0 {
					continue
				}
				var name string
				if json.Unmarshal(expr.Counter, &name) == nil && validCounter.MatchString(name) &&
					(rule.Chain == "incoming" && strings.HasPrefix(name, "rx") || rule.Chain == "outgoing" && strings.HasPrefix(name, "tx")) {
					r.refs[name]++
				}
			}
		}
	}
	r.ready = r.chains["incoming"] && r.chains["outgoing"]
	return r, nil
}

// Switch both hooks in one nft transaction. Existing named counters are
// never flushed; detached objects stay readable until the final settlement.
func nftProgram(slots map[string]slot, have reading) string {
	var b strings.Builder
	root := "inet " + table
	fmt.Fprintf(&b, "add table %s\n", root)
	for _, side := range []struct{ name, hook string }{{"incoming", "input"}, {"outgoing", "output"}} {
		if !have.chains[side.name] {
			fmt.Fprintf(&b, "add chain %s %s { type filter hook %s priority 20; policy accept; }\n", root, side.name, side.hook)
		}
		fmt.Fprintf(&b, "flush chain %s %s\n", root, side.name)
	}
	for _, key := range sortedKeys(slots) {
		v := slots[key]
		for _, in := range []bool{true, false} {
			direction, chain, dev := "rx", "incoming", "iifname"
			if !in {
				direction, chain, dev = "tx", "outgoing", "oifname"
			}
			name := direction + key
			if _, ok := have.raw[name]; !ok {
				fmt.Fprintf(&b, "add counter %s %s\n", root, name)
			}
			prefix := "s"
			if in != v.Upstream {
				prefix = "d"
			}
			family, selector := "ip", "meta nfproto ipv4"
			if v.Family == 6 {
				family, selector = "ip6", "meta nfproto ipv6"
			}
			if v.IP != "" {
				selector = family + " " + prefix + "addr " + v.IP
			}
			fmt.Fprintf(&b, "add rule %s %s %s != \"lo\" %s %s %sport %d counter name %s\n", root, chain, dev, selector, v.Proto, prefix, v.MatchPort, name)
		}
	}
	return b.String()
}
func (nftDriver) replace(ctx context.Context, _ int, slots map[string]slot, r reading) error {
	if len(slots) == 0 && !r.ready && len(r.chains) == 0 {
		return nil
	}
	_, err := command(ctx, "nft", nftProgram(slots, r), "-f", "-")
	return err
}
func (nftDriver) prune(ctx context.Context, _ int, slots map[string]slot, r reading) error {
	var script strings.Builder
	if len(slots) == 0 && r.ready {
		fmt.Fprintf(&script, "delete table inet %s\n", table)
	} else {
		for name := range r.raw {
			if !validCounter.MatchString(name) {
				continue
			}
			if _, ok := slots[name[2:]]; !ok {
				fmt.Fprintf(&script, "delete counter inet %s %s\n", table, name)
			}
		}
	}
	if script.Len() == 0 {
		return nil
	}
	_, err := command(ctx, "nft", script.String(), "-f", "-")
	return err
}

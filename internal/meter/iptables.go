package meter

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// The mangle table has no ACCEPT or DROP in our chains. A dedicated RETURN
// chain per counter lets a plan swap detach matches without resetting bytes.
// Use save -c and restore --noflush; never replace another program's rules.
type iptDriver struct{}

const (
	inChain     = "RCTL_METER_IN"
	outChain    = "RCTL_METER_OUT"
	chainPrefix = "RM_"
)

func iptTool(family int) string {
	if family == 6 {
		return "ip6tables"
	}
	return "iptables"
}
func parseSave(data []byte) (reading, error) {
	r := emptyReading()
	lines := bufio.NewScanner(bytes.NewReader(data))
	lines.Buffer(make([]byte, 4096), 1<<20)
	for lines.Scan() {
		line := lines.Text()
		if strings.HasPrefix(line, ":") {
			name, _, _ := strings.Cut(line[1:], " ")
			if name == inChain || name == outChain || strings.HasPrefix(name, chainPrefix) && validCounter.MatchString(name[len(chainPrefix):]) {
				r.chains[name] = true
			}
			continue
		}
		if !strings.HasPrefix(line, "[") {
			continue
		}
		counts, body, ok := strings.Cut(line, "] -A ")
		if !ok {
			continue
		}
		switch body {
		case "INPUT ! -i lo -j " + inChain:
			r.jumps[inChain] = true
		case "OUTPUT ! -o lo -j " + outChain:
			r.jumps[outChain] = true
		default:
			full, tail, _ := strings.Cut(body, " ")
			if full == inChain || full == outChain {
				_, name, found := strings.Cut(tail, "-j "+chainPrefix)
				if found && validCounter.MatchString(name) && (full == inChain && strings.HasPrefix(name, "rx") || full == outChain && strings.HasPrefix(name, "tx")) {
					r.refs[name]++
				}
				continue
			}
			if !strings.HasPrefix(full, chainPrefix) || tail != "-j RETURN" {
				continue
			}
			name := strings.TrimPrefix(full, chainPrefix)
			if !validCounter.MatchString(name) {
				continue
			}
			_, value, _ := strings.Cut(counts, ":")
			n, err := strconv.ParseUint(value, 10, 64)
			if err != nil {
				return r, err
			}
			r.raw[name] = n
		}
	}
	r.ready = r.jumps[inChain] && r.jumps[outChain]
	return r, lines.Err()
}
func (iptDriver) read(ctx context.Context, family int) (reading, error) {
	raw, err := command(ctx, iptTool(family)+"-save", "", "-c", "-t", "mangle")
	if err != nil {
		return reading{}, err
	}
	return parseSave(raw)
}
func restore(ctx context.Context, family int, b *strings.Builder) error {
	if b.Len() == 0 {
		return nil
	}
	_, err := command(ctx, iptTool(family)+"-restore", "*mangle\n"+b.String()+"COMMIT\n", "--noflush")
	return err
}

type hook struct{ chain, parent, device, direction string }

var hooks = []hook{{inChain, "INPUT", "-i", "rx"}, {outChain, "OUTPUT", "-o", "tx"}}

func iptProgram(family int, slots map[string]slot, have reading) (*strings.Builder, error) {
	b := &strings.Builder{}
	for _, h := range hooks {
		if have.chains[h.chain] {
			fmt.Fprintf(b, "-F %s\n", h.chain)
		} else if len(slots) > 0 {
			fmt.Fprintf(b, "-N %s\n", h.chain)
		}
		if have.jumps[h.chain] && len(slots) == 0 {
			fmt.Fprintf(b, "-D %s ! %s lo -j %s\n", h.parent, h.device, h.chain)
		}
		if !have.jumps[h.chain] && len(slots) > 0 {
			fmt.Fprintf(b, "-I %s 1 ! %s lo -j %s\n", h.parent, h.device, h.chain)
		}
	}
	for _, key := range sortedKeys(slots) {
		v := slots[key]
		if v.Family != family {
			continue
		}
		for _, h := range hooks {
			name := h.direction + key
			chain := chainPrefix + name
			if !have.chains[chain] {
				fmt.Fprintf(b, "-N %s\n-A %s -j RETURN\n", chain, chain)
			} else if _, ok := have.raw[name]; !ok {
				return b, errors.New("existing chain is not a realmctl counter")
			}
			prefix := "s"
			if (h.direction == "rx") != v.Upstream {
				prefix = "d"
			}
			fmt.Fprintf(b, "-A %s -p %s", h.chain, v.Proto)
			if v.IP != "" {
				fmt.Fprintf(b, " -%s %s", prefix, v.IP)
			}
			fmt.Fprintf(b, " --%sport %d -j %s\n", prefix, v.MatchPort, chain)
		}
	}
	return b, nil
}
func (iptDriver) replace(ctx context.Context, family int, slots map[string]slot, r reading) error {
	b, err := iptProgram(family, slots, r)
	if err != nil {
		return err
	}
	return restore(ctx, family, b)
}
func (iptDriver) prune(ctx context.Context, family int, slots map[string]slot, have reading) error {
	var b strings.Builder
	for key := range have.raw {
		if !validCounter.MatchString(key) {
			continue
		}
		if _, ok := slots[key[2:]]; !ok {
			fmt.Fprintf(&b, "-F %s%s\n-X %s%s\n", chainPrefix, key, chainPrefix, key)
		}
	}
	if len(slots) == 0 {
		for _, h := range hooks {
			if have.chains[h.chain] && !have.jumps[h.chain] {
				fmt.Fprintf(&b, "-X %s\n", h.chain)
			}
		}
	}
	return restore(ctx, family, &b)
}

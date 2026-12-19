package meter

import (
	"context"
	"errors"
	"strings"

	"realmctl/internal/model"
)

// Probe validates capabilities in check-only mode. None of these commands
// attaches hooks, flushes a table or changes any packet counters.
func Probe(ctx context.Context, backend string) error {
	switch backend {
	case "nft":
		raw, err := command(ctx, "nft", "", "-j", "list", "tables")
		if err != nil {
			return err
		}
		if _, err = parseCounters(raw); err != nil {
			return err
		}
		p := newPlan()
		p.add(slot{MatchPort: 443, Proto: "tcp", Family: 4}, "test")
		program := strings.ReplaceAll(nftProgram(p.slots, emptyReading()), table, "realmctl_check_"+model.NewID())
		_, err = command(ctx, "nft", program, "-c", "-f", "-")
		return err
	case "iptables", "ip6tables":
		if _, err := command(ctx, backend+"-save", "", "-t", "mangle", "-c"); err != nil {
			return err
		}
		name := "RM_test_" + model.NewID()
		_, err := command(ctx, backend+"-restore", "*mangle\n-N "+name+"\n-A "+name+" -j RETURN\nCOMMIT\n", "--test", "--noflush")
		return err
	default:
		return errors.New("unknown backend")
	}
}

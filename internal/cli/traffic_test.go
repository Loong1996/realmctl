package cli

import (
	"strings"
	"testing"

	"realmctl/internal/model"
)

func TestQuotaInput(t *testing.T) {
	for raw, n := range map[string]uint64{"1": 1, "1.5GB": 1500000000, "1.5GiB": 1610612736, "22 mb": 22000000, "4TiB": 4 << 40, "0.001KB": 1, "1.5B": 0, "1TB/s": 0, "-4GiB": 0, "1/2GB": 0, "9007199254740992": 0, "0": 0, "2e2": 0} {
		b, err := quotaBytes(raw)
		if b != n || (err != nil) != (n == 0) {
			t.Fatal(raw, b, err)
		}
	}
	p := model.TrafficPolicy{}
	for _, cmd := range []string{"settings --backend iptables --interfaces physical", "quota set --limit 1TiB", "quota set --scope target --ref Test.Example --limit 2TB --action pause --day 31", "quota set --scope target --ref test.example --limit 1GiB"} {
		if err := editTraffic(strings.Fields(cmd), &p); err != nil {
			t.Fatal(cmd, err)
		}
	}
	if len(p.Quotas) != 2 || p.Quotas[0].Side != "host" || p.Quotas[1].Bytes != 1<<30 || p.Quotas[1].Ref != "test.example" || p.Backend != "iptables" || !p.ExcludeVirtual {
		t.Fatal(p)
	}
	if err := editTraffic(strings.Fields("quota remove --scope target --ref TEST.example"), &p); err != nil || len(p.Quotas) != 1 {
		t.Fatal(err, p)
	}
	for _, bad := range []string{"quota set --scope target --limit 1", "quota set --limit 1 --ref host", "quota remove --scope port --ref 1234", "quota set --limit 1e5GB", "settings --unknown whatever"} {
		if editTraffic(strings.Fields(bad), &p) == nil {
			t.Fatal(bad)
		}
	}
}

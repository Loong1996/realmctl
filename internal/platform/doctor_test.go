package platform

import (
	"context"
	"io"
	"reflect"
	"strings"
	"testing"

	"realmctl/internal/model"
)

func TestDoctorPlan(t *testing.T) {
	for _, row := range []struct {
		manager string
		d       requirements
		want    []string
	}{
		{"apt-get", requirements{}, []string{"ca-certificates", "coreutils", "nftables", "openssh-client", "tar"}},
		{"dnf", requirements{nft: true, tar: true, utils: true, certs: true}, []string{"openssh-clients"}},
		{"yum", requirements{ipt4: true, ipt6: true, tar: true, utils: true, certs: true, ssh: true}, []string{}},
		{"apk", requirements{nft: true, backend: "iptables", tar: true, utils: true, certs: true, ssh: true}, []string{"ip6tables", "iptables"}},
		{"apt-get", requirements{firewall: "nft", backend: "iptables", tar: true, utils: true, certs: true, ssh: true}, []string{"iptables", "nftables"}},
	} {
		got := packages(row.manager, row.d)
		if !reflect.DeepEqual(got, row.want) {
			t.Fatal(row.manager, got, row.want)
		}
		cmds, err := commands(row.manager, got)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) == 0 && len(cmds) != 0 {
			t.Fatal(cmds)
		}
		for _, cmd := range cmds {
			for _, arg := range cmd {
				if arg == "upgrade" || arg == "remove" || arg == "--allow-unauthenticated" {
					t.Fatal(cmd)
				}
			}
		}
	}
	if _, err := commands("apt-get", []string{"--config-file=/tmp/unknown"}); err == nil {
		t.Fatal("unapproved package")
	}
	if _, err := commands("/tmp/apt-get", []string{"nftables"}); err == nil {
		t.Fatal("unapproved command")
	}
	if osName("PRETTY_NAME=\"CentOS Stream 9\"\nID=centos\n") != "CentOS Stream 9" {
		t.Fatal("bad name")
	}
	if strings.ContainsAny(osName("PRETTY_NAME=\"Fake\\nTest\""), "\r\n") {
		t.Fatal("unsafe terminal output")
	}
}
func TestDoctorIsReadOnlyAndRequiresExactPlan(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	r := Inspect(context.Background(), dir, model.NewState())
	if len(r.Checks) < 8 || r.Backend != "" {
		t.Fatal(r)
	}
	if err := Install(context.Background(), dir, model.NewState(), "stale", io.Discard); err != ErrChanged {
		t.Fatal(err)
	}
}

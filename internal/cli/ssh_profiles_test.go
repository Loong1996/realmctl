package cli

import (
	"slices"
	"testing"

	"realmctl/internal/sshlink"
)

func TestSSHAliasFormsAndBatch(t *testing.T) {
	for _, argv := range [][]string{{"front", "root@192.0.2.15:56530"}, {"--name", "front", "root@192.0.2.15:56530"}, {"front=root@192.0.2.15:56530"}, {"root@192.0.2.15:56530", "--name", "front"}, {"--alias", "front", "root@192.0.2.15:56530"}, {"front", "--host", "192.0.2.15", "--port", "56530", "--user", "root"}, {"--alias=front", "--host=192.0.2.15", "--port=56530", "--user=root"}} {
		a := app{dataDir: t.TempDir()}
		for attempt := 0; attempt < 2; attempt++ {
			if err := a.ssh(append([]string{"allow"}, argv...)); err != nil {
				t.Fatal(err)
			}
		}
		v, err := sshlink.Routes(a.dataDir)
		if err != nil || !slices.Equal(v.Hosts, []string{"front"}) || v.Profiles["front"].Port != 56530 || v.Profiles["front"].User != "root" {
			t.Fatal(v.Hosts, err)
		}
		if err := a.ssh([]string{"remove", "front"}); err != nil {
			t.Fatal(err)
		}
	}
	a := app{dataDir: t.TempDir()}
	if err := a.ssh([]string{"allow", "--batch", "front", "ops@edge:2222"}); err != nil {
		t.Fatal(err)
	}
	if err := a.ssh([]string{"allow", "jump", "relay"}); err != nil {
		t.Fatal(err)
	}
	v, e := sshlink.Routes(a.dataDir)
	if e != nil || !slices.Equal(v.Hosts, []string{"front", "jump", "ops@edge:2222", "relay"}) {
		t.Fatal(v.Hosts, e)
	}
	for _, bad := range [][]string{{"allow", "foo", "user@127.0.0.1:1234", "--password=visible"}, {"allow", "--name", "x", "--password-stdin", "root@192.0.2.11"}, {"allow", "--batch", "--name", "name", "root@192.0.2.11"}, {"allow", "--name", "alias", "ssh://a:22"}, {"allow", "--alias", "a", "--name", "b", "op@edge"}, {"allow", "a", "--host", "host:322"}, {"allow", "a", "--host", "host", "--port", "65536"}, {"allow", "a", "--port", "22", "op@edge"}} {
		if a.ssh(bad) == nil {
			t.Fatal("accepted invalid input")
		}
	}
}

func TestSSHChineseAlias(t *testing.T) {
	for _, args := range [][]string{{"香港入口", "root@192.0.2.11:56530"}, {"香港入口", "192.0.2.11"}, {"--alias", "香港入口", "--host", "192.0.2.11"}, {"香港入口=192.0.2.11"}} {
		a := app{dataDir: t.TempDir()}
		if err := a.ssh(append([]string{"allow"}, args...)); err != nil {
			t.Fatal(err)
		}
		v, err := sshlink.Routes(a.dataDir)
		if err != nil || !slices.Equal(v.Hosts, []string{"香港入口"}) || v.Profiles["香港入口"].Host != "192.0.2.11" {
			t.Fatal("incorrect inventory", err)
		}
		if err = a.ssh([]string{"remove", "香港入口"}); err != nil {
			t.Fatal(err)
		}
	}
}

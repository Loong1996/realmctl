package install

import (
	"strings"
	"testing"
)

func TestAssetNames(t *testing.T) {
	name, err := Asset("linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if name != "realm-x86_64-unknown-linux-musl.tar.gz" {
		t.Fatal(name)
	}
	name, err = Asset("linux", "arm64")
	if err != nil || name != "realm-aarch64-unknown-linux-musl.tar.gz" {
		t.Fatal(name, err)
	}
}

func TestUnitStaysWithProgram(t *testing.T) {
	text := Unit("/home/user/realmctl/realmctl", "/home/user/realmctl/data")
	if !strings.Contains(text, "/home/user/realmctl/realmctl serve") {
		t.Fatal(text)
	}
	if strings.Contains(text, "/usr/local/bin") || strings.Contains(text, "/opt/realmctl") {
		t.Fatal(text)
	}
}

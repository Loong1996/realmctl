package version

import "testing"

func TestCurrentUsesInjectedVersion(t *testing.T) {
	old := Version
	Version = "v1.2.3"
	t.Cleanup(func() { Version = old })
	if Current() != "v1.2.3" {
		t.Fatal(Current())
	}
}

func TestCurrentFallsBackToDev(t *testing.T) {
	old := Version
	Version = "dev"
	t.Cleanup(func() { Version = old })
	if Current() != "dev" {
		t.Fatal(Current())
	}
}

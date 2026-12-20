package peers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"realmctl/internal/sshlink"
)

// A user-pasted offer can claim arbitrary capabilities. Only a local owner's
// installation/adoption operation may opt in to command execution.
func TestSessionRequiresManagedPairing(t *testing.T) {
	b := testManager(t, true)
	inv, err := b.Invite("", Manage)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(inv.Code, invitePrefix))
	var offer pairingOffer
	if err != nil || json.Unmarshal(raw, &offer) != nil {
		t.Fatal("invalid fixture")
	}
	a := testManager(t, false)
	dir := a.store.Dir()
	if err := sshlink.UpdateInventory(dir, []string{"node"}, false); err != nil {
		t.Fatal(err)
	}
	const program = `#!/bin/sh
set -eu
case " $* " in
 *' -W '*)
  echo forward >>"$ATTEMPTS"
  case "$REFUSAL" in
   key) echo "Host key verification failed." >&2 ;;
   auth) echo "Permission denied (publickey)." >&2 ;;
   jump) echo "Connection closed by UNKNOWN port 65535" >&2 ;;
   tls) printf 'HTTP/1.1 200 OK\r\n';;
  esac
  echo 'private-test-diagnostic' >&2
  echo 'stdio forwarding failed' >&2
  exit 255;;
 *'managed-session'*)
  echo session >>"$ATTEMPTS"
  printf 'invalid-protocol\n'
  exit 57;;
 *) echo unexpected >>"$ATTEMPTS"; exit 19;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(program), 0700); err != nil {
		t.Fatal(err)
	}
	report := filepath.Join(dir, "attempts")
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("ATTEMPTS", report)
	for _, tc := range []struct {
		managed, capability bool
		reason, expect      string
	}{
		{false, true, "denied", "forward"},
		{true, false, "denied", "forward"},
		{true, true, "key", "forward"},
		{true, true, "auth", "forward"},
		{true, true, "jump", "forward"},
		{true, true, "tls", "forward"},
		{true, true, "denied", "forward\nsession"},
	} {
		offer.SSHSession = tc.capability
		raw, _ := json.Marshal(offer)
		code := invitePrefix + base64.RawURLEncoding.EncodeToString(raw)
		t.Setenv("REFUSAL", tc.reason)
		if err := os.WriteFile(report, nil, 0600); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		connect := a.ConnectSSH
		if tc.managed {
			connect = a.ConnectManagedSSH
		}
		_, err = connect(ctx, code, "server", "node")
		cancel()
		if err == nil || strings.Contains(err.Error(), "private-test-diagnostic") || strings.Contains(err.Error(), offer.Secret) {
			t.Fatalf("unexpected success or leaked diagnostic (%s)", tc.reason)
		}
		seen, err := os.ReadFile(report)
		if err != nil || strings.TrimSpace(string(seen)) != tc.expect {
			t.Fatalf("managed=%v capability=%v %s, saw %q, want %q", tc.managed, tc.capability, tc.reason, seen, tc.expect)
		}
	}
	if len(a.Directory().Servers) != 0 || b.Directory().Invitations != 1 {
		t.Fatal("failed handshake changed grants or consumed invitation")
	}
}

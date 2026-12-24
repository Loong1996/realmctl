package sshlink

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func testView(t *testing.T, dir string) InventoryView {
	t.Helper()
	v, e := Routes(dir)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func TestAliasPreservesOpenSSH(t *testing.T) {
	dir := t.TempDir()
	p, e := ParseProfile("GuGuYunVPS", "root@192.0.2.15:56530")
	if e != nil {
		t.Fatal(e)
	}
	if e = SaveProfile(dir, p, Credential{}, testView(t, dir).Revision, false); e != nil {
		t.Fatal(e)
	}
	v := testView(t, dir)
	if !slices.Equal(v.Hosts, []string{p.Name}) || v.Profiles[p.Name].Port != 56530 {
		t.Fatal(v.Hosts)
	}
	cmd, e := command(context.Background(), dir, p.Name, "127.0.0.1:8688", "")
	if e != nil || !strings.HasSuffix(strings.Join(cmd.Args, " "), "-l root -p 56530 -W 127.0.0.1:8688 192.0.2.15") {
		t.Fatal(e, cmd)
	}
	if e = SaveProfile(dir, p, Credential{}, v.Revision, false); e != nil {
		t.Fatal("not idempotent", e)
	}
	if e = UpdateInventory(dir, []string{p.Name}, false); e != ErrDuplicate {
		t.Fatal("conflicting legacy alias", e)
	}
	if e = UpdateInventory(dir, []string{"ix"}, false); e != nil {
		t.Fatal(e)
	}
	if e = SetJump(dir, "ix", p.Name, testView(t, dir).Revision); e != nil {
		t.Fatal(e)
	}
	cmd, e = command(context.Background(), dir, "ix", "", "true")
	if e != nil || cmd.Args[4] != "root@192.0.2.15:56530" {
		t.Fatal(e, cmd)
	}
	if e = UpdateInventory(dir, []string{p.Name}, true); e != nil {
		t.Fatal(e)
	}
	if Allowed(dir, "ix") == nil {
		t.Fatal("fell back to direct")
	}
}

// Local SSH protocol fixture. All keys and passwords are generated in the
// test process. The only forward it can open is an assigned loopback port.
func sshFixture(t *testing.T, name string) (Profile, Credential, *atomic.Int32, *atomic.Int32) {
	t.Helper()
	_, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	hostKey, e := ssh.NewSignerFromKey(key)
	if e != nil {
		t.Fatal(e)
	}
	pub, priv, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	authorized, _ := ssh.NewPublicKey(pub)
	private, _ := ssh.MarshalPrivateKeyWithPassphrase(priv, "test", []byte("key-fixture"))
	creds := Credential{PrivateKey: string(pem.EncodeToMemory(private)), Passphrase: "key-fixture"}
	auth := new(atomic.Int32)
	forwardPort := new(atomic.Int32)
	conf := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, b []byte) (*ssh.Permissions, error) {
			auth.Add(1)
			if c.User() == "operator" && string(b) == "test-only pass with 空格" {
				return nil, nil
			}
			return nil, errors.New("fixture rejected")
		},
		PublicKeyCallback: func(c ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
			if c.User() == "operator" && bytes.Equal(k.Marshal(), authorized.Marshal()) {
				return nil, nil
			}
			return nil, errors.New("fixture rejected")
		},
	}
	conf.AddHostKey(hostKey)
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(60 * time.Second))
				s, chans, req, err := ssh.NewServerConn(conn, conf)
				if err != nil {
					return
				}
				defer s.Close()
				go ssh.DiscardRequests(req)
				for ch := range chans {
					if ch.ChannelType() == "direct-tcpip" {
						var msg struct {
							Host   string
							Port   uint32
							Source string
							From   uint32
						}
						if ssh.Unmarshal(ch.ExtraData(), &msg) != nil || msg.Host != "127.0.0.1" || int32(msg.Port) != forwardPort.Load() {
							_ = ch.Reject(ssh.Prohibited, "denied")
							continue
						}
						stream, err := net.DialTimeout("tcp", (&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: int(msg.Port)}).String(), time.Second)
						if err != nil {
							_ = ch.Reject(ssh.ConnectionFailed, "failed")
							continue
						}
						wire, requests, err := ch.Accept()
						if err != nil {
							stream.Close()
							continue
						}
						go ssh.DiscardRequests(requests)
						go func() { defer stream.Close(); _, _ = io.Copy(stream, wire) }()
						go func() { defer wire.Close(); _, _ = io.Copy(wire, stream) }()
						continue
					}
					if ch.ChannelType() != "session" {
						_ = ch.Reject(ssh.Prohibited, "denied")
						continue
					}
					wire, requests, err := ch.Accept()
					if err != nil {
						return
					}
					go func() {
						defer wire.Close()
						for req := range requests {
							if req.Type != "exec" {
								_ = req.Reply(false, nil)
								continue
							}
							_ = req.Reply(true, nil)
							_, _ = wire.Write([]byte("checked\n"))
							_, _ = wire.SendRequest("exit-status", false, []byte{0, 0, 0, 0})
							return
						}
					}()
				}
			}()
		}
	}()
	return Profile{Name: name, Auth: ProfilePassword, User: "operator", Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Fingerprint: ssh.FingerprintSHA256(hostKey.PublicKey())}, creds, auth, forwardPort
}

func TestPasswordPinRotationAndKeyJump(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	a, _, counter, hop := sshFixture(t, "香港 · 前置 01")
	b, key, _, last := sshFixture(t, "东京中转（专线）")
	secret := Credential{Password: "test-only pass with 空格"}
	id, err := Fingerprint(ctx, dir, a.Host, a.Port, "")
	if err != nil || id.Fingerprint != a.Fingerprint || counter.Load() != 0 {
		t.Fatal(id, err, counter.Load())
	}
	p := a
	p.Fingerprint = b.Fingerprint
	if err = SaveProfile(dir, p, secret, testView(t, dir).Revision, false); err != nil {
		t.Fatal(err)
	}
	if err = TestLogin(ctx, dir, p.Name); !errors.Is(err, errHostKey) || counter.Load() != 0 {
		t.Fatal("password offered before host validation", err, counter.Load())
	}
	rev := testView(t, dir).Revision
	if err = SaveProfile(dir, a, Credential{}, rev, true); err == nil {
		t.Fatal("secret reused with new host key")
	}
	if err = SaveProfile(dir, a, secret, rev, true); err != nil {
		t.Fatal(err)
	}
	if err = TestLogin(ctx, dir, a.Name); err != nil {
		t.Fatal(err)
	}
	if err = SaveProfile(dir, a, secret, rev, true); err != ErrChanged {
		t.Fatal("ignored stale update", err)
	}
	pinned, k, err := PinRoute(ctx, dir, a.Name)
	if err != nil {
		t.Fatal(err)
	}
	if err = SaveProfile(dir, a, Credential{Password: "invalid-fixture"}, testView(t, dir).Revision, true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := PinRoute(pinned, dir, a.Name); !errors.Is(err, ErrChanged) {
		t.Fatal("stale pool", err)
	}
	if _, err := Dial(pinned, dir, a.Name, "127.0.0.1:8688"); !errors.Is(err, ErrChanged) {
		t.Fatal("stale dial", err)
	}
	if _, newKey, _ := PinRoute(ctx, dir, a.Name); newKey == k {
		t.Fatal("pool key unchanged")
	}
	if err = TestLogin(ctx, dir, a.Name); !errors.Is(err, errAuth) {
		t.Fatal(err)
	}
	if err = SaveProfile(dir, a, secret, testView(t, dir).Revision, true); err != nil {
		t.Fatal(err)
	}
	hop.Store(int32(b.Port))
	id, err = Fingerprint(ctx, dir, b.Host, b.Port, a.Name)
	if err != nil || id.Fingerprint != b.Fingerprint {
		t.Fatal("jump handshake", err)
	}
	b.Auth = ProfileKey
	b.Via = a.Name
	if err = SaveProfile(dir, b, key, testView(t, dir).Revision, false); err != nil {
		t.Fatal(err)
	}
	if output, err := run(ctx, dir, b.Name, "true", nil); err != nil || string(output) != "checked" {
		t.Fatal("IX session failed", err)
	}
	if _, err := Dial(ctx, dir, b.Name, "127.0.0.1:8687"); err == nil {
		t.Fatal("forwarded control port")
	}
	echo, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echo.Close()
	last.Store(int32(echo.Addr().(*net.TCPAddr).Port))
	go func() {
		c, e := echo.Accept()
		if e == nil {
			defer c.Close()
			_, _ = c.Write([]byte("ok"))
		}
	}()
	c, err := Dial(ctx, dir, b.Name, echo.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(c)
	c.Close()
	if err != nil || string(data) != "ok" {
		t.Fatal(err, string(data))
	}
	raw, _ := os.ReadFile(filepath.Join(profileRoot(dir), profileFile))
	view, _ := json.Marshal(testView(t, dir))
	for _, s := range []string{secret.Password, "invalid-fixture", "PRIVATE KEY", "key-fixture"} {
		if bytes.Contains(raw, []byte(s)) || bytes.Contains(view, []byte(s)) {
			t.Fatal("secret leak")
		}
	}
	if bytes.Contains(view, []byte("encrypted")) {
		t.Fatal("ciphertext returned")
	}
	if err = UpdateInventory(dir, []string{a.Name}, true); err != nil {
		t.Fatal(err)
	}
	if err = TestLogin(ctx, dir, b.Name); err == nil {
		t.Fatal("fell back from removed jump")
	}
}

func TestChineseAliasIsNotAnSSHDestination(t *testing.T) {
	dir := t.TempDir()
	for _, bad := range []string{"-香港", "香港\n注释", " 香港", "香港 ", "主机;参数", "香港@内网", "香港:22", "香港/节点", "根#1", "none", "192.0.2.31", strings.Repeat("界", 65)} {
		if _, err := ParseProfile(bad, "root@192.0.2.33"); err == nil {
			t.Fatalf("accepted unsafe name %q", bad)
		}
	}
	if _, err := arguments("香港入口"); err == nil {
		t.Fatal("alias was interpreted as an SSH host")
	}
	for i, name := range []string{strings.Repeat("深", 64), "日本中转 · 02"} {
		profile, err := ParseProfile(name, []string{"root@192.0.2.11:10022", "ops@192.0.2.12:20022"}[i])
		if err != nil {
			t.Fatal(err)
		}
		if i == 1 {
			profile.Via = strings.Repeat("深", 64)
		}
		if err = SaveProfile(dir, profile, Credential{}, testView(t, dir).Revision, false); err != nil {
			t.Fatal(err)
		}
	}
	c, err := command(context.Background(), dir, "日本中转 · 02", "", "true")
	if err != nil || c.Args[4] != "root@192.0.2.11:10022" || strings.Contains(strings.Join(c.Args, " "), "日本中转") || !strings.HasSuffix(strings.Join(c.Args, " "), "-l ops -p 20022 192.0.2.12 true") {
		t.Fatal("unexpected SSH arguments", err)
	}
	if err = UpdateInventory(dir, []string{"legacy"}, false); err != nil {
		t.Fatal(err)
	}
	if err = SetJump(dir, "legacy", "日本中转 · 02", testView(t, dir).Revision); err == nil {
		t.Fatal("allowed jump chain")
	}
	if err = SetJump(dir, "legacy", strings.Repeat("深", 64), testView(t, dir).Revision); err != nil {
		t.Fatal(err)
	}
	if err = UpdateInventory(dir, []string{strings.Repeat("深", 64)}, true); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"legacy", "日本中转 · 02"} {
		if Allowed(dir, name) == nil {
			t.Fatal("lost blocked jump", name)
		}
	}
}

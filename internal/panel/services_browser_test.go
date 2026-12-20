package panel

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"realmctl/internal/daemon"
	"realmctl/internal/store"
)

// Real loopback SSH handshake, never grants a shell, forwarding or execution.
// Deliberately no access to the host's SSH configuration or credentials.
func browserSSH(t *testing.T) (string, string) {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{PasswordCallback: func(c ssh.ConnMetadata, b []byte) (*ssh.Permissions, error) {
		if c.User() == "tester" && string(b) == "only-this-test" {
			return nil, nil
		}
		return nil, errors.New("refused")
	}}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, e := ln.Accept()
			if e != nil {
				return
			}
			go func() {
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
				s, chans, req, e := ssh.NewServerConn(conn, cfg)
				if e != nil {
					return
				}
				defer s.Close()
				go ssh.DiscardRequests(req)
				for channel := range chans {
					_ = channel.Reject(ssh.Prohibited, "test")
				}
			}()
		}
	}()
	return strconv.Itoa(ln.Addr().(*net.TCPAddr).Port), ssh.FingerprintSHA256(signer.PublicKey())
}
func TestConsoleBrowser(t *testing.T) {
	engine := os.Getenv("REALMCTL_TEST_BROWSER")
	if engine == "" {
		t.Skip("set REALMCTL_TEST_BROWSER for the owner console")
	}
	address, service := fleetFixture(t)
	control, err := daemon.StartListener(service.Engine.Store.(*store.Store), service, daemon.APIOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer control.Shutdown(context.Background())
	service.APIController = control
	port, pin := browserSSH(t)
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	apiPort := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
	listener.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	pair := filepath.Join(service.Engine.Store.(*store.Store).Dir(), "panel-https.pem")
	cmd := exec.CommandContext(ctx, "python3", "testdata/console.py", address, engine, port, pin, apiPort, pair)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", engine, err, out)
	}
}

func TestAdoptionBrowser(t *testing.T) {
	agent := os.Getenv("REALMCTL_TEST_BROWSER")
	if agent == "" {
		t.Skip("set REALMCTL_TEST_BROWSER to verify existing-installation adoption")
	}
	address := fleetPanel(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "testdata/adoption.py", address, agent)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", agent, err, out)
	}
}

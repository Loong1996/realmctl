package node

import (
	"context"
	"io"
	"net"
	"slices"
	"testing"
	"time"

	"github.com/Loong1996/HopAxis/v2/internal/identity"
	"github.com/Loong1996/HopAxis/v2/internal/spec"
)

func ixTestCommands(t *testing.T, network, ip string) (spec.IXCommand, spec.IXCommand) {
	t.Helper()
	var p int
	addr := net.JoinHostPort(ip, "0")
	if network[:3] == "udp" {
		l, err := net.ListenPacket(network, addr)
		if err != nil {
			t.Skip(err)
		}
		p = int(l.LocalAddr().(*net.UDPAddr).Port)
		l.Close()
	} else {
		l, err := net.Listen(network, addr)
		if err != nil {
			t.Skip(err)
		}
		p = l.Addr().(*net.TCPAddr).Port
		l.Close()
	}
	tx := spec.IXCommand{ID: "test", Network: network, Host: ip, Port: p, Expires: time.Now().Add(12 * time.Second)}
	rx := tx
	rx.Receive = true
	for range spec.IXSamples {
		ticket := identity.Hash(identity.Random())
		tx.Tickets = append(tx.Tickets, ticket)
		rx.Tickets = append(rx.Tickets, identity.Hash(ticket))
	}
	return rx, tx
}

func TestIXLeaseRoundTrip(t *testing.T) {
	for _, network := range []string{"tcp4", "udp4", "tcp6", "udp6"} {
		t.Run(network, func(t *testing.T) {
			host := "127.0.0.1"
			if network[3] == '6' {
				host = "::1"
			}
			rx, tx := ixTestCommands(t, network, host)
			if !validIXCommand(rx) || !validIXCommand(tx) {
				t.Fatal("invalid command")
			}
			ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
			defer cancel()
			ready := make(chan struct{})
			done := make(chan spec.IXReport, 1)
			go func() { done <- receiveIX(ctx, rx, func() { close(ready) }) }()
			select {
			case <-ready:
			case <-ctx.Done():
				t.Fatal("lease timeout")
			}
			sent := sendIX(ctx, tx)
			got := <-done
			if len(sent.Proofs) != spec.IXSamples || !slices.Equal(sent.Proofs, got.Proofs) || !slices.Equal(got.Sources, []string{host, host, host}) {
				t.Fatal("missing pair proofs")
			}
		})
	}
}

func TestIXLeaseCancelAndNoReplay(t *testing.T) {
	rx, tx := ixTestCommands(t, "tcp4", "127.0.0.1")
	x := ixReceiver{tickets: rx.Tickets, result: spec.IXReport{Sources: make([]string, spec.IXSamples), Proofs: make([]string, spec.IXSamples)}}
	source := ixDestinations(t.Context(), tx)[0]
	for i, token := range []string{rx.Tickets[0], "", tx.Tickets[0], tx.Tickets[0], tx.Tickets[0] + "0"} {
		if ok, err := x.accept([]byte(token), source, io.Discard.Write); err != nil || ok != (i == 2) {
			t.Fatal("ticket accepted incorrectly", i)
		}
	}
	n := Node{features: []string{spec.IXFeature}}
	r := spec.Reply{Features: n.features, IX: &rx}
	n.ixReply(t.Context(), r)
	select {
	case <-n.ix.wake:
	case <-time.After(time.Second):
		t.Fatal("no ready")
	}
	defer n.ix.close()
	var report spec.Report
	n.ixReport(&report)
	if report.IX == nil || report.IX.Phase != "ready" {
		t.Fatal("no ready receipt")
	}
	r.Target = &spec.Assignment{Generation: 1}
	n.ixReply(t.Context(), r)
	if n.ix.cancel != nil {
		t.Fatal("lease kept during apply")
	}
	tx.Port = 22
	if validIXCommand(tx) {
		t.Fatal("privileged port")
	}
	tx.Port = 22000
	tx.Expires = time.Now().Add(2 * time.Minute)
	if validIXCommand(tx) {
		t.Fatal("unbounded lease")
	}
	tx.Host = "169.254.169.254"
	if len(ixDestinations(t.Context(), tx)) != 0 {
		t.Fatal("link-local")
	}
}

func TestIXReplyMustCompleteBeforeCountingSample(t *testing.T) {
	rx, tx := ixTestCommands(t, "tcp4", "127.0.0.1")
	x := ixReceiver{tickets: rx.Tickets, result: spec.IXReport{Sources: make([]string, spec.IXSamples), Proofs: make([]string, spec.IXSamples)}}
	source := ixDestinations(t.Context(), tx)[0]
	for _, reply := range []func([]byte) (int, error){
		func(b []byte) (int, error) { return len(b) - 1, nil },
		func(b []byte) (int, error) { return 0, io.ErrClosedPipe },
	} {
		if ok, err := x.accept([]byte(tx.Tickets[0]), source, reply); ok || err == nil || x.count != 0 || x.result.Proofs[0] != "" || x.result.Sources[0] != "" {
			t.Fatal("failed response counted as a completed IX sample")
		}
	}
}

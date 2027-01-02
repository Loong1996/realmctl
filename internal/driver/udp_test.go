package driver

import (
	"bytes"
	"context"
	"net"
	"net/netip"
	"runtime"
	"testing"
	"testing/synctest"
	"time"
)

func TestUDPQueueBudgetAndOrder(t *testing.T) {
	peer := netip.MustParseAddrPort("127.0.0.1:4000")
	w := &worker{ctx: t.Context(), slots: newSlots(), sessions: make(map[netip.AddrPort]*udpSession)}
	w.slots.queued.Store(udpQueuedBytes)
	w.enqueue(peer, []byte("busy"))
	if len(w.sessions) != 0 || len(w.slots.udp) != 0 || w.slots.queued.Load() != udpQueuedBytes {
		t.Fatal("budget refusal created an empty session")
	}
	w.slots.queued.Store(0)
	// A would-block result must queue once, preserve a private copy and
	// prevent subsequent datagrams from overtaking the queued one.
	calls := 0
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s := &udpSession{peer: peer, ctx: ctx, send: make(chan *datagram, 2), trySend: func(b []byte) bool { calls++; return false }}
	w.sessions[peer] = s
	b := []byte("first")
	w.enqueue(peer, b)
	clear(b)
	w.enqueue(peer, []byte("second"))
	w.enqueue(peer, []byte("full"))
	if calls != 1 || len(s.send) != 2 || w.slots.queued.Load() != 4096 {
		t.Fatal("unexpected write or queue size", calls, len(s.send), w.slots.queued.Load())
	}
	for _, want := range []string{"first", "second"} {
		p := <-s.send
		if string(p.b) != want {
			t.Fatalf("got %q, want %q", p.b, want)
		}
		w.release(p)
	}
	w.flow.up.account = &accountGate{}
	w.flow.up.account.active.Store(&accountBucket{paused: true})
	s.trySend = func(b []byte) bool { t.Fatal("forwarded while paused or retired"); return true }
	w.enqueue(peer, []byte("paused"))
	w.flow.up.account.active.Store(nil)
	cancel()
	w.enqueue(peer, []byte("cancelled"))
	if len(s.send) != 0 || w.slots.queued.Load() != 0 {
		t.Fatal("leaked queue reservation")
	}
}

func TestUDPSocketOrderAndAccounting(t *testing.T) {
	m := manager(t, Options{})
	a := rule(t, "fast", echo(t))
	a.Protocol = "udp"
	apply(t, m, a)
	c := dial(t, "udp4", endpoint(a))
	defer c.Close()
	if err := roundtrip(c, []byte("warm")); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	w := m.running[a.ID]
	m.mu.Unlock()
	if runtime.GOOS == "linux" {
		waitFor(t, func() bool {
			w.sessionsMu.Lock()
			defer w.sessionsMu.Unlock()
			s := w.sessions[c.LocalAddr().(*net.UDPAddr).AddrPort()]
			return s != nil && s.trySend != nil
		}, time.Second)
	}
	payloads := [][]byte{{}, bytes.Repeat([]byte{1}, 1200), bytes.Repeat([]byte{2}, 4096), []byte("end")}
	total := uint64(4)
	for _, b := range payloads {
		if n, err := c.Write(b); err != nil || n != len(b) {
			t.Fatal(n, err)
		}
		total += uint64(len(b))
	}
	buf := make([]byte, maxDatagram)
	for i, want := range payloads {
		n, err := c.Read(buf)
		if err != nil || !bytes.Equal(buf[:n], want) {
			t.Fatalf("reply %d size=%d err=%v", i, n, err)
		}
	}
	waitFor(t, func() bool { rows := m.Stats(); return len(rows) == 1 && rows[0].RX == total && rows[0].TX == total }, time.Second)
	apply(t, m)
	if len(m.slots.udp) != 0 || m.slots.queued.Load() != 0 {
		t.Fatal("session retained")
	}
}

func TestUDPDeadlineCoalescing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var expiry udpExpiry
		var deadline time.Time
		calls := 0
		set := func(at time.Time) error { calls++; deadline = at; return nil }
		for range 1000 {
			expiry.update(set)
			if left := time.Until(deadline); left < udpIdle || left > udpIdle+100*time.Millisecond {
				t.Fatal(left)
			}
			time.Sleep(time.Millisecond)
		}
		if calls != 10 {
			t.Fatal("unexpected deadline resets", calls)
		}
	})
}

func TestUDPQueueRejectsBeforeAllocating(t *testing.T) {
	peer := netip.MustParseAddrPort("127.0.0.1:4555")
	s := &udpSession{ctx: t.Context(), peer: peer, send: make(chan *datagram, 1)}
	s.send <- &datagram{b: make([]byte, 2048)}
	w := &worker{ctx: t.Context(), slots: newSlots(), sessions: map[netip.AddrPort]*udpSession{peer: s}}
	w.slots.queued.Store(2048)
	packet := make([]byte, 4096)
	allocs := testing.AllocsPerRun(100, func() { w.enqueue(peer, packet) })
	if allocs != 0 || w.slots.queued.Load() != 2048 || len(s.send) != 1 || w.udpStats.dropped.Load() != 101 {
		t.Fatalf("full queue: %.1f allocations per drop, %d bytes and %d drops", allocs, w.slots.queued.Load(), w.udpStats.dropped.Load())
	}
}

func TestUDPPacketCountsExcludeFailedWrites(t *testing.T) {
	w := &worker{slots: newSlots()}
	s := &udpSession{sample: w.udpStats.begin()}
	defer s.sample.finish()
	w.wroteUDP(s, lane{}, 0, false)
	w.wroteUDP(s, lane{down: true}, 3, false)
	w.wroteUDP(s, lane{}, 0, true)
	w.wroteUDP(s, lane{down: true}, 7, true)
	if w.udpStats.upPackets.Load() != 1 || w.udpStats.downPackets.Load() != 1 || w.udpStats.down.Load() != 10 {
		t.Fatal("incomplete datagrams must not inflate packet counters or discard written bytes")
	}
}

package driver

import (
	"context"
	"net/netip"
	"sync"
	"time"
)

const (
	udpIdle        = 60 * time.Second
	udpQueuedBytes = 32 << 20
)

// Refresh socket deadlines at most ten times a second. Each update
// includes the next interval, so no session expires before 60 idle seconds.
// Read and write directions are tracked separately.
type udpExpiry struct{ next time.Time }

func (d *udpExpiry) update(set func(time.Time) error) {
	now := time.Now()
	if !now.Before(d.next) {
		d.next = now.Add(100 * time.Millisecond)
		_ = set(d.next.Add(udpIdle))
	}
}

type udpSession struct {
	sample *streamSample
	// Only published under sessionsMu when no queued write is in flight.
	trySend func([]byte) bool
	ctx     context.Context
	permit  *lease
	peer    netip.AddrPort
	send    chan *datagram
}

type datagram struct{ b []byte }

var datagrams = sync.Pool{New: func() any { return &datagram{b: make([]byte, 2048)} }}
var packets = sync.Pool{New: func() any { return new([maxDatagram]byte) }}

func (w *worker) release(p *datagram) {
	w.slots.queued.Add(-int64(cap(p.b)))
	if cap(p.b) == 2048 {
		datagrams.Put(p)
	}
}

// Never let a slow DNS lookup, TLS handshake, or client stall all UDP
// sessions sharing a port. Each source gets a bounded, ordered send queue.
func (w *worker) receive() {
	buf := packets.Get().(*[maxDatagram]byte)
	defer packets.Put(buf)
	for {
		n, peer, err := w.udp.ReadFromUDPAddrPort(buf[:])
		if err != nil {
			w.serveError(err)
			return
		}
		if w.ctx.Err() != nil {
			return
		}
		if !w.policy.Load().accepts(peer.Addr()) {
			w.reject(peer.Addr(), "udp")
			w.rejectObserved("udp", peer, w.udp.LocalAddr(), "denied")
			continue
		}
		if w.answerRoute(peer, buf[:n]) {
			continue
		}
		if !w.flow.up.packet(n) {
			w.udpStats.failure("limit")
			continue
		}
		w.enqueue(peer, buf[:n])
	}
}

func (w *worker) enqueue(peer netip.AddrPort, b []byte) {
	w.sessionsMu.Lock()
	defer w.sessionsMu.Unlock()
	s := w.sessions[peer]
	if s != nil && s.trySend != nil {
		if s.ctx.Err() != nil || w.flow.up.account.paused() {
			return
		}
		if s.trySend(b) {
			w.wroteUDP(s, w.flow.up, len(b), true)
			return
		}
		// Until the worker drains the queue, all later packets must follow
		// this one, even if the socket becomes writable immediately.
		s.trySend = nil
	}
	// Enqueues are serialized under sessionsMu. A full peer queue should
	// not allocate, copy a large datagram or reserve node-wide capacity.
	if s != nil && len(s.send) == cap(s.send) {
		w.udpStats.failure("queue")
		return
	}
	size := int64(max(len(b), 2048))
	if w.slots.queued.Add(size) > udpQueuedBytes {
		w.udpStats.failure("queue")
		w.slots.queued.Add(-size)
		return
	}
	if s == nil {
		select {
		case w.slots.udp <- struct{}{}:
			ctx, permit, ok := w.admit(peer.Addr())
			if !ok {
				w.rejectObserved("udp", peer, w.udp.LocalAddr(), "limited")
				w.udpStats.failure("limit")
				w.slots.queued.Add(-size)
				<-w.slots.udp
				return
			}
			w.slots.opened.Add(1)
			s = &udpSession{sample: w.udpStats.begin(), peer: peer, send: make(chan *datagram, 64), ctx: ctx, permit: permit}
			if w.slots.recorder.Load() != nil {
				s.sample.audit = w.observe("udp", peer.String(), w.udp.LocalAddr().String())
			}
			w.sessions[peer] = s
			w.wg.Go(func() { w.runSession(s) })
		default:
			w.udpStats.failure("capacity")
			w.slots.queued.Add(-size)
			return
		}
	}
	var p *datagram
	if len(b) > 2048 {
		p = &datagram{b: make([]byte, len(b))}
	} else {
		p = datagrams.Get().(*datagram)
		p.b = p.b[:len(b)]
	}
	copy(p.b, b)
	select {
	case s.send <- p:
	default:
		w.udpStats.failure("queue")
		w.release(p)
	}
}

// A DNS refresh can revoke a peer while a datagram is queued, or while
// replies are still arriving without new client traffic. Static ACL changes
// that remove an address already cancel the listener and its sessions.
func (w *worker) udpPeerActive(s *udpSession) bool {
	policy := w.policy.Load()
	return s.ctx.Err() == nil && (policy.AccessGroup == "" || policy.accepts(s.peer.Addr()))
}

func (w *worker) wroteUDP(s *udpSession, l lane, n int, complete bool) {
	// Count whole datagrams (including successful empty frames) separately
	// from bytes actually written before a transport error.
	if complete {
		if l.down {
			w.udpStats.downPackets.Add(1)
		} else {
			w.udpStats.upPackets.Add(1)
		}
	}
	if n <= 0 {
		return
	}
	s.sample.add(l.down, n)
	l.permit = s.permit
	l.add(n)
	w.recordSource(s.peer.Addr(), l.down, n)
}

func (w *worker) runSession(s *udpSession) {
	defer s.sample.finish()
	phase := "dial_failed"
	defer func() { s.sample.audit.finish(phase) }()
	defer s.permit.close()
	defer func() {
		w.sessionsMu.Lock()
		delete(w.sessions, s.peer)
		close(s.send)
		w.sessionsMu.Unlock()
		for p := range s.send {
			w.release(p)
		}
		<-w.slots.udp
	}()
	remote, err := w.dialTarget(s.ctx, "udp", s.peer.Addr())
	if err != nil {
		w.udpStats.failedDial(err)
		return
	}
	s.sample.audit.connected(remote)
	phase = "closed"
	if n, ok := remote.(*nativeConn); ok {
		remote = n.Conn
		closeFlow := context.AfterFunc(n.retire, func() { n.Close() })
		defer closeFlow()
	}
	s.sample.connected()
	stop := context.AfterFunc(s.ctx, func() { remote.Close() })
	defer stop()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer remote.Close()
		buf := packets.Get().(*[maxDatagram]byte)
		defer packets.Put(buf)
		var readExpiry udpExpiry
		for {
			readExpiry.update(remote.SetReadDeadline)
			n, err := remote.Read(buf[:])
			if err != nil || !w.udpPeerActive(s) {
				return
			}
			if !w.flow.down.packet(n) {
				w.udpStats.failure("limit")
				continue
			}
			allowed, reservation := w.flow.down.guard.authorize(time.Now(), true, true, n)
			if allowed != n {
				w.udpStats.failure("limit")
				reservation.finish(0)
				continue
			}
			sent, err := w.udp.WriteToUDPAddrPort(buf[:n], s.peer)
			reservation.finish(sent)
			complete := err == nil && sent == n
			w.wroteUDP(s, w.flow.down, sent, complete)
			if !complete {
				return
			}
		}
	}()
	defer func() { remote.Close(); <-done }()
	var writeExpiry udpExpiry
	var attempt func([]byte) bool
	// Quota reservations can require storage I/O. Never do those on the
	// shared listener, or skip them just because a socket is writable.
	if w.flow.up.guard == nil {
		attempt = newUDPAttempt(remote, &writeExpiry)
	}
	for {
		select {
		case <-done:
			return
		case <-s.ctx.Done():
			return
		case p := <-s.send:
			if !w.udpPeerActive(s) {
				w.release(p)
				return
			}
			if w.flow.up.account.paused() {
				w.udpStats.failure("limit")
				w.release(p)
				continue
			}
			writeExpiry.update(remote.SetDeadline)
			allowed, reservation := w.flow.up.guard.authorize(time.Now(), false, true, len(p.b))
			if allowed != len(p.b) {
				w.udpStats.failure("limit")
				reservation.finish(0)
				w.release(p)
				continue
			}
			n, err := remote.Write(p.b)
			reservation.finish(n)
			complete := err == nil && n == len(p.b)
			w.wroteUDP(s, w.flow.up, n, complete)
			w.release(p)
			if !complete {
				return
			}
			if attempt != nil && len(s.send) == 0 {
				w.sessionsMu.Lock()
				if len(s.send) == 0 {
					s.trySend = attempt
				}
				w.sessionsMu.Unlock()
			}
		}
	}
}

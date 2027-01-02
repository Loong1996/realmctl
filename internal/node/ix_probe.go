package node

import (
	"context"
	"encoding/hex"
	"io"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Loong1996/HopAxis/v2/internal/identity"
	"github.com/Loong1996/HopAxis/v2/internal/spec"
)

// A single bounded lease, never persisted. Stop and release its socket before
// applying a real assignment, even if the probe is still waiting for its peer.
type ixProbe struct {
	lease   ixPortLease
	id      string
	cancel  context.CancelFunc
	done    chan struct{}
	updates chan spec.IXReport
	wake    chan struct{}
	last    *spec.IXReport
}

func (x *ixProbe) close() {
	if x.cancel != nil {
		x.cancel()
		<-x.done
	}
	*x = ixProbe{}
}

func (n *Node) ixReport(r *spec.Report) {
	if len(r.Status.Drivers) >= spec.MaxNodeCapabilities {
		return
	}
	r.Status.Drivers = append(r.Status.Drivers, spec.IXFeature)
	if len(r.Status.Drivers) < spec.MaxNodeCapabilities {
		r.Status.Drivers = append(r.Status.Drivers, spec.PathProbeFeature)
	}
	if !n.negotiated(spec.IXFeature) {
		return
	}
	x := &n.ix
	for {
		select {
		case v := <-x.updates:
			if v.Phase == "done" && x.lease.port > 0 && v.ID == x.id {
				n.keepIXPort(v.ID, x.lease, v.Sources)
			}
			x.last = &v
		default:
			r.IX = x.last
			if r.IX != nil && !n.negotiated(spec.PathProbeFeature) {
				v := *r.IX
				v.Destinations = nil
				r.IX = &v
			}
			return
		}
	}
}

func (n *Node) ixReply(ctx context.Context, reply spec.Reply) {
	x, c := &n.ix, reply.IX
	if c == nil || c.ID == "" || !slices.Contains(reply.Features, spec.IXFeature) || reply.Diverged ||
		reply.Target != nil || reply.Maintenance != nil || reply.Carrier != nil || reply.Probe != nil ||
		c.Generation != n.applied.Generation || !validIXCommand(*c) {
		if x.cancel != nil {
			x.close()
		}
		return
	}
	if x.id == c.ID {
		return
	}
	x.close()
	child, cancel := context.WithDeadline(ctx, c.Expires)
	x.id, x.cancel = c.ID, cancel
	if c.Receive {
		x.lease = ixPortLease{bind: c.Host, network: c.Network, port: c.Port, until: time.Now().Add(10 * time.Minute)}
	}
	x.done = make(chan struct{})
	x.wake = make(chan struct{}, 1)
	x.updates = make(chan spec.IXReport, 2)
	publish := func(v spec.IXReport) {
		v.ID = c.ID
		x.updates <- v
		select {
		case x.wake <- struct{}{}:
		default:
		}
	}
	go func() {
		defer close(x.done)
		defer cancel()
		var result spec.IXReport
		if c.Receive {
			result = receiveIX(child, *c, func() { publish(spec.IXReport{Phase: "ready"}) })
		} else {
			result = sendIX(child, *c)
		}
		if len(result.Proofs) == spec.IXSamples {
			result.Phase = "done"
		} else {
			result = spec.IXReport{Phase: "failed"}
		}
		publish(result)
	}()
}

func validIXCommand(c spec.IXCommand) bool {
	if ttl := time.Until(c.Expires); ttl <= 0 || ttl > 40*time.Second || len(c.ID) == 0 || len(c.ID) > 64 || len(c.Tickets) != spec.IXSamples ||
		c.Port < 1024 || c.Port > 65535 || c.Host == "" || len(c.Host) > 253 || strings.ContainsAny(c.Host, "/%[] \r\n\t") {
		return false
	}
	switch c.Network {
	case "tcp4", "udp4", "tcp6", "udp6":
	default:
		return false
	}
	if c.Receive {
		ip, err := netip.ParseAddr(c.Host)
		if err != nil || ip.Is4In6() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.Is4() != (c.Network[3] == '4') {
			return false
		}
	}
	for _, s := range c.Tickets {
		if b, e := hex.DecodeString(s); e != nil || len(b) != 32 {
			return false
		}
	}
	return true
}

// The IX sees only hashes of single-use tickets. The sender receives the
// originals over its management connection. Both report the same fresh
// return value over independent authenticated sessions. Never echo traffic.
func (c *ixReceiver) accept(raw []byte, addr netip.Addr, reply func([]byte) (int, error)) (bool, error) {
	if len(raw) != 64 || !addr.IsValid() || addr.IsUnspecified() || addr.IsMulticast() || addr.IsLinkLocalUnicast() || addr.Zone() != "" {
		return false, nil
	}
	h := identity.Hash(string(raw))
	for i, ticket := range c.tickets {
		if !identity.Matches(h, ticket) {
			continue
		}
		if c.result.Proofs[i] != "" {
			return false, nil
		}
		proof := identity.Hash(identity.Random())
		// A lease may only be retained after every proof was actually sent.
		// A short write must not turn an interrupted probe into a successful sample.
		if n, err := reply([]byte(proof)); err != nil {
			return false, err
		} else if n != len(proof) {
			return false, io.ErrShortWrite
		}
		c.result.Proofs[i], c.result.Sources[i] = proof, addr.Unmap().String()
		c.count++
		return true, nil
	}
	return false, nil
}

type ixReceiver struct {
	tickets []string
	count   int
	result  spec.IXReport
}

func receiveIX(ctx context.Context, c spec.IXCommand, ready func()) spec.IXReport {
	var empty spec.IXReport
	v := ixReceiver{tickets: c.Tickets, result: spec.IXReport{Sources: make([]string, spec.IXSamples), Proofs: make([]string, spec.IXSamples)}}
	ep := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	var lc net.ListenConfig
	var buf [65]byte
	if c.Network[:3] == "udp" {
		sock, err := lc.ListenPacket(ctx, c.Network, ep)
		if err != nil {
			return empty
		}
		defer sock.Close()
		defer context.AfterFunc(ctx, func() { sock.Close() })()
		sock.SetDeadline(c.Expires)
		ready()
		for i := 0; i < 64 && v.count < spec.IXSamples; i++ {
			n, a, err := sock.ReadFrom(buf[:])
			if err != nil {
				return empty
			}
			if _, err := v.accept(buf[:n], a.(*net.UDPAddr).AddrPort().Addr(), func(proof []byte) (int, error) {
				return sock.WriteTo(proof, a)
			}); err != nil {
				return empty
			}
		}
	} else {
		ln, err := lc.Listen(ctx, c.Network, ep)
		if err != nil {
			return empty
		}
		defer ln.Close()
		defer context.AfterFunc(ctx, func() { ln.Close() })()
		ln.(*net.TCPListener).SetDeadline(c.Expires)
		ready()
		for i := 0; i < 32 && v.count < spec.IXSamples; i++ {
			conn, err := ln.Accept()
			if err != nil {
				return empty
			}
			// Only fixed-size challenge frames, never a relay or an echo.
			stop := context.AfterFunc(ctx, func() { conn.Close() })
			conn.SetDeadline(time.Now().Add(1500 * time.Millisecond))
			// A deferred dial must not deliver probe bytes to a different
			// service which has since occupied this port.
			if _, err = io.WriteString(conn, identity.Hash("ix-ready/"+c.Tickets[0])); err == nil {
				_, err = io.ReadFull(conn, buf[:64])
			}
			var replyErr error
			if err == nil {
				_, replyErr = v.accept(buf[:64], conn.RemoteAddr().(*net.TCPAddr).AddrPort().Addr(), conn.Write)
			}
			stop()
			conn.Close()
			if replyErr != nil {
				return empty
			}
		}
	}
	if v.count != spec.IXSamples {
		return empty
	}
	return v.result
}

func ixDestinations(ctx context.Context, c spec.IXCommand) []netip.Addr {
	// Resolve once with the same local DNS view as business traffic, then
	// dial only the numeric results. Never follow proxies or redirects.
	ip, err := netip.ParseAddr(c.Host)
	addresses := []netip.Addr{ip}
	if err != nil {
		addresses, err = net.DefaultResolver.LookupNetIP(ctx, "ip"+c.Network[3:], c.Host)
		if err != nil || len(addresses) > 64 {
			return nil
		}
	}
	var out []netip.Addr
	for _, a := range addresses {
		a = a.Unmap()
		if a.Zone() != "" || a.Is4() != (c.Network[3] == '4') || !(a.IsGlobalUnicast() || a.IsLoopback() && ip == a) {
			continue
		}
		if !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	return out
}

func sendIX(ctx context.Context, c spec.IXCommand) spec.IXReport {
	var result spec.IXReport
	child, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	ips := ixDestinations(child, c)
	if len(ips) == 0 {
		return result
	}
	d := net.Dialer{Timeout: 1500 * time.Millisecond}
	for i, ticket := range c.Tickets {
		dst := netip.AddrPortFrom(ips[i%len(ips)], uint16(c.Port))
		conn, err := d.DialContext(child, c.Network, dst.String())
		if err != nil {
			return spec.IXReport{}
		}
		stop := context.AfterFunc(child, func() { conn.Close() })
		conn.SetDeadline(time.Now().Add(1500 * time.Millisecond))
		var buf [65]byte
		if c.Network[:3] == "tcp" {
			_, err = io.ReadFull(conn, buf[:64])
			if err == nil && !identity.Matches(string(buf[:64]), identity.Hash("ix-ready/"+identity.Hash(c.Tickets[0]))) {
				err = io.ErrUnexpectedEOF
			}
		}
		if err == nil {
			_, err = io.WriteString(conn, ticket)
		}
		if err == nil {
			if c.Network[:3] == "udp" {
				var n int
				n, err = conn.Read(buf[:])
				if n != 64 {
					err = io.ErrUnexpectedEOF
				}
			} else {
				_, err = io.ReadFull(conn, buf[:64])
			}
		}
		stop()
		conn.Close()
		if err != nil {
			return spec.IXReport{}
		}
		if _, err = hex.DecodeString(string(buf[:64])); err != nil {
			return spec.IXReport{}
		}
		result.Proofs = append(result.Proofs, string(buf[:64]))
		result.Destinations = append(result.Destinations, dst.Addr().String())
	}
	return result
}

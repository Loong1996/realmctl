package driver

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"time"

	"github.com/Loong1996/HopAxis/v2/internal/spec"
	"github.com/go-gost/relay"
)

// Use the standard GOST Relay wire library, but expose only CONNECT to a
// finite set of exact destinations. No bind, association, arbitrary proxy,
// serial, or local socket commands are accepted.
func (c *config) prepareTunnel() error {
	t := c.Tunnel
	if t.Protocol != "both" && t.Protocol != "tcp" && t.Protocol != "udp" {
		return errors.New("invalid tunnel payload protocol")
	}
	if t.WireGuardCarrier() {
		if c.wire == nil || c.WireGuard == "" || c.RelayHop || len(c.RelayChain) != 0 || len(c.RelayPaths) != 0 ||
			t.RelayID == "" || t.HasCredentials() || c.exit() && (t.RelayID != c.ID || len(c.hosts) != 1 || len(t.Targets) > 11) {
			return errors.New("GOST TCP requires a dedicated WireGuard peer and no Relay credentials")
		}
	} else {
		if len(t.Username) < 1 || len(t.Username) > 255 || len(t.Password) < 16 || len(t.Password) > 255 {
			return errors.New("missing or invalid tunnel credentials")
		}
		c.tls = &tls.Config{MinVersion: tls.VersionTLS13}
		switch t.Carrier {
		case "", "tls", "wss", "mux-wss":
		case "mux-tls":
			c.tls.NextProtos = []string{relayMuxALPN}
		default:
			return errors.New("unknown GOST relay carrier")
		}
	}
	if c.multiplexed() && !c.exit() {
		// Each prepared exit, prefix hop and alternate path has its own
		// immutable identity. Never reuse an inherited exit session.
		c.mux = &relayMux{}
	}
	if c.exit() {
		if c.Target != "" || c.Protocol != "tcp" || len(t.Targets) == 0 {
			return errors.New("relay exits require TCP and a non-empty destination list")
		}
		c.targets = make(map[string]bool, len(t.Targets))
		for _, target := range t.Targets {
			key, err := c.target(target)
			if err != nil {
				return err
			}
			c.targets[key] = true
		}
		if t.WireGuardCarrier() {
			return nil
		}
		cert, err := tls.X509KeyPair([]byte(t.Cert), []byte(t.Key))
		if err != nil {
			return errors.New("invalid tunnel server key pair")
		}
		leaf, err := x509.ParseCertificate(cert.Certificate[0])
		if err != nil || time.Now().Before(leaf.NotBefore) || time.Now().After(leaf.NotAfter) {
			return errors.New("invalid or expired tunnel server certificate")
		}
		if t.ServerName != "" && leaf.VerifyHostname(t.ServerName) != nil {
			return errors.New("tunnel certificate name mismatch")
		}
		c.tls.Certificates = []tls.Certificate{cert}
		return nil
	}
	if t.Protocol != c.Protocol || (!t.WireGuardCarrier() && t.ServerName == "") || t.Key != "" || t.Cert != "" {
		return errors.New("invalid tunnel client settings")
	}
	// The business destination is dialed only at the exit. It can have
	// the same private IP and port as the entry in a different network.
	host, port, err := parseTarget(c.Target)
	if err != nil {
		return err
	}
	c.Target = net.JoinHostPort(host, strconv.Itoa(port))
	if len(c.RelayChain) == 0 {
		t.Endpoint, err = c.target(t.Endpoint)
		if err != nil {
			return err
		}
	} else {
		// Nested destinations are reached by the preceding Relay. That
		// server enforces its own loop protection and exact target list.
		host, port, err = parseTarget(t.Endpoint)
		if err != nil {
			return err
		}
		t.Endpoint = net.JoinHostPort(host, strconv.Itoa(port))
	}
	if t.WireGuardCarrier() {
		return nil
	}
	c.tls.ServerName = t.ServerName
	c.tls.RootCAs = x509.NewCertPool()
	if !c.tls.RootCAs.AppendCertsFromPEM([]byte(t.CA)) {
		return errors.New("invalid tunnel CA")
	}
	return nil
}

func (c *config) dialRelay(ctx context.Context, d *net.Dialer, network, target string) (net.Conn, error) {
	conn, err := c.relayStream(ctx, d, len(c.relayChain))
	if err != nil {
		return nil, err
	}
	conn, err = c.openRelay(ctx, conn, network, target)
	if rejection, ok := err.(*relayRejection); ok {
		rejection.exit = true
	}
	return conn, err
}

// Build a carrier only through its exact prefix. A pooled session therefore
// never changes the path, even for another exit with the same dial address.
// Every CONNECT, including a nested one, has its own authorization check.
func (c *config) relayStream(ctx context.Context, d *net.Dialer, depth int) (net.Conn, error) {
	next := c
	if depth < len(c.relayChain) {
		next = c.relayChain[depth]
	}
	if next.Tunnel.WireGuardCarrier() && (depth != 0 || c.wire == nil || !c.wire.CanDialGOST(next.Tunnel.Endpoint)) {
		return nil, errors.New("GOST TCP requires an authorized WireGuard direct dial")
	}
	connect := func() (net.Conn, error) {
		var raw net.Conn
		var err error
		switch {
		case depth > 0:
			raw, err = c.relayStream(ctx, d, depth-1)
			if err == nil {
				raw, err = c.relayChain[depth-1].openRelay(ctx, raw, "tcp", next.Tunnel.Endpoint)
			}
		case c.wire != nil:
			raw, err = c.wire.DialContext(ctx, "tcp", next.Tunnel.Endpoint)
		default:
			raw, err = d.DialContext(ctx, "tcp", next.Tunnel.Endpoint)
		}
		if err != nil {
			return nil, err
		}
		return next.clientCarrier(ctx, raw)
	}
	if next.mux != nil {
		return next.mux.open(ctx, connect)
	}
	return connect()
}

type relayRejection struct {
	status byte
	exit   bool
}

func (e *relayRejection) Error() string { return fmt.Sprintf("GOST relay status %d", e.status) }

// WireGuard authenticates the peer. This public identifier pins every
// CONNECT to its listener even when a port is reused by a later revision.
func (c *config) privateRelayID() relay.TunnelID {
	t := c.Tunnel
	id := sha256.Sum256([]byte(spec.GOSTWireGuardFeature + "\x00" + t.Carrier + "\x00" + t.Protocol + "\x00" + t.RelayID))
	return relay.NewPrivateTunnelID(id[:16])
}

func (c *config) openRelay(ctx context.Context, conn net.Conn, network, target string) (net.Conn, error) {
	t := c.Tunnel
	ok := false
	defer func() {
		if !ok {
			conn.Close()
		}
	}()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	_ = conn.SetDeadline(time.Now().Add(dialTimeout))
	addr := new(relay.AddrFeature)
	if err := addr.ParseFrom(target); err != nil {
		return nil, err
	}
	var identity relay.Feature
	if t.WireGuardCarrier() {
		identity = &relay.TunnelFeature{ID: c.privateRelayID()}
	} else {
		identity = &relay.UserAuthFeature{Username: t.Username, Password: t.Password}
	}
	req := relay.Request{Version: relay.Version1, Cmd: relay.CmdConnect, Features: []relay.Feature{identity, addr}}
	if network == "udp" {
		req.Cmd |= relay.FUDP
		req.Features = append(req.Features, &relay.NetworkFeature{Network: relay.NetworkUDP})
	}
	if _, err := req.WriteTo(conn); err != nil {
		return nil, err
	}
	var resp relay.Response
	if _, err := resp.ReadFrom(io.LimitReader(conn, 2048)); err != nil {
		return nil, err
	}
	if resp.Status != relay.StatusOK {
		return nil, &relayRejection{status: resp.Status}
	}
	_ = conn.SetDeadline(time.Time{})
	ok = true
	if network == "udp" {
		return &framedUDP{conn}, nil
	}
	return conn, nil
}

func (c *config) authorize(req *relay.Request) (string, string, byte) {
	if req.Cmd != relay.CmdConnect && req.Cmd != relay.CmdConnect|relay.FUDP {
		return "", "", relay.StatusForbidden
	}
	var auth *relay.UserAuthFeature
	var tunnel *relay.TunnelFeature
	var addr *relay.AddrFeature
	var network *relay.NetworkFeature
	for _, f := range req.Features {
		switch arg := f.(type) {
		case *relay.TunnelFeature:
			if tunnel != nil || !c.Tunnel.WireGuardCarrier() {
				return "", "", relay.StatusBadRequest
			}
			tunnel = arg
		case *relay.UserAuthFeature:
			if auth != nil || c.Tunnel.WireGuardCarrier() {
				return "", "", relay.StatusBadRequest
			}
			auth = arg
		case *relay.AddrFeature:
			if addr != nil {
				return "", "", relay.StatusBadRequest
			}
			addr = arg
		case *relay.NetworkFeature:
			if network != nil {
				return "", "", relay.StatusBadRequest
			}
			network = arg
		default:
			return "", "", relay.StatusBadRequest
		}
	}
	t := c.Tunnel
	if t.WireGuardCarrier() {
		if c.wire == nil || tunnel == nil || tunnel.ID != c.privateRelayID() {
			return "", "", relay.StatusUnauthorized
		}
	} else if auth == nil || subtle.ConstantTimeCompare([]byte(auth.Username), []byte(t.Username))&
		subtle.ConstantTimeCompare([]byte(auth.Password), []byte(t.Password)) != 1 {
		return "", "", relay.StatusUnauthorized
	}
	if addr == nil {
		return "", "", relay.StatusBadRequest
	}
	proto := "tcp"
	if req.Cmd&relay.FUDP != 0 {
		proto = "udp"
	}
	if network != nil {
		switch network.Network {
		case relay.NetworkUDP:
			proto = "udp"
		case relay.NetworkTCP:
			if proto == "udp" {
				return "", "", relay.StatusBadRequest
			}
		default:
			return "", "", relay.StatusForbidden
		}
	}
	key, err := c.target(net.JoinHostPort(addr.Host, strconv.Itoa(int(addr.Port))))
	if err != nil || !c.targets[key] || t.Protocol != "both" && t.Protocol != proto {
		return "", "", relay.StatusForbidden
	}
	return proto, key, relay.StatusOK
}

// Count transport bytes at the exit, including Relay and any TLS overhead.
// WireGuard's outer packets are outside the userspace TCP stream.
type wireMeter struct {
	net.Conn
	f flow
}

func (m wireMeter) Read(b []byte) (int, error) {
	n, err := m.Conn.Read(b)
	m.f.up.add(n)
	return n, err
}
func (m wireMeter) Write(b []byte) (int, error) {
	n, err := m.Conn.Write(b)
	m.f.down.add(n)
	return n, err
}

func (m wireMeter) CloseWrite() error {
	if half, ok := m.Conn.(interface{ CloseWrite() error }); ok {
		return half.CloseWrite()
	}
	return nil
}

func (w *worker) serveRelay(raw net.Conn) {
	f := w.flow
	if w.cfg.Meter {
		raw = wireMeter{raw, flow{up: lane{count: f.up.count}, down: lane{count: f.down.count}}}
		f.up.count, f.down.count = nil, nil
	}
	client, err := w.cfg.serverCarrier(w.ctx, raw)
	if err != nil {
		w.tcpStats.failure("setup")
		return
	}
	defer client.Close()
	if w.cfg.multiplexed() {
		w.serveRelayMux(client, f)
		return
	}
	w.serveRequest(client, f)
}
func (w *worker) serveRequest(client net.Conn, f flow) {
	_ = client.SetDeadline(time.Now().Add(dialTimeout))
	var req relay.Request
	if _, err := req.ReadFrom(io.LimitReader(client, 2048)); err != nil {
		return
	}
	network, target, status := w.policy.Load().authorize(&req)
	reply := func(code byte) error {
		resp := relay.Response{Version: relay.Version1, Status: code}
		_, err := resp.WriteTo(client)
		return err
	}
	if status != relay.StatusOK {
		w.tcpStats.failure("protocol")
		_ = reply(status)
		return
	}
	m := &w.tcpStats
	if network == "udp" {
		m = &w.udpStats
	}
	sample := m.begin()
	defer sample.finish()
	if w.slots.recorder.Load() != nil && client.RemoteAddr() != nil && client.LocalAddr() != nil {
		sample.audit = w.observe(network, client.RemoteAddr().String(), client.LocalAddr().String())
	}
	phase := "dial_failed"
	defer func() { sample.audit.finish(phase) }()
	remote, err := w.dial(network, target)
	if err != nil {
		m.failedDial(err)
		_ = reply(relay.StatusHostUnreachable)
		return
	}
	sample.audit.connected(remote)
	phase = "closed"
	defer remote.Close()
	if err := reply(relay.StatusOK); err != nil {
		m.failure("setup")
		return
	}
	sample.connected()
	f.up.sample, f.down.sample = sample, sample
	_ = client.SetDeadline(time.Time{})
	if network == "udp" {
		w.pipeDatagrams(&framedUDP{client}, remote, f)
		return
	}
	pipeTCP(w.ctx, client, remote, f)
}

// GOST Relay carries UDP datagrams as a big-endian length and a payload
// over the authenticated stream. One stream maps to one destination.
type framedUDP struct{ net.Conn }

func (c *framedUDP) Read(b []byte) (int, error) {
	var head [2]byte
	if _, err := io.ReadFull(c.Conn, head[:]); err != nil {
		return 0, err
	}
	n := int(binary.BigEndian.Uint16(head[:]))
	if n > len(b) {
		return 0, io.ErrShortBuffer
	}
	return io.ReadFull(c.Conn, b[:n])
}
func (c *framedUDP) Write(b []byte) (int, error) {
	if len(b) > maxDatagram {
		return 0, io.ErrShortBuffer
	}
	var head [2]byte
	binary.BigEndian.PutUint16(head[:], uint16(len(b)))
	if n, err := c.Conn.Write(head[:]); err != nil {
		return 0, err
	} else if n != len(head) {
		return 0, io.ErrShortWrite
	}
	// The length header is the complete frame for an empty datagram.
	if len(b) == 0 {
		return 0, nil
	}
	n, err := c.Conn.Write(b)
	if n != len(b) && err == nil {
		err = io.ErrShortWrite
	}
	return n, err
}

func (w *worker) pipeDatagrams(client, server net.Conn, f flow) {
	select {
	case w.slots.udp <- struct{}{}:
		defer func() { <-w.slots.udp }()
	default:
		return
	}
	stop := context.AfterFunc(w.ctx, func() { server.Close() })
	defer stop()
	copyPackets := func(dst, src net.Conn, l lane) {
		defer dst.Close()
		defer src.Close()
		b := packets.Get().(*[maxDatagram]byte)
		defer packets.Put(b)
		var readExpiry, writeExpiry udpExpiry
		for {
			readExpiry.update(src.SetReadDeadline)
			n, err := src.Read(b[:])
			if err != nil {
				return
			}
			if !l.packet(n) {
				continue
			}
			writeExpiry.update(dst.SetDeadline)
			written, err := dst.Write(b[:n])
			l.add(written)
			l.sample.add(l.down, written)
			if err != nil {
				return
			}
		}
	}
	done := make(chan struct{})
	go func() { defer close(done); copyPackets(server, client, f.up) }()
	copyPackets(client, server, f.down)
	<-done
}

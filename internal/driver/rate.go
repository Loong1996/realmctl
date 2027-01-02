package driver

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"
)

const (
	maxMbps     = 1_000_000
	maxDatagram = 65535
	streamChunk = 32 << 10
)

type ceilings struct{ up, down *rate.Limiter }

func makeCeilings(up, down int) ceilings {
	return ceilings{bucket(up), bucket(down)}
}

func bucket(mbps int) *rate.Limiter {
	if mbps == 0 {
		return nil
	}
	// Always admit one complete UDP datagram. Start nearly empty, then
	// accumulate at most 10 ms of credit or a single large packet.
	bps := int64(mbps) * 125000
	burst := max(maxDatagram, int(bps/100))
	lim := rate.NewLimiter(rate.Limit(bps), burst)
	lim.AllowN(time.Now(), burst-min(burst, int(bps/100)))
	return lim
}

type lane struct {
	sample         *streamSample
	offline        *offlineGuard
	permit         *lease
	account        *accountGate
	listener, node *rate.Limiter
	count          *atomic.Uint64
	dynamic        *adaptive
	guard          *guard
	down           bool
}

func (l lane) wait(ctx context.Context, n int) error {
	if err := l.offline.wait(ctx, n); err != nil {
		return err
	}
	if err := l.account.wait(ctx, n); err != nil {
		return err
	}
	// Wait on the narrow rule first so one limited listener doesn't
	// reserve the entire host's future capacity while waiting on itself.
	if l.listener != nil {
		if err := l.listener.WaitN(ctx, n); err != nil {
			return err
		}
	}
	if limit := l.dynamic.cap(); limit != nil {
		if err := limit.WaitN(ctx, n); err != nil {
			return err
		}
	}
	if l.node != nil {
		if err := l.node.WaitN(ctx, n); err != nil {
			return err
		}
	}
	if l.dynamic != nil && l.dynamic.nic != nil {
		return l.dynamic.nic.wait(ctx, n)
	}
	return nil
}

func (l lane) packet(n int) bool {
	if !l.offline.packet(n) {
		return false
	}
	if l.account == nil && l.listener == nil && l.node == nil && l.dynamic == nil {
		return true
	}
	now := time.Now()
	if !l.account.packet(now, n) {
		return false
	}
	limit := l.dynamic.cap()
	return (l.listener == nil || l.listener.AllowN(now, n)) &&
		(limit == nil || limit.AllowN(now, n)) &&
		(l.node == nil || l.node.AllowN(now, n)) &&
		(l.dynamic == nil || l.dynamic.nic == nil || l.dynamic.nic.limiter.AllowN(now, n))
}

func (l lane) add(n int) {
	l.permit.payload(l.down, n)
	if l.dynamic != nil && l.dynamic.nic == nil {
		l.dynamic.bytes.Add(uint64(n))
	}
	if l.count != nil {
		l.count.Add(uint64(n))
	}
}

type flow struct {
	up, down lane
	clients  *admissions
}

func newFlow(node ceilings, up, down int, c *counter) flow {
	f := flow{up: lane{listener: bucket(up), node: node.up}, down: lane{listener: bucket(down), node: node.down, down: true}}
	if c != nil {
		f.up.count = &c.rx
		f.down.count = &c.tx
	}
	return f
}

type streamWriter struct {
	ctx  context.Context
	dst  net.Conn
	lane lane
}

// Restrict the read size as well as the write size for steady progress
// on slow links.
func (w streamWriter) Write(b []byte) (int, error) {
	if err := w.lane.wait(w.ctx, len(b)); err != nil {
		return 0, err
	}
	if w.lane.account.paused() {
		return 0, errAccountPaused
	}
	allowed, reservation := w.lane.guard.authorize(time.Now(), w.lane.down, false, len(b))
	if allowed == 0 && len(b) > 0 {
		reservation.finish(0)
		return 0, errors.New("entry paused")
	}
	n, err := w.dst.Write(b[:allowed])
	reservation.finish(n)
	w.lane.add(n)
	w.lane.sample.add(w.lane.down, n)
	return n, err
}

var streamBuffers = sync.Pool{New: func() any { return new([streamChunk]byte) }}

// A metered or encrypted connection may sit idle in both directions.
// Grow only after a full initial read, keeping small exchanges on the
// same path through the rate limiter, quota reservation and accounting.
func copySmallStream(dst io.Writer, src net.Conn, size int) (grow bool, err error) {
	buf := firstChunks.Get().(*[1024]byte)
	defer func() {
		clear(buf[:])
		firstChunks.Put(buf)
	}()
	if size <= len(buf) {
		_, err = io.CopyBuffer(dst, struct{ io.Reader }{src}, buf[:size:size])
		return false, err
	}
	for empty := 0; ; {
		n, readErr := src.Read(buf[:])
		if n > 0 {
			written, writeErr := dst.Write(buf[:n])
			if writeErr != nil {
				return false, writeErr
			}
			if written != n {
				return false, io.ErrShortWrite
			}
			empty = 0
		}
		if readErr == io.EOF {
			return false, nil
		}
		if readErr != nil {
			return false, readErr
		}
		if n == len(buf) {
			return true, nil
		}
		if n == 0 {
			empty++
			if empty >= 100 {
				return false, io.ErrNoProgress
			}
		}
	}
}

func copyBufferedStream(dst io.Writer, src net.Conn, size int) error {
	if grow, err := copySmallStream(dst, src, size); !grow {
		return err
	}
	buf := streamBuffers.Get().(*[streamChunk]byte)
	defer func() {
		clear(buf[:]) // A later connection may belong to a different user.
		streamBuffers.Put(buf)
	}()
	_, err := io.CopyBuffer(dst, struct{ io.Reader }{src}, buf[:size])
	return err
}

func copyStream(ctx context.Context, dst, src net.Conn, l lane) error {
	if l.offline.current() == nil && l.account == nil && l.dynamic == nil && (l.guard == nil || (l.guard.book == nil && len(l.guard.wallets) == 0)) && l.node == nil && l.listener == nil && l.count == nil {
		// TLS needs a userspace buffer. Hide TCP's ReaderFrom and WriterTo
		// so they don't fall back to allocating another buffer per direction.
		// Keep io.Copy's kernel fast path for plain TCP pairs.
		_, fromTLS := src.(*tls.Conn)
		_, toTLS := dst.(*tls.Conn)
		if fromTLS || toTLS {
			if l.sample != nil {
				return copyBufferedStream(streamWriter{ctx, dst, l}, src, streamChunk)
			}
			return copyBufferedStream(struct{ io.Writer }{dst}, src, streamChunk)
		}
		return copyObserved(dst, src, l)
	}
	size := streamChunk
	if l.dynamic != nil && l.dynamic.nic != nil {
		// A live connection must still fit the bucket after a rate cut.
		c := l.dynamic.nic
		size = min(size, c.burst(c.cfg.LimitMbps))
	}
	for _, limit := range []*rate.Limiter{l.listener, l.node} {
		if limit != nil {
			size = min(size, int(limit.Limit()/64))
		}
	}
	return copyBufferedStream(streamWriter{ctx, dst, l}, src, size)
}

func pipeTCP(parent context.Context, client, server net.Conn, f flow) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	closeBoth := func() { client.Close(); server.Close() }
	stop := context.AfterFunc(ctx, closeBoth)
	defer stop()
	var wg sync.WaitGroup
	run := func(dst, src net.Conn, l lane) {
		if err := copyStream(ctx, dst, src, l); err != nil && !errors.Is(err, net.ErrClosed) {
			cancel()
			return
		}
		if half, ok := dst.(interface{ CloseWrite() error }); ok {
			_ = half.CloseWrite()
		}
		// A peer can still reply after receiving EOF. Bound the time a
		// completely abandoned half-closed stream can block retirement.
		_ = dst.SetReadDeadline(time.Now().Add(5 * time.Minute))
	}
	wg.Go(func() { run(server, client, f.up) })
	run(client, server, f.down)
	wg.Wait()
}

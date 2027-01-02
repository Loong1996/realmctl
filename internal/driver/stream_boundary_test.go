package driver

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"sync/atomic"
	"testing"
)

// The memory a silent peer holds is the capacity of its outstanding read,
// independent of garbage collection, kernel buffers or the process RSS.
type smallReadConn struct {
	net.Conn
	window int
	source io.Reader
	sink   bytes.Buffer
}

func (c *smallReadConn) Read(b []byte) (int, error) {
	c.window = max(c.window, cap(b))
	return c.source.Read(b)
}
func (c *smallReadConn) Write(b []byte) (int, error) { return c.sink.Write(b) }

func TestBufferedStreamIdleWindow(t *testing.T) {
	for _, n := range []int{0, 8, 1023, 1024, 1025, streamChunk*3 + 17} {
		in := bytes.Repeat([]byte{'t'}, n)
		src := &smallReadConn{source: bytes.NewReader(in)}
		dst := new(smallReadConn)
		var total atomic.Uint64
		var stats flowStats
		sample := stats.begin()
		err := copyStream(t.Context(), dst, src, lane{sample: sample, count: &total})
		sample.finish()
		if err != nil || !bytes.Equal(in, dst.sink.Bytes()) || total.Load() != uint64(n) || stats.up.Load() != uint64(n) {
			t.Fatalf("metered stream length %d, error %v, output %d, billed %d, observed %d", n, err, dst.sink.Len(), total.Load(), stats.up.Load())
		}
		if n < 1024 && src.window > 1024 {
			t.Errorf("metered stream with %d bytes held a %d-byte read window before bulk transfer", n, src.window)
		}
		if n > streamChunk && src.window != streamChunk {
			t.Errorf("bulk stream never grew its read window: %d", src.window)
		}
	}
}

func TestBufferedStreamCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	dst := new(smallReadConn)
	in := &smallReadConn{source: bytes.NewReader([]byte("unused"))}
	limit := bucket(1)
	if err := copyStream(ctx, dst, in, lane{listener: limit}); !errors.Is(err, context.Canceled) || dst.sink.Len() != 0 {
		t.Fatalf("canceled limited stream wrote %d bytes, err=%v", dst.sink.Len(), err)
	}
}

type frameWriter struct {
	net.Conn
	wire           bytes.Buffer
	calls, shortAt int
}

func (w *frameWriter) Write(b []byte) (int, error) {
	w.calls++
	if w.calls == w.shortAt {
		b = b[:len(b)-1]
	}
	return w.wire.Write(b)
}
func TestFramedUDPWriteBoundaries(t *testing.T) {
	w := new(frameWriter)
	c := framedUDP{w}
	// A zero-size datagram is exactly one header. Some stream transports
	// will wait for a matching read even on an empty write.
	if n, err := c.Write(nil); n != 0 || err != nil || w.calls != 1 || !bytes.Equal(w.wire.Bytes(), []byte{0, 0}) {
		t.Errorf("empty frame: n=%d err=%v writes=%d wire=%x", n, err, w.calls, w.wire.Bytes())
	}
	for _, short := range []int{1, 2} {
		w = &frameWriter{shortAt: short}
		c.Conn = w
		if _, err := c.Write([]byte("data")); !errors.Is(err, io.ErrShortWrite) || w.calls != short {
			t.Errorf("truncated write %d: %v (%d writes)", short, err, w.calls)
		}
	}
	w = new(frameWriter)
	c.Conn = w
	if n, err := c.Write(make([]byte, maxDatagram)); err != nil || n != maxDatagram || w.wire.Len() != 2+maxDatagram {
		t.Fatalf("max frame: n=%d err=%v size=%d", n, err, w.wire.Len())
	}
	if _, err := c.Write(make([]byte, maxDatagram+1)); !errors.Is(err, io.ErrShortBuffer) || w.wire.Len() != 2+maxDatagram {
		t.Fatal("oversized frame reached the transport")
	}
}

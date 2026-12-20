package daemon

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"realmctl/internal/apitls"
	"realmctl/internal/console"
)

type publicIssuer interface {
	Cached(string, string, time.Time) (*apitls.Bundle, error)
	Obtain(context.Context, string, string, string) (*apitls.Bundle, error)
}

type certOrder struct {
	next             APIOptions
	persist, renewal bool
	cancel           context.CancelFunc
	started          int64
}

// All fields except pair and orderMu are protected by listenerController.mu.
// Requests use a per-listener atomic pointer. A renewal never has to rebind
// the application port, change OAuth state, or disconnect an event stream.
type certificateState struct {
	issuer  publicIssuer
	orderMu sync.Mutex
	workers sync.WaitGroup
	order   *certOrder
	timer   *time.Timer
	pair    *atomic.Pointer[tls.Certificate]
	bundle  *apitls.Bundle
	warning string
	retryAt *time.Time
}

func (s *certificateState) describe(v *console.ListenerStatus) {
	v.ManagedTLS = true
	v.TLSProblem = s.warning
	v.RetryAt = s.retryAt
	if s.bundle != nil {
		info := s.bundle.Info
		v.TLS = &info
	}
	if job := s.order; job != nil {
		if job.renewal {
			v.Renewing = true
			return
		}
		pending := job.next
		v.Pending = &pending
		v.Revision = console.Revision(struct {
			Active, Pending APIOptions
			Started         int64
		}{v.Config, pending, job.started})
	}
}

func (s *certificateState) stop() {
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	if s.order != nil {
		s.order.cancel()
		s.order = nil
	}
	s.retryAt = nil
}

func (s *certificateState) update(b *apitls.Bundle) {
	s.bundle = b
	s.warning = ""
	s.retryAt = nil
	if b != nil {
		s.pair.Store(&b.Pair)
	}
}

func dynamicTLS(pair *atomic.Pointer[tls.Certificate]) *tls.Config {
	return &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		p := pair.Load()
		if p == nil || !time.Now().Before(p.Leaf.NotAfter) {
			return nil, errors.New("API 证书不可用或已过期")
		}
		return p, nil
	}}
}

func (c *listenerController) prepare(next APIOptions, issued *apitls.Bundle) (*apitls.Bundle, error) {
	if next.Off() {
		return nil, nil
	}
	host, err := next.CertificateHost()
	if err != nil {
		return nil, err
	}
	switch next.TLSMode {
	case apitls.Auto:
		return apitls.Local(c.state.Dir(), host, time.Now())
	case apitls.ACME:
		if issued != nil {
			return issued, nil
		}
		return c.certs.issuer.Cached(c.state.Dir(), host, time.Now())
	default:
		cfg, err := next.TLS()
		if err != nil || cfg == nil {
			return nil, err
		}
		u, _ := url.Parse(next.Origin)
		return apitls.Custom(u.Hostname(), cfg.Certificates[0]), nil
	}
}

func (c *listenerController) schedule() {
	if c.closed || c.certs.order != nil || c.opts.Off() {
		return
	}
	s := &c.certs
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	when := s.retryAt
	if when == nil && s.bundle != nil {
		when = s.bundle.Info.RenewAt
	}
	if when == nil {
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(time.Until(*when), func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.closed || s.timer != timer {
			return
		}
		s.timer = nil
		s.retryAt = nil
		c.renew()
	})
	s.timer = timer
}

func (c *listenerController) retry(err error) {
	s := &c.certs
	s.warning = err.Error()
	at := time.Now().UTC().Add(time.Hour)
	s.retryAt = &at
	c.schedule()
}

func (c *listenerController) renew() {
	switch c.opts.TLSMode {
	case apitls.Auto:
		if c.srv == nil {
			return
		}
		b, err := c.prepare(c.opts, nil)
		if err != nil {
			c.retry(err)
			return
		}
		c.certs.update(b)
		c.schedule()
	case apitls.ACME:
		c.orderCertificate(c.opts, false, c.srv != nil)
	}
}

// The first public order is staged. Persist and switch only after successful
// validation. Failed edits must leave the prior listener and config intact.
func (c *listenerController) orderCertificate(next APIOptions, persist, renewal bool) {
	s := &c.certs
	s.stop()
	s.warning = ""
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	job := &certOrder{next: next, persist: persist, renewal: renewal, cancel: cancel, started: time.Now().UnixNano()}
	s.order = job
	host, _ := next.CertificateHost()
	ip, _, _ := net.SplitHostPort(next.Listen)
	s.workers.Add(1)
	go func() {
		defer s.workers.Done()
		defer cancel()
		// A cancelled worker may still be releasing its HTTP-01 listener.
		s.orderMu.Lock()
		defer s.orderMu.Unlock()
		var b *apitls.Bundle
		err := ctx.Err()
		if err == nil {
			b, err = s.issuer.Obtain(ctx, c.state.Dir(), host, ip)
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.closed || s.order != job {
			return
		}
		s.order = nil
		if err == nil && ctx.Err() != nil {
			err = errors.New("证书申请已超时")
		}
		if err == nil && !c.flags {
			current, e := console.ReadListener(c.state.Dir())
			if e != nil || current != c.opts {
				err = console.ErrChanged
			}
		}
		if err == nil && job.renewal {
			if c.srv == nil || next != c.opts {
				return
			}
			if err = apitls.SavePublic(c.state.Dir(), b); err == nil {
				s.update(b)
				c.schedule()
				return
			}
		} else if err == nil {
			err = c.activate(next, job.persist, b)
			if err == nil {
				return
			}
		}
		if !job.persist {
			c.retry(err)
			return
		}
		s.warning = err.Error()
		c.schedule()
	}()
}

func (c *listenerController) Cancel(revision string) (console.ListenerStatus, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	before := c.stateLocked()
	if c.closed || c.flags || before.Pending == nil || before.Revision != revision {
		return before, console.ErrChanged
	}
	c.certs.stop()
	c.schedule()
	return c.stateLocked(), nil
}

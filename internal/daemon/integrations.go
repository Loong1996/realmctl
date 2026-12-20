package daemon

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"

	"realmctl/internal/api"
	"realmctl/internal/console"
	"realmctl/internal/model"
	"realmctl/internal/store"
)

type APIOptions = console.Listener

// A controller owns only the application listener. A certificate reload,
// bind failure or closed API socket must never stop forwarding.
type listenerController struct {
	mu       sync.Mutex
	state    *store.Store
	service  *api.Server
	flags    bool
	closed   bool
	opts     APIOptions
	srv      *http.Server
	listener net.Listener
	problem  string
}

func (c *listenerController) stateLocked() console.ListenerStatus {
	return console.ListenerStatus{Config: c.opts, Active: c.srv != nil, Flags: c.flags, Revision: console.Revision(c.opts), Problem: c.problem}
}
func (c *listenerController) Status() console.ListenerStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stateLocked()
}
func (c *listenerController) Apply(next APIOptions, rev string) (console.ListenerStatus, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return c.stateLocked(), errors.New("服务正在退出")
	}
	if c.flags {
		return c.stateLocked(), errors.New("当前 API 监听由 serve 启动参数指定。请先移除这些参数并重启服务")
	}
	current, err := console.ReadListener(c.state.Dir())
	if err != nil {
		return c.stateLocked(), err
	}
	if current != c.opts || rev != console.Revision(current) {
		return c.stateLocked(), console.ErrChanged
	}
	if next.Disabled {
		next = current
		next.Disabled = true
	}
	if next == (APIOptions{}) {
		return c.stateLocked(), errors.New("请填写独立 API 配置或明确选择关闭")
	}
	if err = c.activate(next, true); err != nil {
		return c.stateLocked(), err
	}
	return c.stateLocked(), nil
}

func (c *listenerController) bind(addr string) (net.Listener, error) {
	if c.listener != nil && c.opts.Listen == addr {
		// Duplicate the listening socket before replacing the TLS server.
		// An invalid certificate leaves the old listener untouched.
		listener, ok := c.listener.(*net.TCPListener)
		if !ok {
			return nil, errors.New("无法复用原监听")
		}
		file, e := listener.File()
		if e != nil {
			return nil, e
		}
		defer file.Close()
		return net.FileListener(file)
	}
	return net.Listen("tcp", addr)
}
func (c *listenerController) activate(next APIOptions, persist bool) error {
	port, err := next.Port(c.state.Snapshot())
	if err != nil {
		return err
	}
	cfg, err := next.TLS()
	if err != nil {
		return err
	}
	var ln net.Listener
	if !next.Off() {
		ln, err = c.bind(next.Listen)
		if err != nil {
			return errors.New("无法绑定 API 地址，请核对本机 IP、端口占用和服务权限")
		}
	}
	err = c.state.ConfigureListener(port, func(st model.State) error {
		if _, e := next.Port(st); e != nil {
			return e
		}
		if persist {
			return console.SaveListener(c.state.Dir(), next)
		}
		return nil
	})
	if err != nil {
		if ln != nil {
			ln.Close()
		}
		return err
	}
	if c.srv != nil {
		// Close also terminates long-lived SSE streams from a disabled entry.
		_ = c.srv.Close()
		_ = c.listener.Close()
	}
	c.srv, c.listener, c.opts, c.problem = nil, ln, next, ""
	origin := ""
	if ln != nil {
		origin = next.Origin
	}
	handler, err := c.service.IntegrationHandler(origin)
	if err != nil {
		return err
	} // identical validation in next.Port
	if ln == nil {
		return nil
	}
	server := &http.Server{
		Addr: next.Listen, Handler: handler, TLSConfig: cfg,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 65 * time.Second, IdleTimeout: 75 * time.Second, MaxHeaderBytes: 24 << 10,
	}
	c.srv = server
	go c.serve(server, ln)
	return nil
}
func (c *listenerController) serve(server *http.Server, ln net.Listener) {
	var err error
	if server.TLSConfig == nil {
		err = server.Serve(ln)
	} else {
		err = server.ServeTLS(ln, "", "")
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.srv == server && !c.closed {
			c.srv = nil
			c.listener = nil
			c.problem = "第三方 API 监听异常，请核对配置后重新应用"
		}
	}
}
func (c *listenerController) Shutdown(ctx context.Context) {
	c.mu.Lock()
	c.closed = true
	server, ln := c.srv, c.listener
	c.srv, c.listener = nil, nil
	c.mu.Unlock()
	if server != nil {
		_ = server.Shutdown(ctx)
	}
	if ln != nil {
		_ = ln.Close()
	}
}

// StartListener activates the isolated application router for a local instance.
func StartListener(state *store.Store, svc *api.Server, opts APIOptions) (*listenerController, error) {
	c := &listenerController{state: state, service: svc, flags: opts != (APIOptions{})}
	c.mu.Lock()
	defer c.mu.Unlock()
	var err error
	if !c.flags {
		opts, err = console.ReadListener(state.Dir())
	}
	c.opts = opts
	if err == nil {
		err = c.activate(opts, false)
	}
	if err != nil {
		c.problem = err.Error()
	}
	return c, err
}

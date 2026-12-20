package panel

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"realmctl/internal/access"
	"realmctl/internal/console"
	"realmctl/internal/daemon"
	"realmctl/internal/model"
	"realmctl/internal/store"
	"realmctl/internal/web"
)

func Run(dataDir, listen string) error { return RunWithOptions(dataDir, listen, Options{}) }

func RunWithOptions(dataDir, listen string, opts Options) error {
	return runPanel(dataDir, listen, opts, false)
}

func RunManaged(dataDir, listen string, opts Options) error {
	// The core's systemd unit may be active just before its HTTP control
	// socket is ready, particularly after a reboot or a large state restore.
	until := time.Now().Add(10 * time.Second)
	for !controlUp() {
		if time.Now().After(until) {
			return errors.New("等待核心服务就绪超时，请检查 realmctl.service")
		}
		time.Sleep(250 * time.Millisecond)
	}
	return runPanel(dataDir, listen, opts, true)
}

func runPanel(dataDir, listen string, opts Options, managed bool) error {
	account, err := console.Account(dataDir)
	if err != nil {
		return err
	}
	st, err := readState(dataDir)
	if err != nil {
		return err
	}
	if listen == "" {
		listen = st.Settings.APIListen
	}
	if !opts.enabled() && st.Settings.PanelHTTPS {
		opts = Options{HTTPS: true, Cert: st.Settings.PanelCert, Key: st.Settings.PanelKey, Name: st.Settings.PanelName}
	}
	if managed {
		opts.renewManaged = true
		web := console.PanelConfig(st)
		if err = web.Apply(&st); err != nil {
			return err
		}
	}
	if strings.TrimSpace(st.Settings.Token) == "" {
		return fmt.Errorf("数据目录里没有本机控制令牌，先执行一次 realmctl serve")
	}
	if !controlUp() {
		return fmt.Errorf("转发服务没在跑。先执行 realmctl serve，再打开面板")
	}
	password := ""
	if !account.Enabled {
		password, err = newPassword()
		if err != nil {
			return err
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	upstream, err := url.Parse("http://" + daemon.ControlListen)
	if err != nil {
		return err
	}
	proxy := controlProxy(upstream, st.Settings.Token)
	proxy.ModifyResponse = func(res *http.Response) error {
		setFrame(res.Header)
		if !managed && res.StatusCode == http.StatusAccepted && res.Request != nil && res.Request.Method == "POST" {
			switch res.Request.URL.Path {
			case "/api/services/panel/install", "/api/services/panel/start", "/api/services/panel/restart":
				// Free the listening address when handing a foreground panel
				// over to systemd. The control daemon remains online.
				time.AfterFunc(350*time.Millisecond, stop)
			}
		}
		return nil
	}
	srv := &http.Server{
		Addr:              listen,
		Handler:           panelHandler(newPanelAuth(password, newFactors(dataDir), managed), proxy),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       20 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
	scheme := "http"
	if opts.enabled() || st.Settings.PanelHTTPS {
		srv.TLSConfig, err = opts.secure(dataDir, listen)
		if err != nil {
			return err
		}
		scheme = "https"
	} else if h, _, _ := net.SplitHostPort(listen); !net.ParseIP(h).IsLoopback() {
		fmt.Fprintln(os.Stderr, "当前面板为 HTTP 明文连接，远程访问请使用 --https、可信证书或本机监听和 SSH 隧道。")
	}
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return fmt.Errorf("监听 %s：%w", listen, err)
	}
	fmt.Printf("面板 %s://%s\n", scheme, listen)
	if managed {
		defer os.Remove(console.LoginFile)
		if password != "" {
			if err = store.WritePrivate(console.LoginFile, []byte(password+"\n")); err != nil {
				ln.Close()
				return errors.New("无法保存初始面板口令，请检查 systemd 运行目录")
			}
			fmt.Println("面板临时登录已就绪。请在本机运行 realmctl panel password 查看。")
		} else {
			_ = os.Remove(console.LoginFile)
		}
	} else if password != "" {
		fmt.Printf("密码 %s\n", password)
		fmt.Println("用完按 Ctrl+C 关闭。关闭后面板端口和这次的密码一起失效。")
	}
	if account.Enabled {
		fmt.Println("请使用已设置的管理员账号和密码，或个人访问码登录。")
	}

	if managed {
		if err = notifyReady(); err != nil {
			ln.Close()
			return errors.New("无法通知 systemd 面板已就绪，请检查服务单元")
		}
	}
	errCh := make(chan error, 1)
	go func() {
		var err error
		if srv.TLSConfig != nil {
			err = srv.ServeTLS(ln, "", "")
		} else {
			err = srv.Serve(ln)
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			stop()
			return
		}
		errCh <- nil
	}()
	select {
	case <-ctx.Done():
	case err := <-errCh:
		return err
	}
	shut, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = srv.Shutdown(shut)
	fmt.Println("面板已关闭")
	return nil
}

func controlProxy(target *url.URL, owner string) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{Rewrite: func(req *httputil.ProxyRequest) {
		req.SetURL(target)
		authorizeUpstream(req.Out, owner)
	}}
}

func panelHandler(a *panelAuth, proxy *httputil.ReverseProxy) http.Handler {
	f := a.factors
	var attempts access.Failures
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setFrame(w.Header())
		switch {
		case r.URL.Path == "/api/panel/mode" && r.Method == "GET":
			var enabled bool
			if f != nil {
				v, err := console.Account(f.dir)
				enabled = err == nil && v.Enabled
			}
			writeJSON(w, 200, map[string]bool{"named": enabled})
		case r.URL.Path == "/api/health":
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		case strings.HasPrefix(r.URL.Path, "/api/"):
			login := r.URL.Path == "/api/login" && r.Method == http.MethodPost
			if !sameOrigin(r) {
				writeJSON(w, 403, map[string]string{"error": "面板只接受同源请求"})
				return
			}
			if login {
				if attempts.Blocked(r, 12) {
					w.Header().Set("Retry-After", "60")
					writeJSON(w, 429, map[string]string{"error": "登录失败次数过多，请在一分钟后重试"})
					return
				}
				w = &loginResponse{ResponseWriter: w, request: r, failures: &attempts}
			}
			got, form := access.Token(r)
			code := ""
			if login && form {
				var body struct {
					Token    string `json:"token"`
					Username string `json:"username"`
					OTP      string `json:"otp"`
				}
				if readForm(w, r, &body) {
					code = strings.TrimSpace(body.OTP)
					if body.Username != "" {
						a.signIn(w, r, strings.TrimSpace(body.Username), body.Token, code)
						return
					}
					got = strings.TrimSpace(body.Token)
				}
				r.Body = http.NoBody
				r.ContentLength = 0
			}
			local := strings.HasPrefix(r.URL.Path, "/api/panel/")
			if !confidential(r) && (local || strings.HasPrefix(r.URL.Path, "/api/services") || strings.HasPrefix(r.URL.Path, "/api/ssh") || strings.HasPrefix(got, "rcs_")) {
				writeJSON(w, 403, map[string]string{"error": "配置服务和凭据请使用 HTTPS 或 SSH 本机转发"})
				return
			}
			personal := strings.HasPrefix(got, "rctl_") && proxy != nil
			if !personal {
				var v console.Owner
				if f != nil {
					var e error
					v, e = console.Account(f.dir)
					if e != nil {
						panelAuthError(w, e)
						return
					}
				}
				if !a.valid(got, v) || login && v.Enabled {
					writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "登录凭据无效"})
					return
				}
			}
			logout := r.URL.Path == "/api/logout" && r.Method == "POST"
			if logout {
				a.logout(got)
			}
			if !f.allow(w, r, got, code, personal, login) {
				return
			}
			if local {
				a.settings(w, r, got, personal)
				return
			}
			if login && !personal || logout {
				writeJSON(w, 200, map[string]string{"ok": "true"})
				return
			}
			if personal {
				r = r.WithContext(context.WithValue(r.Context(), personalKey{}, got))
			}
			proxy.ServeHTTP(w, r)
		case r.Method == http.MethodGet || r.Method == http.MethodHead:
			web.Serve(w, r)
		default:
			http.NotFound(w, r)
		}
	})
}

type personalKey struct{}

func authorizeUpstream(r *http.Request, owner string) {
	token, ok := r.Context().Value(personalKey{}).(string)
	if !ok {
		token = owner
	}
	r.Header.Del("X-Realmctl-Token")
	r.Header.Del("X-Realmctl-Operator")
	r.Header.Del("Cookie")
	r.Header.Del("Proxy-Authorization")
	r.Header.Set("Authorization", "Bearer "+token)
}

func setFrame(h http.Header) {
	h.Set("Content-Security-Policy", "frame-ancestors 'none'")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func newPassword() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func controlUp() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+daemon.ControlListen+"/api/health", nil)
	if err != nil {
		return false
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode == http.StatusOK
}

func readState(dir string) (model.State, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "state.json"))
	if err != nil {
		return model.State{}, fmt.Errorf("还没有数据。先执行 realmctl serve")
	}
	var st model.State
	if err := json.Unmarshal(raw, &st); err != nil {
		return model.State{}, err
	}
	model.Normalize(&st)
	return st, nil
}

// Type=notify lets "systemctl start" wait for the listener and bootstrap
// credential, and propagate certificate/bind failures to the installer.
func notifyReady() error {
	path := os.Getenv("NOTIFY_SOCKET")
	if path == "" {
		return nil
	}
	if path[0] != '/' && path[0] != '@' {
		return errors.New("invalid systemd socket")
	}
	c, err := net.DialTimeout("unixgram", path, time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	if err = c.SetWriteDeadline(time.Now().Add(time.Second)); err != nil {
		return err
	}
	_, err = c.Write([]byte("READY=1"))
	return err
}

package panel

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	"realmctl/internal/daemon"
	"realmctl/internal/model"
	"realmctl/internal/web"
)

func Run(dataDir, listen string) error { return RunWithOptions(dataDir, listen, Options{}) }

func RunWithOptions(dataDir, listen string, opts Options) error {
	st, err := readState(dataDir)
	if err != nil {
		return err
	}
	if listen == "" {
		listen = st.Settings.APIListen
	}
	if strings.TrimSpace(st.Settings.Token) == "" {
		return fmt.Errorf("数据目录里没有本机控制令牌，先执行一次 realmctl serve")
	}
	if !controlUp() {
		return fmt.Errorf("转发服务没在跑。先执行 realmctl serve，再打开面板")
	}
	password, err := newPassword()
	if err != nil {
		return err
	}
	upstream, err := url.Parse("http://" + daemon.ControlListen)
	if err != nil {
		return err
	}
	proxy := httputil.NewSingleHostReverseProxy(upstream)
	proxy.ModifyResponse = func(res *http.Response) error {
		setFrame(res.Header)
		return nil
	}
	proxy.Director = func(r *http.Request) {
		r.URL.Scheme = upstream.Scheme
		r.URL.Host = upstream.Host
		r.Host = upstream.Host
		authorizeUpstream(r, st.Settings.Token)
	}
	srv := &http.Server{
		Addr:              listen,
		Handler:           handlerWithFactors(password, proxy, newFactors(dataDir)),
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
	fmt.Printf("密码 %s\n", password)
	fmt.Println("用完按 Ctrl+C 关闭。关闭后面板端口和这次的密码一起失效。")

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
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

func handlerWithFactors(password string, proxy *httputil.ReverseProxy, f *factors) http.Handler {
	var attempts access.Failures
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setFrame(w.Header())
		switch {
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
					Token string `json:"token"`
					OTP   string `json:"otp"`
				}
				raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2048))
				_ = r.Body.Close()
				r.Body = http.NoBody
				r.ContentLength = 0
				if err == nil && json.Unmarshal(raw, &body) == nil {
					got = strings.TrimSpace(body.Token)
					code = strings.TrimSpace(body.OTP)
				}
			}
			if strings.HasPrefix(got, "rctl_") && proxy != nil {
				if !f.allow(w, r, got, code, true, login) {
					return
				}
				// The local API checks revocation and scope on every request.
				if r.URL.Path == "/api/logout" {
					writeJSON(w, 200, map[string]bool{"ok": true})
					return
				}
				r = r.WithContext(context.WithValue(r.Context(), personalKey{}, got))
				proxy.ServeHTTP(w, r)
				return
			}
			if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(password)) != 1 {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "登录凭据无效"})
				return
			}
			if !f.allow(w, r, got, code, false, login) {
				return
			}
			if login || r.URL.Path == "/api/logout" {
				writeJSON(w, 200, map[string]string{"ok": "true"})
				return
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

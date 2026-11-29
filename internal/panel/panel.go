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

	"realmctl/internal/daemon"
	"realmctl/internal/model"
	"realmctl/internal/version"
	"realmctl/internal/web"
)

func Run(dataDir, listen string) error {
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
		r.Header.Set("Authorization", "Bearer "+st.Settings.Token)
	}
	srv := &http.Server{
		Addr:              listen,
		Handler:           handler(password, proxy),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       20 * time.Second,
		WriteTimeout:      60 * time.Second,
	}
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		return fmt.Errorf("监听 %s：%w", listen, err)
	}
	fmt.Printf("面板 http://%s\n", listen)
	fmt.Printf("密码 %s\n", password)
	fmt.Println("用完按 Ctrl+C 关闭。关闭后面板端口和这次的密码一起失效。")

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, 1)
	go func() {
		err := srv.Serve(ln)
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

func handler(password string, proxy *httputil.ReverseProxy) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setFrame(w.Header())
		switch {
		case r.URL.Path == "/api/health":
			writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		case r.URL.Path == "/api/login" && r.Method == http.MethodPost:
			if !allowed(r, password) {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "密码不对"})
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
		case strings.HasPrefix(r.URL.Path, "/api/"):
			if !allowed(r, password) {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "密码不对"})
				return
			}
			proxy.ServeHTTP(w, r)
		case r.URL.Path == "/" || r.URL.Path == "/index.html":
			writeFile(w, r, "index.html", "text/html; charset=utf-8")
		case r.URL.Path == "/page.css" || r.URL.Path == "/tokens.css" || r.URL.Path == "/base.css":
			writeFile(w, r, strings.TrimPrefix(r.URL.Path, "/"), "text/css; charset=utf-8")
		case r.URL.Path == "/favicon.ico":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	})
}

func allowed(r *http.Request, password string) bool {
	got := bearer(r)
	if got == "" && r.URL.Path == "/api/login" {
		var body struct {
			Token string `json:"token"`
		}
		raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		_ = json.Unmarshal(raw, &body)
		got = strings.TrimSpace(body.Token)
	}
	if got == "" || len(got) != len(password) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(password)) == 1
}

func bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(strings.ToLower(h), "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return strings.TrimSpace(r.Header.Get("X-Realmctl-Token"))
}

func setFrame(h http.Header) {
	h.Set("Content-Security-Policy", "frame-ancestors 'none'")
	h.Set("X-Frame-Options", "DENY")
}

func writeFile(w http.ResponseWriter, r *http.Request, name, contentType string) {
	var body []byte
	var err error
	if name == "index.html" {
		body, err = web.IndexHTML(version.Current())
	} else {
		body, err = web.File(name)
	}
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(body)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func newPassword() (string, error) {
	buf := make([]byte, 8)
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

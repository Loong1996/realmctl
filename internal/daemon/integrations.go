package daemon

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"realmctl/internal/api"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/store"
)

// APIOptions is opt-in. Only a dedicated router may be exposed to other
// machines. Local HTTP is for an existing TLS-terminating reverse proxy.
type APIOptions struct {
	Listen string `json:"listen"`
	Origin string `json:"origin"`
	Cert   string `json:"cert"`
	Key    string `json:"key"`
}

func loadAPIOptions(dir string, opts APIOptions) (APIOptions, error) {
	if opts != (APIOptions{}) {
		return opts, nil
	}
	path := filepath.Join(dir, "api-listener.json")
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return opts, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Size() > 8192 {
		return opts, errors.New("请检查 api-listener.json 的文件类型、大小和写入权限")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return opts, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&opts) != nil || dec.Decode(new(any)) != io.EOF {
		return opts, errors.New("api-listener.json 配置无效")
	}
	return opts, nil
}
func publicListener(state *store.Store, svc *api.Server, opts APIOptions) (*http.Server, net.Listener, error) {
	opts, err := loadAPIOptions(state.Dir(), opts)
	if err != nil || opts == (APIOptions{}) {
		return nil, nil, err
	}
	addr, port, err := ops.ParseListen(opts.Listen)
	if err != nil || net.ParseIP(addr) == nil || opts.Origin == "" {
		return nil, nil, errors.New("第三方接口需要明确的监听 IP、端口和对外 HTTPS 地址")
	}
	st := state.Snapshot()
	if _, err = ops.PeerListen(st, opts.Listen); err != nil {
		return nil, nil, fmt.Errorf("第三方接口地址不可用，%w", err)
	}
	if _, p, e := ops.ParseListen(st.Settings.PeerListen); e == nil && p == port {
		return nil, nil, errors.New("第三方接口不能与服务器管理端口相同")
	}
	handler, err := svc.IntegrationHandler(opts.Origin)
	if err != nil {
		return nil, nil, err
	}
	srv := &http.Server{Addr: opts.Listen, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 65 * time.Second, IdleTimeout: 75 * time.Second, MaxHeaderBytes: 24 << 10}
	if opts.Cert != "" || opts.Key != "" {
		cert, err := tls.LoadX509KeyPair(opts.Cert, opts.Key)
		if err != nil {
			return nil, nil, fmt.Errorf("读取接口证书失败，%w", err)
		}
		srv.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}}
	} else if !net.ParseIP(addr).IsLoopback() {
		return nil, nil, errors.New("非回环接口必须设置 TLS 证书及私钥")
	}
	ln, err := net.Listen("tcp", opts.Listen)
	if err != nil {
		return nil, nil, err
	}
	err = state.Update(func(st *model.State) error { st.IntegrationPort = port; return nil })
	if err != nil {
		ln.Close()
		return nil, nil, err
	}
	return srv, ln, nil
}

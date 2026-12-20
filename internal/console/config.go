package console

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"realmctl/internal/apitls"
	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/store"
)

type Web struct {
	Listen string `json:"listen"`
	HTTPS  bool   `json:"https"`
	Name   string `json:"tls_name,omitempty"`
	Cert   string `json:"cert,omitempty"`
	Key    string `json:"key,omitempty"`
}

func PanelConfig(st model.State) Web {
	s := st.Settings
	return Web{s.APIListen, s.PanelHTTPS, s.PanelName, s.PanelCert, s.PanelKey}
}
func (p Web) Apply(st *model.State) error {
	host, port, err := ops.ParseListen(p.Listen)
	if err != nil || net.ParseIP(host) == nil || port == 22 {
		return errors.New("请填写面板监听 IP 和端口，不能占用 SSH 的 22 端口")
	}
	if !p.HTTPS && (!net.ParseIP(host).IsLoopback() || p.Cert != "" || p.Key != "" || p.Name != "") {
		return errors.New("常驻面板仅允许在回环地址使用 HTTP，其他地址请开启 HTTPS")
	}
	if p.Cert != "" || p.Key != "" {
		if p.Name != "" {
			return errors.New("自签名名称不能与指定证书同时使用")
		}
		if _, err = LoadPair(p.Cert, p.Key); err != nil {
			return err
		}
	}
	if p.Name != "" {
		if _, err = ops.BusinessHost(p.Name); err != nil {
			return errors.New("请输入自签名证书使用的 IP 或域名")
		}
	}
	if _, err = ops.UpdateSettings(st, ops.SettingsIn{APIListen: &p.Listen, PanelHTTPS: &p.HTTPS}); err != nil {
		return err
	}
	st.Settings.PanelName = p.Name
	st.Settings.PanelCert = p.Cert
	st.Settings.PanelKey = p.Key
	return nil
}

func LoadPair(cert, key string) (tls.Certificate, error) {
	var empty tls.Certificate
	for _, path := range []string{cert, key} {
		if !filepath.IsAbs(path) || len(path) > 4096 || strings.IndexFunc(path, unicode.IsControl) >= 0 {
			return empty, errors.New("证书及私钥均须为服务端的绝对文件路径")
		}
		fi, e := os.Stat(path)
		if e != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0022 != 0 || fi.Size() > 1<<20 || fi.Size() == 0 {
			return empty, errors.New("证书或私钥不存在、大小异常或允许其他用户写入")
		}
	}
	pair, err := tls.LoadX509KeyPair(cert, key)
	if err != nil {
		return empty, errors.New("证书及私钥不匹配或 PEM 格式不正确")
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil || time.Now().Before(leaf.NotBefore) || time.Now().After(leaf.NotAfter) {
		return empty, errors.New("TLS 证书不在有效期内")
	}
	pair.Leaf = leaf
	return pair, nil
}

// The old four-field api-listener.json remains readable. Disabled keeps the
// last configuration so an operator can reactivate it without retyping paths.
type Listener struct {
	Listen      string `json:"listen"`
	Origin      string `json:"origin"`
	Cert        string `json:"cert"`
	Key         string `json:"key"`
	Disabled    bool   `json:"disabled,omitempty"`
	TLSMode     string `json:"tls_mode,omitempty"`
	AcceptTerms bool   `json:"accept_terms,omitempty"`
}
type ListenerStatus struct {
	Config     Listener     `json:"config"`
	Active     bool         `json:"active"`
	Flags      bool         `json:"from_flags"`
	Revision   string       `json:"revision"`
	Problem    string       `json:"problem,omitempty"`
	ManagedTLS bool         `json:"managed_tls,omitempty"`
	TLS        *apitls.Info `json:"tls,omitempty"`
	Pending    *Listener    `json:"pending,omitempty"`
	Renewing   bool         `json:"renewing,omitempty"`
	TLSProblem string       `json:"tls_problem,omitempty"`
	RetryAt    *time.Time   `json:"retry_at,omitempty"`
}

func Revision(value any) string {
	raw, _ := json.Marshal(value)
	d := sha256.Sum256(raw)
	return hex.EncodeToString(d[:])
}
func (l Listener) Off() bool { return l.Disabled || l == (Listener{}) }

func Origin(origin string) (string, error) {
	u, e := url.Parse(origin)
	if e != nil || !integration.ValidateRedirect(origin) || u.Scheme != "https" || u.RawPath != "" || u.Path != "" && u.Path != "/" || u.Hostname() == "" {
		return "", errors.New("请设置不含路径的 HTTPS 接口地址")
	}
	if n := u.Port(); n != "" {
		port, err := strconv.Atoi(n)
		if err != nil || port < 1 || port > 65535 {
			return "", errors.New("对外地址端口无效")
		}
	}
	return "https://" + u.Host, nil
}
func (l Listener) Port(st model.State) (int, error) {
	if l.Off() {
		return 0, nil
	}
	addr, port, err := ops.ParseListen(l.Listen)
	if err != nil || net.ParseIP(addr) == nil || port < 1 || port > 65535 {
		return 0, errors.New("第三方接口需要明确的监听 IP 和端口")
	}
	st.IntegrationPort = 0
	if _, err = ops.PeerListen(st, l.Listen); err != nil {
		return 0, errors.New("第三方接口的端口无效或已被面板、转发或控制接口占用")
	}
	if _, n, e := ops.ParseListen(st.Settings.PeerListen); e == nil && n == port {
		return 0, errors.New("第三方接口不能与服务器管理端口相同")
	}
	if _, err = Origin(l.Origin); err != nil {
		return 0, err
	}
	if _, err = l.CertificateHost(); err != nil {
		return 0, err
	}
	return port, nil
}

// CertificateHost derives the identity from the public origin, not the local
// bind IP, a request Host header or a hostname from a third-party caller.
func (l Listener) CertificateHost() (string, error) {
	if l.Off() {
		return "", nil
	}
	if l.AcceptTerms && l.TLSMode != apitls.ACME {
		return "", errors.New("只有申请可信证书时才需要确认订户协议")
	}
	if l.TLSMode == "" {
		return "", nil
	}
	if l.TLSMode != apitls.Auto && l.TLSMode != apitls.ACME {
		return "", errors.New("请选择自动生成、可信证书或自定义证书")
	}
	if l.Cert != "" || l.Key != "" {
		return "", errors.New("自动管理证书时请移除自定义证书和私钥路径")
	}
	origin, err := Origin(l.Origin)
	if err != nil {
		return "", err
	}
	u, _ := url.Parse(origin)
	host, err := ops.BusinessHost(u.Hostname())
	if l.TLSMode == apitls.Auto && strings.EqualFold(u.Hostname(), "localhost") {
		return "localhost", nil
	}
	if err != nil {
		return "", errors.New("请填写客户端实际访问的域名或 IP，不能使用通配地址")
	}
	if l.TLSMode == apitls.ACME {
		if !l.AcceptTerms {
			return "", errors.New("请先阅读并同意 Let’s Encrypt 订户协议")
		}
		if !integration.ValidDestination(origin) || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") || strings.HasSuffix(host, ".invalid") || strings.HasSuffix(host, ".test") {
			return "", errors.New("申请 Let’s Encrypt 证书需要公网域名或公网 IP，内网请选自动生成")
		}
		_, p, err := ops.ParseListen(l.Listen)
		if err != nil || p == 80 {
			return "", errors.New("申请可信证书时，请为 HTTP-01 验证保留 TCP 80，另选 API 端口")
		}
	}
	return host, nil
}

// DefaultTLS applies only to new CLI input. Never reinterpret a saved
// loopback proxy, an incomplete legacy listener, or a partial file pair.
func (l *Listener) DefaultTLS() {
	if l.TLSMode != "" || l.Cert != "" || l.Key != "" || l.AcceptTerms {
		return
	}
	ip, _, err := net.SplitHostPort(l.Listen)
	if err == nil && net.ParseIP(ip) != nil && !net.ParseIP(ip).IsLoopback() {
		l.TLSMode = apitls.Auto
	}
}

func (l Listener) TLS() (*tls.Config, error) {
	if l.Off() {
		return nil, nil
	}
	if l.TLSMode != "" || l.AcceptTerms {
		return nil, errors.New("托管证书必须由核心服务加载")
	}
	if l.Cert != "" || l.Key != "" {
		pair, e := LoadPair(l.Cert, l.Key)
		if e != nil {
			return nil, e
		}
		return &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}}, nil
	}
	host, _, _ := net.SplitHostPort(l.Listen)
	if !net.ParseIP(host).IsLoopback() {
		return nil, errors.New("非回环接口必须设置 TLS 证书及私钥")
	}
	return nil, nil
}

const activeAPI = "api-listener.json"
const pausedAPI = "api-listener.disabled.json"

// Only managed modes add new fields. Paused configurations are always
// moved out of the active path so a rollback cannot reopen a disabled API.
func ReadListener(dir string) (Listener, error) {
	p := filepath.Join(dir, activeAPI)
	info, e := os.Lstat(p)
	paused := os.IsNotExist(e)
	if paused {
		p = filepath.Join(dir, pausedAPI)
		info, e = os.Lstat(p)
	}
	if os.IsNotExist(e) {
		return Listener{}, nil
	}
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Size() > 8192 {
		return Listener{}, errors.New("请检查 " + filepath.Base(p) + " 的文件类型、大小和写入权限")
	}
	raw, e := os.ReadFile(p)
	var opts Listener
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.DisallowUnknownFields()
	if e != nil || !json.Valid(raw) || !strings.HasPrefix(strings.TrimSpace(string(raw)), "{") || d.Decode(&opts) != nil {
		return Listener{}, errors.New(filepath.Base(p) + " 配置无效")
	}
	opts.Disabled = opts.Disabled || paused
	return opts, nil
}

func SaveListener(dir string, opts Listener) error {
	active, paused := filepath.Join(dir, activeAPI), filepath.Join(dir, pausedAPI)
	out := active
	if opts.Disabled {
		out = paused
	}
	raw, e := json.Marshal(opts)
	if e != nil || len(raw) > 8192 || store.WritePrivate(out, raw) != nil {
		return errors.New("无法保存第三方接口配置，请检查文件权限与磁盘空间")
	}
	if opts.Disabled {
		if err := os.Remove(active); err != nil && !os.IsNotExist(err) {
			return errors.New("未能停用第三方接口，请检查文件权限")
		}
	} else {
		_ = os.Remove(paused)
	}
	return nil
}

type APIController interface {
	Status() ListenerStatus
	Apply(Listener, string) (ListenerStatus, error)
	Cancel(string) (ListenerStatus, error)
}

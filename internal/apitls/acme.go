package apitls

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/acme"
	"realmctl/internal/store"
)

// The production directory is fixed. Neither the listener config nor an
// incoming request can choose a CA, an order identifier or a challenge path.
type Issuer struct {
	directoryURL  string
	httpClient    *http.Client
	roots         *x509.CertPool
	challengePort string
}

func LetsEncrypt() *Issuer {
	return &Issuer{directoryURL: acme.LetsEncryptURL, challengePort: "80", httpClient: &http.Client{
		Timeout:       25 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func accountKey(dir string) (*ecdsa.PrivateKey, error) {
	raw, err := readPrivate(dir, accountFile)
	if err != nil {
		return nil, err
	}
	if raw != nil {
		block, _ := pem.Decode(raw)
		if block != nil {
			parsed, e := x509.ParsePKCS8PrivateKey(block.Bytes)
			if k, ok := parsed.(*ecdsa.PrivateKey); ok && e == nil {
				return k, nil
			}
		}
		return nil, errors.New("无法读取 ACME 账号密钥，请检查 api-tls 备份")
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	pemKey, err := keyPEM(key)
	if err != nil {
		return nil, err
	}
	if err = store.WritePrivate(filepath.Join(dir, accountFile), pemKey); err != nil {
		return nil, errors.New("无法保存 ACME 账号密钥")
	}
	return key, nil
}

func (i *Issuer) verify(host string, pair tls.Certificate, now time.Time) (*Bundle, error) {
	invalid := errors.New("可信证书与访问地址不符、已过期或证书链不受信任，请检查系统时间和根证书库")
	if pair.Leaf == nil || pair.Leaf.IsCA || len(pair.Leaf.DNSNames)+len(pair.Leaf.IPAddresses) != 1 {
		return nil, invalid
	}
	opts := x509.VerifyOptions{Roots: i.roots, Intermediates: x509.NewCertPool(), DNSName: host, CurrentTime: now}
	for _, der := range pair.Certificate[1:] {
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			return nil, invalid
		}
		opts.Intermediates.AddCert(cert)
	}
	if _, err := pair.Leaf.Verify(opts); err != nil {
		return nil, invalid
	}
	return describe(ACME, host, pair, nil), nil
}

func (i *Issuer) Cached(data, host string, now time.Time) (*Bundle, error) {
	dir, err := directory(data)
	if err != nil {
		return nil, err
	}
	pair, err := savedPair(dir, publicFile)
	if err != nil || pair.Leaf == nil {
		return nil, err
	}
	if !now.Before(pair.Leaf.NotAfter) || pair.Leaf.VerifyHostname(host) != nil {
		return nil, nil
	}
	return i.verify(host, pair, now)
}

func SavePublic(data string, b *Bundle) error {
	dir, err := directory(data)
	if err != nil {
		return err
	}
	return writePair(dir, publicFile, b.Pair)
}

func acmeError(stage string, err error) error {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return errors.New("证书申请超时或已取消，请稍后重试")
	}
	if _, limited := acme.RateLimit(err); limited {
		return errors.New("证书机构已限制申请频率，请稍后再试")
	}
	return fmt.Errorf("向 Let’s Encrypt %s失败，请检查网络、系统时间和证书机构的签发条件", stage)
}

// Obtain only runs for an explicitly opted-in ACME listener. Its caller
// serializes orders, supplies a deadline and commits the result if still wanted.
func (i *Issuer) Obtain(ctx context.Context, data, host, bindIP string) (*Bundle, error) {
	dir, err := directory(data)
	if err != nil {
		return nil, err
	}
	key, err := accountKey(dir)
	if err != nil {
		return nil, err
	}
	client := &acme.Client{Key: key, HTTPClient: i.httpClient, DirectoryURL: i.directoryURL, UserAgent: "realmctl"}
	if _, err = client.Register(ctx, &acme.Account{}, acme.AcceptTOS); err != nil && !errors.Is(err, acme.ErrAccountAlreadyExists) {
		return nil, acmeError("注册", err)
	}
	ids := acme.DomainIDs(host)
	var options []acme.OrderOption
	if net.ParseIP(host) != nil {
		ids = acme.IPIDs(host)
		options = append(options, acme.WithOrderIssuanceProfile("shortlived"))
	}
	order, err := client.AuthorizeOrder(ctx, ids, options...)
	if err != nil {
		return nil, acmeError("创建订单", err)
	}
	for _, u := range order.AuthzURLs {
		a, err := client.GetAuthorization(ctx, u)
		if err != nil {
			return nil, acmeError("获取验证请求", err)
		}
		if a.Identifier != ids[0] || a.Wildcard {
			return nil, errors.New("证书验证对象与指定地址不一致")
		}
		if a.Status == acme.StatusValid {
			continue
		}
		if err = i.validateHTTP(ctx, client, a, host, bindIP); err != nil {
			return nil, err
		}
	}
	order, err = client.WaitOrder(ctx, order.URI)
	if err != nil {
		return nil, acmeError("等待域名或 IP 验证", err)
	}
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	dns, ips := names(host)
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{DNSNames: dns, IPAddresses: ips}, leafKey)
	if err != nil {
		return nil, err
	}
	chain, _, err := client.CreateCertFromOrder(ctx, order, csr, true)
	if err != nil {
		return nil, acmeError("签发", err)
	}
	if len(chain) == 0 {
		return nil, errors.New("证书机构未返回证书")
	}
	leaf, err := x509.ParseCertificate(chain[0])
	if err != nil {
		return nil, errors.New("无法解析签发的证书")
	}
	if !leafKey.PublicKey.Equal(leaf.PublicKey) {
		return nil, errors.New("证书机构返回的证书与私钥不匹配")
	}
	return i.verify(host, tls.Certificate{PrivateKey: leafKey, Certificate: chain, Leaf: leaf}, time.Now())
}

// Only the exact HTTP-01 proof is served here. Never forward this port to
// the API, serve files or alter firewall settings.
func (i *Issuer) validateHTTP(ctx context.Context, client *acme.Client, a *acme.Authorization, host, bindIP string) error {
	var challenge *acme.Challenge
	for _, ch := range a.Challenges {
		if ch.Type == "http-01" {
			challenge = ch
			break
		}
	}
	if challenge == nil || challenge.Token == "" {
		return errors.New("证书机构未提供 HTTP-01 验证")
	}
	response, err := client.HTTP01ChallengeResponse(challenge.Token)
	if err != nil {
		return acmeError("准备验证", err)
	}
	path := client.HTTP01ChallengePath(challenge.Token)
	ln, err := net.Listen("tcp", net.JoinHostPort(bindIP, i.challengePort))
	if err != nil {
		return errors.New("无法临时监听 TCP 80，请检查端口占用及绑定权限，或使用反向代理或自动生成证书")
	}
	srv := &http.Server{Handler: proofHandler(host, path, response), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, MaxHeaderBytes: 8 << 10}
	srv.SetKeepAlivesEnabled(false)
	defer srv.Close()
	defer ln.Close()
	go func() { _ = srv.Serve(ln) }()
	if _, err = client.Accept(ctx, challenge); err != nil {
		return acmeError("提交验证", err)
	}
	if _, err = client.WaitAuthorization(ctx, a.URI); err != nil {
		return errors.New("HTTP-01 验证失败，请检查域名或公网 IP 指向本机，并确保外部可直达 TCP 80")
	}
	return nil
}

func proofHandler(host, path, response string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := r.Host
		if h, _, e := net.SplitHostPort(name); e == nil {
			name = h
		}
		name = strings.Trim(name, "[]")
		if r.Method != http.MethodGet || !strings.EqualFold(name, host) || r.RequestURI != path {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, response)
	})
}

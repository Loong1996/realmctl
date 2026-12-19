package panel

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Options struct {
	HTTPS           bool
	Cert, Key, Name string
}

func (o Options) enabled() bool { return o.HTTPS || o.Cert != "" || o.Key != "" || o.Name != "" }

// The web certificate is never the peer identity. It is safe to renew the
// web certificate without changing any server pairing.
func (o Options) certificate(dir, listen string) (tls.Certificate, error) {
	if o.Cert != "" || o.Key != "" {
		if o.Cert == "" || o.Key == "" {
			return tls.Certificate{}, errors.New("--cert 和 --key 必须同时指定")
		}
		return tls.LoadX509KeyPair(o.Cert, o.Key)
	}
	path := filepath.Join(dir, "panel-https.pem")
	name := strings.TrimSpace(o.Name)
	if len(name) > 253 || strings.ContainsAny(name, " /\\,\n\r\t@*") || strings.Contains(name, ":") && net.ParseIP(name) == nil {
		return tls.Certificate{}, errors.New("--tls-name 只填写访问面板的 IP 或域名")
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		raw, err = makeCertificate(listen, name)
		if err != nil {
			return tls.Certificate{}, err
		}
		f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return tls.Certificate{}, e
		}
		_, err = f.Write(raw)
		if e = f.Close(); err == nil {
			err = e
		}
		if err != nil {
			os.Remove(path)
		}
	}
	if err != nil {
		return tls.Certificate{}, err
	}
	pair, err := tls.X509KeyPair(raw, raw)
	if err != nil {
		return pair, fmt.Errorf("无法读取独立的面板证书：%w", err)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return pair, err
	}
	if time.Now().After(leaf.NotAfter) || name != "" && leaf.VerifyHostname(name) != nil {
		return pair, errors.New("现有面板证书与访问地址不符或已过期，请指定 --cert 和 --key，或备份并移走 panel-https.pem 后重新生成")
	}
	return pair, nil
}
func makeCertificate(listen, name string) ([]byte, error) {
	// Browsers advertise P-256 support even when the peer certificate
	// algorithm used for daemon links is not accepted for a web server.
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 126))
	if err != nil {
		return nil, err
	}
	now := time.Now()
	cert := x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "realmctl panel"},
		NotBefore: now.Add(-5 * time.Minute), NotAfter: now.AddDate(1, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:    []string{"localhost"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")}}
	host, _, _ := net.SplitHostPort(listen)
	hostname, _ := os.Hostname()
	for _, n := range []string{host, hostname, name} {
		if ip := net.ParseIP(n); ip != nil {
			if !ip.IsUnspecified() {
				cert.IPAddresses = append(cert.IPAddresses, ip)
			}
		} else if n != "" {
			cert.DNSNames = append(cert.DNSNames, n)
		}
	}
	if addrs, e := net.InterfaceAddrs(); e == nil {
		for _, addr := range addrs {
			if ip, ok := addr.(*net.IPNet); ok && ip.IP.IsGlobalUnicast() {
				cert.IPAddresses = append(cert.IPAddresses, ip.IP)
			}
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, &cert, &cert, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	pk, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	return append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pk})...), nil
}
func (o Options) secure(dir, listen string) (*tls.Config, error) {
	pair, err := o.certificate(dir, listen)
	if err != nil {
		return nil, err
	}
	if o.Cert == "" {
		fmt.Printf("使用自签名面板证书，请在可信终端核对证书 SHA-256 指纹 %X。公网建议使用受信任的证书。\n", sha256.Sum256(pair.Certificate[0]))
	}
	return &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{pair}}, nil
}

// Package apitls manages the independent application listener's credentials.
// It never uses the panel, peer or SSH identity.
package apitls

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

	"realmctl/internal/store"
)

const (
	Auto        = "auto"
	ACME        = "acme"
	Files       = "files"
	localFile   = "local.pem"
	rootFile    = "issuer.pem"
	publicFile  = "public.pem"
	accountFile = "account.pem"
)

// Info contains only public material, derived from parsed certificates, never
// a PEM copied from disk (a file may contain both a certificate and its key).
type Info struct {
	Mode          string     `json:"mode"`
	Host          string     `json:"host"`
	Expires       time.Time  `json:"expires_at"`
	Fingerprint   string     `json:"fingerprint"`
	Certificate   string     `json:"certificate_pem"`
	CAFingerprint string     `json:"ca_fingerprint,omitempty"`
	CA            string     `json:"ca_pem,omitempty"`
	CAExpires     *time.Time `json:"ca_expires_at,omitempty"`
	RenewAt       *time.Time `json:"renew_at,omitempty"`
}

type Bundle struct {
	Pair tls.Certificate
	Info Info
}

func certPEM(der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}
func fingerprint(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.Raw)
	return fmt.Sprintf("%X", sum[:])
}

func describe(mode, host string, pair tls.Certificate, ca *x509.Certificate) *Bundle {
	leaf := pair.Leaf
	info := Info{Mode: mode, Host: host, Expires: leaf.NotAfter, Fingerprint: fingerprint(leaf), Certificate: string(certPEM(leaf.Raw))}
	if ca != nil {
		info.CA = string(certPEM(ca.Raw))
		info.CAFingerprint = fingerprint(ca)
		info.CAExpires = &ca.NotAfter
	}
	if mode != Files {
		// Start early enough for multiple retries, including short-lived IP certificates.
		lifetime := leaf.NotAfter.Sub(leaf.NotBefore)
		lead := lifetime / 3
		if lifetime <= 10*24*time.Hour {
			lead = lifetime / 2
		}
		next := leaf.NotAfter.Add(-lead)
		info.RenewAt = &next
	}
	return &Bundle{Pair: pair, Info: info}
}

func Custom(host string, pair tls.Certificate) *Bundle { return describe(Files, host, pair, nil) }

func keyPEM(key *ecdsa.PrivateKey) ([]byte, error) {
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), nil
}

// Keep a fixed, bounded set of files. The public name never becomes a path.
func directory(data string) (string, error) {
	dir := filepath.Join(data, "api-tls")
	if err := os.Mkdir(dir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", errors.New("无法创建 API 证书目录")
	}
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() || fi.Mode().Perm()&0077 != 0 {
		return "", errors.New("请检查 api-tls 目录，应为权限 0700 的独立目录")
	}
	return dir, nil
}

func readPrivate(dir, file string) ([]byte, error) {
	path := filepath.Join(dir, file)
	fi, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0077 != 0 || fi.Size() == 0 || fi.Size() > 1<<20 {
		return nil, fmt.Errorf("请检查 api-tls/%s，应为权限 0600 的普通文件", file)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("无法读取 api-tls/%s", file)
	}
	return data, nil
}
func savedPair(dir, file string) (tls.Certificate, error) {
	raw, err := readPrivate(dir, file)
	if err != nil || raw == nil {
		return tls.Certificate{}, err
	}
	pair, err := tls.X509KeyPair(raw, raw)
	if err == nil {
		pair.Leaf, err = x509.ParseCertificate(pair.Certificate[0])
	}
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("api-tls/%s 中的证书与私钥无法读取，已保留原文件", file)
	}
	return pair, nil
}
func writePair(dir, file string, pair tls.Certificate) error {
	key, ok := pair.PrivateKey.(*ecdsa.PrivateKey)
	if !ok {
		return errors.New("API 自动证书密钥类型异常")
	}
	data, err := keyPEM(key)
	if err != nil {
		return err
	}
	for _, der := range pair.Certificate {
		data = append(data, certPEM(der)...)
	}
	if err = store.WritePrivate(filepath.Join(dir, file), data); err != nil {
		return errors.New("无法保存 API 证书，请检查数据目录权限及剩余空间")
	}
	return nil
}

func names(host string) ([]string, []net.IP) {
	if ip := net.ParseIP(host); ip != nil {
		return nil, []net.IP{ip}
	}
	return []string{host}, nil
}

func generate(host string, parent *tls.Certificate, now time.Time) (tls.Certificate, error) {
	var empty tls.Certificate
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return empty, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return empty, err
	}
	tmpl := &x509.Certificate{SerialNumber: serial, NotBefore: now.Add(-5 * time.Minute), KeyUsage: x509.KeyUsageDigitalSignature, BasicConstraintsValid: true}
	issuer, signer := tmpl, any(key)
	if parent == nil {
		tmpl.Subject = pkix.Name{CommonName: "realmctl API CA " + serial.Text(16)}
		tmpl.IsCA = true
		tmpl.KeyUsage = x509.KeyUsageCertSign
		tmpl.MaxPathLenZero = true
		tmpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		tmpl.NotAfter = now.AddDate(10, 0, 0)
	} else {
		issuer, signer = parent.Leaf, parent.PrivateKey
		tmpl.Subject = pkix.Name{CommonName: "realmctl API"}
		tmpl.NotAfter = now.Add(90 * 24 * time.Hour)
		if tmpl.NotAfter.After(issuer.NotAfter) {
			tmpl.NotAfter = issuer.NotAfter
		}
		tmpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		tmpl.DNSNames, tmpl.IPAddresses = names(host)
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, issuer, key.Public(), signer)
	if err != nil {
		return empty, err
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return empty, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}, nil
}

// Local keeps the CA stable when the server certificate changes. Never
// replace a corrupt or missing established trust anchor behind a client's back.
func Local(data, host string, now time.Time) (*Bundle, error) {
	dir, err := directory(data)
	if err != nil {
		return nil, err
	}
	root, err := savedPair(dir, rootFile)
	if err != nil {
		return nil, err
	}
	pair, err := savedPair(dir, localFile)
	if err != nil {
		return nil, err
	}
	if root.Leaf == nil {
		if pair.Leaf != nil {
			return nil, errors.New("API 本地 CA 丢失，请从备份恢复 api-tls 目录")
		}
		root, err = generate("", nil, now)
		if err != nil {
			return nil, err
		}
		if err = writePair(dir, rootFile, root); err != nil {
			return nil, err
		}
	}
	ca := root.Leaf
	if !ca.IsCA || ca.CheckSignatureFrom(ca) != nil || !strings.HasPrefix(ca.Subject.CommonName, "realmctl API CA ") || now.Before(ca.NotBefore) || !now.Before(ca.NotAfter) {
		return nil, errors.New("API 本地 CA 无效或已过期，请核对系统时间及 CA 备份")
	}
	if leaf := pair.Leaf; leaf != nil {
		if leaf.IsCA || leaf.CheckSignatureFrom(ca) != nil {
			return nil, errors.New("API 证书与本地 CA 不匹配，请核对备份")
		}
		if leaf.VerifyHostname(host) == nil && !now.Before(leaf.NotBefore) && now.Before(leaf.NotAfter) {
			b := describe(Auto, host, pair, ca)
			if now.Before(*b.Info.RenewAt) {
				return b, nil
			}
		}
	}
	if ca.NotAfter.Sub(now) < 24*time.Hour {
		return nil, errors.New("API 本地 CA 即将过期，请更换信任证书")
	}
	pair, err = generate(host, &root, now)
	if err != nil {
		return nil, err
	}
	if err = writePair(dir, localFile, pair); err != nil {
		return nil, err
	}
	return describe(Auto, host, pair, ca), nil
}

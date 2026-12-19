// Package peers connects explicitly paired realmctl services. A link grants
// access to one server's operations and never to its own linked servers.
package peers

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"
)

// The TLS identity is the exact certificate exchanged at pairing, independent
// of the IP or internal name used to reach the server.
const peerName = "realmctl.internal"

func fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

func generateIdentity() ([]byte, error) {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, err
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: peerName},
		DNSNames: []string{peerName}, NotBefore: now.Add(-5 * time.Minute), NotAfter: now.AddDate(10, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature, BasicConstraintsValid: true,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth},
	}
	cert, err := x509.CreateCertificate(rand.Reader, template, template, pub, key)
	if err != nil {
		return nil, err
	}
	pk, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	return append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pk})...), nil
}

// identityLocked is called only by the service holding the data directory
// lock. No private key is ever included in state.json or a pairing code.
func (m *Manager) identityLocked() (*tls.Certificate, error) {
	if m.identity != nil {
		return m.identity, nil
	}
	path := filepath.Join(m.store.Dir(), "peer-identity.pem")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		data, err = generateIdentity()
		if err != nil {
			return nil, err
		}
		f, err := os.CreateTemp(m.store.Dir(), ".identity-*")
		if err != nil {
			return nil, err
		}
		defer os.Remove(f.Name())
		_, err = f.Write(data)
		if closeErr := f.Close(); err != nil {
			return nil, err
		} else if closeErr != nil {
			return nil, closeErr
		}
		if err := os.Rename(f.Name(), path); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	identity, err := tls.X509KeyPair(data, data)
	if err != nil {
		return nil, fmt.Errorf("无法读取服务器身份：%w", err)
	}
	m.identity = &identity
	return m.identity, nil
}

func clientTLS(identity *tls.Certificate, serverDER []byte) (*tls.Config, error) {
	cert, err := x509.ParseCertificate(serverDER)
	if err != nil || cert.IsCA || cert.VerifyHostname(peerName) != nil {
		return nil, errors.New("服务器证书无效，请重新配对")
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	return &tls.Config{
		MinVersion: tls.VersionTLS13, ServerName: peerName, RootCAs: roots,
		Certificates: []tls.Certificate{*identity},
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) != 1 || !bytes.Equal(serverDER, cs.PeerCertificates[0].Raw) {
				return errors.New("服务器身份不符")
			}
			return nil
		},
	}, nil
}

// TLS proves possession of the client key. Before authentication the only
// accepted operation is redeeming a one-time invitation. Every other request
// also requires an exact, currently authorized fingerprint (see servePeer).
func serverTLS(identity *tls.Certificate) *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{*identity},
		ClientAuth: tls.RequireAnyClientCert, SessionTicketsDisabled: true,
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) != 1 || cs.PeerCertificates[0].IsCA {
				return errors.New("需要 realmctl 客户端证书")
			}
			client := cs.PeerCertificates[0]
			roots := x509.NewCertPool()
			roots.AddCert(client)
			_, err := client.Verify(x509.VerifyOptions{Roots: roots, DNSName: peerName,
				KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}})
			return err
		},
	}
}

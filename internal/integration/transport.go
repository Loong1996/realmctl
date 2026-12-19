package integration

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"time"
)

// Use only the socket addresses we just checked. No environment proxy,
// second DNS lookup, HTTP redirect, arbitrary scheme or private destination.
func guardedDial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, ErrGrant
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return nil, errors.New("name resolution failed")
	}
	for _, ip := range ips {
		if ip.Zone != "" || !publicIP(ip.IP) {
			return nil, ErrGrant
		}
	}
	d := net.Dialer{Timeout: 5 * time.Second}
	for _, ip := range ips {
		conn, e := d.DialContext(ctx, network, net.JoinHostPort(ip.IP.String(), port))
		if e == nil {
			return conn, nil
		}
	}
	return nil, errors.New("connection failed")
}
func OutboundClient() *http.Client {
	return &http.Client{
		Transport:     &http.Transport{DialContext: guardedDial, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, TLSHandshakeTimeout: 8 * time.Second, MaxConnsPerHost: 5, IdleConnTimeout: 20 * time.Second, MaxResponseHeaderBytes: 16384, DisableCompression: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Timeout:       35 * time.Second,
	}
}
func Signature(secret, prefix string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(prefix))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

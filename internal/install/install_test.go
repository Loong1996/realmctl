package install

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"path/filepath"
	"strings"
	"testing"
)

func TestAssetNames(t *testing.T) {
	name, err := Asset("linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if name != "realm-x86_64-unknown-linux-musl.tar.gz" {
		t.Fatal(name)
	}
	name, err = Asset("linux", "arm64")
	if err != nil || name != "realm-aarch64-unknown-linux-musl.tar.gz" {
		t.Fatal(name, err)
	}
}

func TestUnitStaysWithProgram(t *testing.T) {
	text := Unit("/home/user/realmctl/realmctl", "/home/user/realmctl/data")
	if !strings.Contains(text, "/home/user/realmctl/realmctl serve") {
		t.Fatal(text)
	}
	if strings.Contains(text, "/usr/local/bin") || strings.Contains(text, "/opt/realmctl") {
		t.Fatal(text)
	}
}

func TestDigestRejectsTamper(t *testing.T) {
	name, err := Asset("linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if err := checkDigest(name, []byte("not the release")); err == nil {
		t.Fatal("expected checksum failure")
	}
}

func TestExtractRejectsLargeMember(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	body := bytes.Repeat([]byte("a"), 64)
	if err := tw.WriteHeader(&tar.Header{Name: "realm", Mode: 0o755, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "realm")
	if err := extractRealmLimit(bytes.NewReader(buf.Bytes()), dest, 16); err == nil {
		t.Fatal("expected size error")
	}
}

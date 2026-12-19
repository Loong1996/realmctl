package install

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestControllerStagedFilesAreCheckedBeforeTransfer(t *testing.T) {
	dir := t.TempDir()
	arch := "amd64"
	if runtime.GOARCH == arch {
		arch = "arm64"
	}
	name, err := SelfAsset("linux", arch)
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("controller build")
	file := filepath.Join(dir, name)
	if err = os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	line := fmt.Sprintf("%x  %s\n", sha256.Sum256(data), name)
	if err = os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte(line), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := controllerBytes(context.Background(), dir, name, arch)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, []byte("unexpected content"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = controllerBytes(context.Background(), dir, name, arch); err == nil {
		t.Fatal("accepted mismatched controller")
	}
}
func TestDeploymentArchiveLimitedToProgramFiles(t *testing.T) {
	files := map[string][]byte{"realmctl": []byte("ctl"), "realm": []byte("engine")}
	blob, err := pack(files["realmctl"], files["realm"])
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(bytes.NewReader(blob))
	var sums string
	for _, name := range []string{"realmctl", "realm", "SHA256SUMS"} {
		h, e := tr.Next()
		if e != nil || h.Name != name || h.Typeflag != tar.TypeReg {
			t.Fatal(name, h, e)
		}
		b, e := io.ReadAll(tr)
		if e != nil {
			t.Fatal(e)
		}
		if name == "SHA256SUMS" {
			sums = string(b)
		} else if !bytes.Equal(files[name], b) {
			t.Fatal(name)
		}
	}
	if _, e := tr.Next(); e != io.EOF {
		t.Fatal("unexpected payload")
	}
	for name, body := range files {
		if !strings.Contains(sums, fmt.Sprintf("%x  %s\n", sha256.Sum256(body), name)) {
			t.Fatal(sums)
		}
	}
}

func TestCrossArchitectureKitMustMatch(t *testing.T) {
	dir := t.TempDir()
	if err := checkStagedVersion(dir, "v0.2.0"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "COMMIT"), []byte("old-kit"), 0600); err != nil {
		t.Fatal(err)
	}
	if checkStagedVersion(dir, "v0.2.0") == nil {
		t.Fatal("accepted old kit without a version")
	}
	for _, tag := range []string{"v0.1.7", "v0.2.0"} {
		if err := os.WriteFile(filepath.Join(dir, "VERSION"), []byte(tag+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := checkStagedVersion(dir, "v0.2.0"); (err == nil) != (tag == "v0.2.0") {
			t.Fatal(tag, err)
		}
	}
}

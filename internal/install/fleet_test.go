package install

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"realmctl/internal/model"
	"realmctl/internal/upgrade"
)

func TestFleetPackagesPinCurrentBuildAndVerifyArchive(t *testing.T) {
	dir := t.TempDir()
	arch := "amd64"
	if runtime.GOARCH == arch {
		arch = "arm64"
	}
	asset, err := SelfAsset("linux", arch)
	if err != nil {
		t.Fatal(err)
	}
	source := []byte("test runner")
	write := func(name string, b []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(asset, source)
	write("SHA256SUMS", []byte(fmt.Sprintf("%s  %s\n", upgrade.Digest(source), asset)))
	p := &FleetPackages{Dir: dir, Version: "current"}
	ctx := context.Background()
	b, err := p.For(ctx, arch)
	if err != nil || b.Bytes() != int64(len(source)) {
		t.Fatal(err)
	}
	write(asset, []byte("different"))
	if again, e := p.For(ctx, arch); e != nil || b != again {
		t.Fatal("preview did not pin its original candidate")
	}
	if _, e := (&FleetPackages{Dir: dir, Version: "current"}).For(ctx, arch); e == nil {
		t.Fatal("stale checksum accepted")
	}
	req := upgrade.Request{Action: upgrade.Upgrade, ID: model.NewToken(), Server: upgrade.Digest([]byte("id")), From: upgrade.Image{Version: "old", Hash: upgrade.Digest([]byte("old"))}, To: b.Image}
	raw, e := b.Archive(req)
	if e != nil {
		t.Fatal(e)
	}
	tr := tar.NewReader(bytes.NewReader(raw))
	manifest := strings.Builder{}
	for _, name := range []string{"runner", "candidate", "request.json", "id", "SHA256SUMS"} {
		h, err := tr.Next()
		if err != nil || h.Name != name || h.Typeflag != tar.TypeReg {
			t.Fatal(name, h, err)
		}
		body, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		switch name {
		case "runner":
			if !bytes.Equal(body, source) {
				t.Fatal("changed runner")
			}
		case "candidate":
			if len(body) > 0 {
				t.Fatal("same candidate transmitted twice")
			}
		case "request.json":
			var copied upgrade.Request
			if json.Unmarshal(body, &copied) != nil || copied != req {
				t.Fatal(copied)
			}
		case "id":
			if string(body) != req.ID+"\n" {
				t.Fatal("wrong id")
			}
		case "SHA256SUMS":
			if string(body) != manifest.String() {
				t.Fatal("incomplete manifest")
			}
		}
		fmt.Fprintf(&manifest, "%s  %s\n", upgrade.Digest(body), name)
	}
	if _, err = tr.Next(); err != io.EOF {
		t.Fatal("unexpected file")
	}
	req.To.Hash = upgrade.Digest([]byte("changed"))
	if _, err = b.Archive(req); err == nil {
		t.Fatal("unpinned candidate accepted")
	}
	req.Action = upgrade.Rollback
	if _, err = b.Archive(req); err != nil {
		t.Fatal(err)
	}
}

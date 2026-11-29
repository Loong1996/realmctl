package install

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"realmctl/internal/firewall"
	"realmctl/internal/paths"
)

const RealmVersion = "v2.9.6"

const (
	maxArchive = 20 << 20
	maxMember  = 32 << 20
)

var assetSHA256 = map[string]string{
	"realm-x86_64-unknown-linux-musl.tar.gz":      "b1cc335547bea8bb2a88178bef12ec7f2363e36200e7ea1d4e1e67627929bf65",
	"realm-aarch64-unknown-linux-musl.tar.gz":     "f4c0318dd86854da483dcb7645b4f39cae2cc3f91c688fef969d53220b949488",
	"realm-armv7-unknown-linux-musleabihf.tar.gz": "ceedaf367c78f911eac227b2b88b3132f964d05a8b71f7a6a7e429dc78ec1862",
	"realm-x86_64-apple-darwin.tar.gz":            "006502010ba0a89a2cbd00b00de61e04e70361c1bbc5d5a8a179eb1bffbde18b",
	"realm-aarch64-apple-darwin.tar.gz":           "3c58b51ea37825f10c8b6da0c5f01b14ec2994ad3a86ec88e239121d816251d3",
}

func Asset(goos, goarch string) (string, error) {
	switch goos {
	case "linux":
		switch goarch {
		case "amd64":
			return "realm-x86_64-unknown-linux-musl.tar.gz", nil
		case "arm64":
			return "realm-aarch64-unknown-linux-musl.tar.gz", nil
		case "arm":
			return "realm-armv7-unknown-linux-musleabihf.tar.gz", nil
		}
	case "darwin":
		switch goarch {
		case "amd64":
			return "realm-x86_64-apple-darwin.tar.gz", nil
		case "arm64":
			return "realm-aarch64-apple-darwin.tar.gz", nil
		}
	}
	return "", fmt.Errorf("没有 %s/%s 的官方 realm 包", goos, goarch)
}

func DownloadRealm(ctx context.Context, dir string) (string, error) {
	name, err := Asset(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return "", err
	}
	url := "https://github.com/zhboner/realm/releases/download/" + RealmVersion + "/" + name
	fmt.Fprintln(os.Stderr, "正在连接 GitHub，下载 realm…")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "realmctl")
	res, err := githubClient().Do(req)
	if err != nil {
		return "", fmt.Errorf("下载 realm：%w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", fmt.Errorf("下载 realm 失败：%s", res.Status)
	}
	body := &progressReader{r: res.Body, total: res.ContentLength, label: "realm", out: os.Stderr}
	payload, err := readLimited(body, maxArchive)
	if err != nil {
		return "", err
	}
	if err := checkDigest(name, payload); err != nil {
		return "", err
	}
	dest := filepath.Join(dir, "realm")
	tmp := dest + ".tmp"
	if err := extractRealm(bytes.NewReader(payload), tmp); err != nil {
		os.Remove(tmp)
		return "", err
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, dest); err != nil {
		os.Remove(tmp)
		return "", err
	}
	return dest, nil
}

func extractRealm(r io.Reader, dest string) error {
	return extractRealmLimit(r, dest, maxMember)
}

func extractRealmLimit(r io.Reader, dest string, limit int64) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return fmt.Errorf("realm 压缩包：%w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		if filepath.Base(hdr.Name) != "realm" {
			continue
		}
		f, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			return err
		}
		n, copyErr := io.Copy(f, io.LimitReader(tr, limit+1))
		closeErr := f.Close()
		if copyErr != nil {
			os.Remove(dest)
			return copyErr
		}
		if n > limit {
			os.Remove(dest)
			return fmt.Errorf("realm 文件超过 %d 字节", limit)
		}
		return closeErr
	}
	return fmt.Errorf("压缩包里没有 realm")
}

func readLimited(r io.Reader, n int64) ([]byte, error) {
	buf, err := io.ReadAll(io.LimitReader(r, n+1))
	if err != nil {
		return nil, err
	}
	if int64(len(buf)) > n {
		return nil, fmt.Errorf("下载超过 %d 字节", n)
	}
	return buf, nil
}

func checkDigest(name string, data []byte) error {
	want, ok := assetSHA256[name]
	if !ok {
		return fmt.Errorf("没有 %s 的校验值", name)
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != want {
		return fmt.Errorf("realm 包校验失败")
	}
	return nil
}

func Unit(exe, dataDir string) string {
	exeDir := filepath.Dir(exe)
	start := systemdArg(exe) + " serve"
	def, err := paths.ExeDir()
	defaultData := ""
	if err == nil {
		defaultData = filepath.Join(def, "data")
	}
	if defaultData == "" || !paths.SamePath(dataDir, defaultData) {
		start += " --data " + systemdArg(dataDir)
	}
	return "[Unit]\n" +
		"Description=realmctl realm forward controller\n" +
		"After=network-online.target\n" +
		"Wants=network-online.target\n\n" +
		"[Service]\n" +
		"Type=simple\n" +
		"WorkingDirectory=" + exeDir + "\n" +
		"ExecStart=" + start + "\n" +
		"Restart=on-failure\n" +
		"RestartSec=2s\n" +
		"LimitNOFILE=1048576\n\n" +
		"[Install]\n" +
		"WantedBy=multi-user.target\n"
}

func InstallService(exe, dataDir string) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("写 systemd 服务需要 root：sudo %s service install", exe)
	}
	content := Unit(exe, dataDir)
	path := "/etc/systemd/system/realmctl.service"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("写入 %s：%w", path, err)
	}
	if err := run("systemctl", "daemon-reload"); err != nil {
		return err
	}
	if err := run("systemctl", "enable", "--now", "realmctl"); err != nil {
		return err
	}
	return nil
}

func UninstallService(dataDir string) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("移除 systemd 服务需要 root")
	}
	_ = run("systemctl", "disable", "--now", "realmctl")
	_ = os.Remove("/etc/systemd/system/realmctl.service")
	_ = run("systemctl", "daemon-reload")
	return firewall.Release(context.Background(), dataDir)
}

func systemdArg(s string) string {
	if strings.ContainsAny(s, " \t") {
		return `"` + s + `"`
	}
	return s
}

func ServiceUnitInstalled() bool {
	_, err := os.Stat("/etc/systemd/system/realmctl.service")
	return err == nil
}

func ServiceActive() bool {
	return run("systemctl", "is-active", "--quiet", "realmctl") == nil
}

func RestartService() error {
	if err := run("systemctl", "restart", "realmctl"); err != nil {
		return fmt.Errorf("重启 realmctl：%w", err)
	}
	return nil
}

func run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			return err
		}
		return fmt.Errorf("%s", msg)
	}
	return nil
}

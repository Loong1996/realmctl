package install

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"realmctl/internal/firewall"
	"realmctl/internal/paths"
)

const RealmVersion = "v2.9.6"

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
	cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "realmctl")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("下载 realm：%w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", fmt.Errorf("下载 realm 失败：%s", res.Status)
	}
	dest := filepath.Join(dir, "realm")
	tmp := dest + ".tmp"
	if err := extractRealm(res.Body, tmp); err != nil {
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
		_, copyErr := io.Copy(f, tr)
		closeErr := f.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	}
	return fmt.Errorf("压缩包里没有 realm")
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

func UninstallService() error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("移除 systemd 服务需要 root")
	}
	_ = run("systemctl", "disable", "--now", "realmctl")
	_ = os.Remove("/etc/systemd/system/realmctl.service")
	_ = run("systemctl", "daemon-reload")
	firewall.Clear(context.Background())
	return nil
}

func systemdArg(s string) string {
	if strings.ContainsAny(s, " \t") {
		return `"` + s + `"`
	}
	return s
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

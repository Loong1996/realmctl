package install

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const releaseRepo = "Loong1996/realmctl"

const maxSelf = 40 << 20

type UpdateResult struct {
	Version string
	Same    bool
	Path    string
}

func SelfAsset(goos, goarch string) (string, error) {
	if goos != "linux" {
		return "", fmt.Errorf("发布包只有 Linux。当前是 %s/%s", goos, goarch)
	}
	switch goarch {
	case "amd64":
		return "realmctl-linux-amd64", nil
	case "arm64":
		return "realmctl-linux-arm64", nil
	case "arm":
		return "realmctl-linux-armv7", nil
	default:
		return "", fmt.Errorf("没有 %s 的发布包", goarch)
	}
}

func UpdateSelf(ctx context.Context, exe string) (UpdateResult, error) {
	name, err := SelfAsset(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return UpdateResult{}, err
	}
	fmt.Fprintln(os.Stderr, "正在查询最新版本…")
	sums, version, err := fetchSums(ctx)
	if err != nil {
		return UpdateResult{}, err
	}
	want, err := sumOf(sums, name)
	if err != nil {
		return UpdateResult{}, err
	}
	have, err := fileSum(exe)
	if err != nil {
		return UpdateResult{}, err
	}
	out := UpdateResult{Version: version, Path: exe}
	if have == want {
		out.Same = true
		return out, nil
	}
	assetURL := releaseURL(version, name)
	fmt.Fprintf(os.Stderr, "正在下载 %s…\n", name)
	payload, err := fetchLimited(ctx, assetURL, "realmctl", maxSelf)
	if err != nil {
		return UpdateResult{}, err
	}
	got := sha256.Sum256(payload)
	if hex.EncodeToString(got[:]) != want {
		return UpdateResult{}, fmt.Errorf("realmctl 包校验失败")
	}
	if err := replaceFile(exe, payload); err != nil {
		return UpdateResult{}, err
	}
	return out, nil
}

func releaseURL(version, name string) string {
	base := "https://github.com/" + releaseRepo + "/releases/"
	if version == "" {
		return base + "latest/download/" + name
	}
	return base + "download/" + version + "/" + name
}

func fetchSums(ctx context.Context) (string, string, error) {
	raw, version, err := fetchVersioned(ctx, releaseURL("", "SHA256SUMS"), "校验文件", 1<<20)
	if err != nil {
		return "", "", fmt.Errorf("下载校验文件：%w", err)
	}
	return string(raw), version, nil
}

func fetchLimited(ctx context.Context, rawURL, label string, limit int64) ([]byte, error) {
	body, _, err := fetchVersioned(ctx, rawURL, label, limit)
	if err != nil {
		return nil, fmt.Errorf("下载 %s：%w", label, err)
	}
	return body, nil
}

func fetchVersioned(ctx context.Context, rawURL, label string, limit int64) ([]byte, string, error) {
	fmt.Fprintln(os.Stderr, "正在连接 GitHub…")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "realmctl")
	var version string
	client := githubClient()
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if version == "" {
			version = versionFromURL(req.URL)
		}
		if len(via) >= 10 {
			return fmt.Errorf("重定向太多")
		}
		return nil
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("%s", res.Status)
	}
	if version == "" && res.Request != nil && res.Request.URL != nil {
		version = versionFromURL(res.Request.URL)
	}
	body := &progressReader{r: res.Body, total: res.ContentLength, label: label, out: os.Stderr}
	buf, err := readLimited(body, limit)
	if err != nil {
		return nil, "", err
	}
	return buf, version, nil
}

func versionFromURL(u *url.URL) string {
	if u == nil {
		return ""
	}
	parts := strings.Split(u.Path, "/")
	for i, part := range parts {
		if part == "download" && i+1 < len(parts) && strings.HasPrefix(parts[i+1], "v") {
			return parts[i+1]
		}
	}
	return ""
}

func sumOf(sums, name string) (string, error) {
	for _, line := range strings.Split(sums, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		file := strings.TrimPrefix(fields[1], "*")
		if file == name {
			return strings.ToLower(fields[0]), nil
		}
	}
	return "", fmt.Errorf("校验文件里没有 %s", name)
}

func fileSum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func replaceFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".realmctl-new-*")
	if err != nil {
		return fmt.Errorf("写入新程序：%w", err)
	}
	tmp := f.Name()
	ok := false
	defer func() {
		if !ok {
			os.Remove(tmp)
		}
	}()
	if _, err := f.Write(data); err != nil {
		f.Close()
		return fmt.Errorf("写入新程序：%w", err)
	}
	if err := f.Chmod(0o755); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("换掉当前程序：%w", err)
	}
	ok = true
	return nil
}

func githubClient() *http.Client {
	return &http.Client{
		Timeout: 10 * time.Minute,
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   20 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			TLSHandshakeTimeout:   20 * time.Second,
			ResponseHeaderTimeout: 60 * time.Second,
			ExpectContinueTimeout: time.Second,
		},
	}
}

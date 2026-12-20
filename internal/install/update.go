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

	"realmctl/internal/paths"
)

const releaseRepo = "Loong1996/realmctl"

const maxSelf = 40 << 20

var autoMirrors = []string{
	"https://gh-proxy.com/",
	"https://ghfast.top/",
	"https://api.gitproxy.dev/",
}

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
	sums, version, err := fetchSums(ctx, name)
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
	payload, err := fetchChecked(ctx, assetURL, "realmctl", maxSelf, func(buf []byte) error {
		got := sha256.Sum256(buf)
		if hex.EncodeToString(got[:]) != want {
			return fmt.Errorf("realmctl 包校验失败")
		}
		return nil
	})
	if err != nil {
		return UpdateResult{}, err
	}
	lock, e := paths.LockProgram(filepath.Dir(exe))
	if e != nil {
		return UpdateResult{}, fmt.Errorf("安装目录正被使用，请等待升级任务结束")
	}
	defer lock.Close()
	if now, e := fileSum(exe); e != nil || now != have {
		return UpdateResult{}, fmt.Errorf("本机程序在下载期间已变化，请重新核对版本")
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

func fetchSums(ctx context.Context, asset string) (string, string, error) {
	raw, version, err := fetchFirst(ctx, []string{releaseURL("", "SHA256SUMS")}, "校验文件", 1<<20, func(buf []byte) error {
		_, err := sumOf(string(buf), asset)
		return err
	})
	if err != nil {
		return "", "", fmt.Errorf("下载校验文件：%w", err)
	}
	tag, err := manifestVersion(string(raw), version)
	if err != nil {
		return "", "", err
	}
	return string(raw), tag, nil
}

func fetchChecked(ctx context.Context, rawURL, label string, limit int64, check func([]byte) error) ([]byte, error) {
	buf, _, err := fetchFirst(ctx, releaseCandidates(rawURL, true), label, limit, check)
	return buf, err
}

func fetchFirst(ctx context.Context, urls []string, label string, limit int64, check func([]byte) error) ([]byte, string, error) {
	var last error
	for i, u := range urls {
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		fmt.Fprintf(os.Stderr, "正在下载 %s（%s）…\n", label, mirrorHost(u))
		buf, version, err := fetchVersioned(ctx, u, label, limit)
		if err == nil && check != nil {
			err = check(buf)
		}
		if err == nil {
			return buf, version, nil
		}
		last = err
		if i+1 < len(urls) {
			fmt.Fprintf(os.Stderr, "%s，换下一个\n", err)
		}
	}
	if last == nil {
		last = fmt.Errorf("没有地址")
	}
	return nil, "", last
}

func releaseCandidates(raw string, mirrorsFirst bool) []string {
	mode := strings.TrimSpace(os.Getenv("REALMCTL_MIRROR"))
	switch mode {
	case "direct", "off", "github":
		return []string{raw}
	}
	var prefixes []string
	if mode == "" || mode == "auto" {
		prefixes = autoMirrors
	} else {
		u, err := url.Parse(mode)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return []string{raw}
		}
		prefix := mode
		if !strings.HasSuffix(prefix, "/") {
			prefix += "/"
		}
		prefixes = []string{prefix}
	}
	mirrored := make([]string, 0, len(prefixes))
	for _, prefix := range prefixes {
		mirrored = append(mirrored, prefix+raw)
	}
	if mirrorsFirst {
		return append(mirrored, raw)
	}
	return append([]string{raw}, mirrored...)
}

func mirrorHost(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	if u.Host == "github.com" || u.Host == "www.github.com" {
		return "GitHub"
	}
	return u.Host
}

func fetchVersioned(ctx context.Context, rawURL, label string, limit int64) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", err
	}
	if req.URL.Scheme != "https" || req.URL.Hostname() == "" || req.URL.User != nil {
		return nil, "", fmt.Errorf("下载地址必须使用 HTTPS")
	}
	req.Header.Set("User-Agent", "realmctl")
	var version string
	client, idle := githubClient(rawURL)
	defer client.CloseIdleConnections()
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || req.URL.User != nil {
			return fmt.Errorf("拒绝非 HTTPS 下载重定向")
		}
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
	src := &idleBody{rc: res.Body, idle: idle}
	body := &progressReader{r: src, total: res.ContentLength, label: label, out: os.Stderr}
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
		if part == "download" && i+1 < len(parts) && releaseTag.MatchString(parts[i+1]) {
			return parts[i+1]
		}
	}
	return ""
}

// Official manifests carry the release version so the binary remains
// pinned even when a new release becomes latest during an update.
func manifestVersion(raw, redirect string) (string, error) {
	line, _, _ := strings.Cut(raw, "\n")
	fields := strings.Fields(line)
	if len(fields) < 2 || fields[0] != "#" || fields[1] != "realmctl" {
		return redirect, nil
	}
	if len(fields) != 3 || !releaseTag.MatchString(fields[2]) || redirect != "" && fields[2] != redirect {
		return "", fmt.Errorf("下载版本和校验清单不一致")
	}
	return fields[2], nil
}

func sumOf(sums, name string) (string, error) {
	var found string
	for _, line := range strings.Split(sums, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || strings.TrimPrefix(fields[1], "*") != name {
			continue
		}
		raw, err := hex.DecodeString(fields[0])
		if err != nil || len(raw) != sha256.Size || found != "" {
			return "", fmt.Errorf("%s 的 SHA-256 无效或重复", name)
		}
		found = strings.ToLower(fields[0])
	}
	if found == "" {
		return "", fmt.Errorf("校验文件里没有 %s", name)
	}
	return found, nil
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
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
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

func githubClient(rawURL string) (*http.Client, time.Duration) {
	// Don't spend the full deployment window on an unresponsive public
	// mirror. Leave enough time for an active download on a slow link.
	connect, header, idle := 20*time.Second, 25*time.Second, 30*time.Second
	for _, prefix := range autoMirrors {
		if strings.HasPrefix(rawURL, prefix) {
			connect, header, idle = 6*time.Second, 10*time.Second, 12*time.Second
			break
		}
	}
	return &http.Client{
		Timeout: 10 * time.Minute,
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   connect,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			TLSHandshakeTimeout:   connect,
			ResponseHeaderTimeout: header,
			ExpectContinueTimeout: time.Second,
		},
	}, idle
}

// idleBody fails a read that receives nothing for idle, and closes the body so the blocked read can finish.
type idleBody struct {
	rc   io.ReadCloser
	idle time.Duration
}

func (b *idleBody) Read(p []byte) (int, error) {
	type result struct {
		n   int
		err error
	}
	ch := make(chan result, 1)
	go func() {
		n, err := b.rc.Read(p)
		ch <- result{n, err}
	}()
	timer := time.NewTimer(b.idle)
	select {
	case res := <-ch:
		timer.Stop()
		return res.n, res.err
	case <-timer.C:
		b.rc.Close()
		<-ch
		return 0, fmt.Errorf("下载停住了")
	}
}

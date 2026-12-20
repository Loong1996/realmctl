package install

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"

	"realmctl/internal/version"
)

// Payloads is scoped to a single deployment. Even a large batch only
// transfers the official archive to the controller once per architecture.
type Payloads struct {
	Dir   string
	mu    sync.Mutex
	cache map[string][]byte
}

func (p *Payloads) For(ctx context.Context, arch string) ([]byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if payload := p.cache[arch]; payload != nil {
		return payload, nil
	}
	payload, err := Payload(ctx, p.Dir, arch)
	if err != nil {
		return nil, err
	}
	if p.cache == nil {
		p.cache = map[string][]byte{}
	}
	p.cache[arch] = payload
	return payload, nil
}

var releaseTag = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

// Payload builds a self-contained deployment archive on the controller. The
// target never needs Internet access. Only official, pinned realm archives and
// the running controller build (or an explicitly staged build) are admitted.
func Payload(ctx context.Context, exeDir, arch string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	name, err := SelfAsset("linux", arch)
	if err != nil {
		return nil, err
	}
	ctl, err := controllerBytes(ctx, exeDir, name, arch)
	if err != nil {
		return nil, err
	}
	asset, err := Asset("linux", arch)
	if err != nil {
		return nil, err
	}
	raw, err := smallFile(filepath.Join(exeDir, asset), maxArchive)
	if os.IsNotExist(err) {
		u := "https://github.com/zhboner/realm/releases/download/" + RealmVersion + "/" + asset
		raw, err = fetchChecked(ctx, u, "realm", maxArchive, func(b []byte) error { return checkDigest(asset, b) })
	}
	if err != nil {
		return nil, fmt.Errorf("请在管理端程序旁放置官方 %s 或检查管理端的下载连接：%w", asset, err)
	}
	if err = checkDigest(asset, raw); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "realmctl-payload-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	dest := filepath.Join(dir, "realm")
	if err = extractRealm(bytes.NewReader(raw), dest); err != nil {
		return nil, err
	}
	realm, err := smallFile(dest, maxMember)
	if err != nil {
		return nil, err
	}
	return pack(ctl, realm)
}

func smallFile(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info, e := f.Stat(); e != nil || !info.Mode().IsRegular() || info.Size() < 1 {
		return nil, errors.New("需要非空的普通文件")
	}
	return readLimited(f, limit)
}

func controllerBytes(ctx context.Context, dir, name, arch string) ([]byte, error) {
	if runtime.GOOS == "linux" && runtime.GOARCH == arch {
		// /proc/self/exe refers to the running binary even during an upgrade.
		return smallFile("/proc/self/exe", maxSelf)
	}
	sums, err := smallFile(filepath.Join(dir, "SHA256SUMS"), 1<<20)
	tag := version.Current()
	local := err == nil
	if os.IsNotExist(err) && releaseTag.MatchString(tag) {
		sums, _, err = fetchVersioned(ctx, releaseURL(tag, "SHA256SUMS"), "校验文件", 1<<20)
	}
	if err != nil {
		return nil, fmt.Errorf("在管理端程序旁放置 %s 及 SHA256SUMS 后重试", name)
	}
	if releaseTag.MatchString(tag) {
		if _, err := manifestVersion(string(sums), tag); err != nil {
			return nil, err
		}
		if local {
			if err := checkStagedVersion(dir, tag); err != nil {
				return nil, err
			}
		}
	}
	sum, err := sumOf(string(sums), name)
	if err != nil {
		return nil, err
	}
	check := func(b []byte) error {
		if fmt.Sprintf("%x", sha256.Sum256(b)) != sum {
			return fmt.Errorf("%s 校验失败", name)
		}
		return nil
	}
	if !local {
		return fetchChecked(ctx, releaseURL(tag, name), name, maxSelf, check)
	}
	ctl, err := smallFile(filepath.Join(dir, name), maxSelf)
	if err != nil {
		return nil, err
	}
	return ctl, check(ctl)
}

// Refuse a stale offline kit after only the running binary was updated.
// Legacy kits had a COMMIT file but did not identify their version. Bare
// staged binary/checksum pairs continue to work for manual deployments.
func checkStagedVersion(dir, tag string) error {
	raw, err := smallFile(filepath.Join(dir, "VERSION"), 128)
	if os.IsNotExist(err) {
		if _, e := os.Lstat(filepath.Join(dir, "COMMIT")); os.IsNotExist(e) {
			return nil
		}
	} else if err == nil && strings.TrimSpace(string(raw)) == tag {
		return nil
	}
	return fmt.Errorf("跨架构安装包与管理端版本不符，请从 %s 的离线包同步程序、VERSION 和 SHA256SUMS", tag)
}

type archiveFile struct {
	name string
	data []byte
}

func pack(ctl, realm []byte) ([]byte, error) {
	return packFiles(archiveFile{"realmctl", ctl}, archiveFile{"realm", realm})
}

func packFiles(files ...archiveFile) ([]byte, error) {
	var b bytes.Buffer
	tw := tar.NewWriter(&b)
	var sums strings.Builder
	for _, file := range files {
		if err := tw.WriteHeader(&tar.Header{Name: file.name, Mode: 0755, Size: int64(len(file.data))}); err != nil {
			return nil, err
		}
		if _, err := tw.Write(file.data); err != nil {
			return nil, err
		}
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256(file.data), file.name)
	}
	if err := tw.WriteHeader(&tar.Header{Name: "SHA256SUMS", Mode: 0600, Size: int64(sums.Len())}); err != nil {
		return nil, err
	}
	if _, err := io.WriteString(tw, sums.String()); err != nil {
		return nil, err
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

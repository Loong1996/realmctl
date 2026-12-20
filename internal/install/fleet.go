package install

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"realmctl/internal/upgrade"
	"realmctl/internal/version"
)

// FleetPackages pins one manifest for an entire preview. It never obtains
// checksums from a download mirror. Rollback uses the target's own backup.
type FleetPackages struct {
	Dir, Version string
	mu           sync.Mutex
	sums, pinned string
	builds       map[string]*Build
}
type Build struct {
	Image             upgrade.Image
	runner, candidate []byte
}

// For returns the current controller as the independent transaction runner.
// It is also the candidate for "current", so only one copy crosses SSH.
func (p *FleetPackages) For(ctx context.Context, arch string) (*Build, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if b := p.builds[arch]; b != nil {
		return b, nil
	}
	name, err := SelfAsset("linux", arch)
	if err != nil {
		return nil, err
	}
	if !upgrade.ValidVersion(p.Version) {
		return nil, errors.New("请选择 current、latest 或 v主.次.修订")
	}
	runner, err := controllerBytes(ctx, p.Dir, name, arch)
	if err != nil {
		return nil, err
	}
	b := &Build{runner: runner, Image: upgrade.Image{Version: version.Current(), Hash: upgrade.Digest(runner)}}
	if p.Version != "current" {
		if p.pinned == "" {
			if p.Version == "latest" {
				p.sums, p.pinned, err = fetchSums(ctx, name)
			} else {
				var raw []byte
				var redirect string
				raw, redirect, err = fetchVersioned(ctx, releaseURL(p.Version, "SHA256SUMS"), "校验文件", 1<<20)
				if err == nil && redirect != "" && redirect != p.Version {
					err = errors.New("版本重定向不一致")
				}
				if err == nil {
					p.sums = string(raw)
					p.pinned, err = manifestVersion(p.sums, p.Version)
				}
			}
			if err != nil || !releaseTag.MatchString(p.pinned) {
				p.pinned = ""
				return nil, errors.New("无法从 GitHub 核实指定的 realmctl 发行版本")
			}
		}
		hash, err := sumOf(p.sums, name)
		if err != nil {
			return nil, err
		}
		if hash != b.Image.Hash {
			b.candidate, err = fetchChecked(ctx, releaseURL(p.pinned, name), name, maxSelf, func(buf []byte) error {
				if upgrade.Digest(buf) != hash {
					return fmt.Errorf("%s 校验失败", name)
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
		}
		b.Image = upgrade.Image{Version: p.pinned, Hash: hash}
	}
	if p.builds == nil {
		p.builds = map[string]*Build{}
	}
	p.builds[arch] = b
	return b, nil
}

func (b *Build) Bytes() int64 { return int64(len(b.runner) + len(b.candidate)) }

func (b *Build) Archive(r upgrade.Request) ([]byte, error) {
	if err := r.Check(); err != nil {
		return nil, err
	}
	if r.Action == upgrade.Upgrade && b.Image != r.To {
		return nil, errors.New("预览的发布包已变化，请重新检查")
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	return packFiles(archiveFile{"runner", b.runner}, archiveFile{"candidate", b.candidate},
		archiveFile{"request.json", raw}, archiveFile{"id", []byte(r.ID + "\n")})
}

// Inspector contains only the verified controller for the remote CPU. A
// preview never stages an installation candidate or a service request.
func (b *Build) Inspector() ([]byte, error) {
	return packFiles(archiveFile{"probe", b.runner})
}

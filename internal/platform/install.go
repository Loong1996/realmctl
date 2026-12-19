package platform

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"time"

	"realmctl/internal/model"
)

var ErrChanged = errors.New("依赖清单已变化，请重新检测后确认")

func commands(manager string, pkgs []string) ([][]string, error) {
	if len(pkgs) == 0 {
		return nil, nil
	}
	for _, pkg := range pkgs {
		switch pkg {
		case "openssh-client", "openssh-clients", "ca-certificates", "tar", "coreutils", "nftables", "iptables", "ip6tables":
		default:
			return nil, errors.New("不支持的软件包")
		}
	}
	switch manager {
	case "apt-get":
		return [][]string{{"update"}, append([]string{"install", "-y", "--no-install-recommends", "--no-upgrade", "--no-remove"}, pkgs...)}, nil
	case "dnf":
		return [][]string{append([]string{"-y", "--setopt=install_weak_deps=False", "install"}, pkgs...)}, nil
	case "yum":
		return [][]string{append([]string{"-y", "install"}, pkgs...)}, nil
	case "apk":
		return [][]string{append([]string{"add", "--no-cache"}, pkgs...)}, nil
	}
	return nil, errors.New("系统没有受支持的包管理器")
}

// Install recomputes everything locally. The only input from a caller is a
// digest of the proposed list. Neither paths nor package names are accepted.
func Install(ctx context.Context, exeDir string, st model.State, plan string, output io.Writer) error {
	r := Inspect(ctx, exeDir, st)
	if plan == "" || plan != r.Plan {
		return ErrChanged
	}
	if !r.CanInstall {
		return errors.New("请在 Linux 上以 root 身份安装所缺依赖")
	}
	bin, ok := managerPath(r.Manager)
	if !ok {
		return errors.New("未找到受支持的包管理器")
	}
	cmds, err := commands(r.Manager, r.Packages)
	if err != nil {
		return err
	}
	for _, args := range cmds {
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "HOME=/root", "LANG=C", "DEBIAN_FRONTEND=noninteractive"}
		cmd.Dir = "/"
		cmd.Stdout = output
		cmd.Stderr = output
		cmd.WaitDelay = 5 * time.Second
		if err = cmd.Run(); err != nil {
			return fmt.Errorf("%s 执行失败，请检查系统软件源、包管理器锁和网络（%v）", r.Manager, err)
		}
	}
	after := Inspect(ctx, exeDir, st)
	if len(after.Packages) > 0 {
		return errors.New("软件安装后仍有工具缺失，请查看自检清单")
	}
	return nil
}

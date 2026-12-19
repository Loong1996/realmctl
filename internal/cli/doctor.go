package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"realmctl/internal/model"
	"realmctl/internal/paths"
	"realmctl/internal/platform"
)

func (a *app) doctor(args []string) error {
	if len(args) > 1 || len(args) == 1 && args[0] != "--install" {
		return errors.New("用法：realmctl doctor [--install] [--json]")
	}
	dir, err := paths.ExeDir()
	if err != nil {
		return err
	}
	// A check before first start must not create credentials or a state file.
	st := model.NewState()
	if _, err = os.Stat(filepath.Join(a.dataDir, "state.json")); !os.IsNotExist(err) {
		if err != nil {
			return err
		}
		if st, err = a.read(); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	r := platform.Inspect(ctx, dir, st)
	if len(args) == 1 {
		if r.OS != "linux" {
			return errors.New("自动安装依赖仅支持 Linux")
		}
		if len(r.Packages) > 0 {
			if r.Manager == "" {
				return errors.New("没有受支持的包管理器，请手动安装 " + strings.Join(r.Packages, " "))
			}
			if !r.CanInstall {
				return errors.New("请以 root 身份执行 realmctl doctor --install")
			}
			fmt.Fprintln(os.Stderr, "即将使用", r.Manager, "补齐", strings.Join(r.Packages, " "))
			if err := platform.Install(ctx, dir, st, r.Plan, os.Stderr); err != nil {
				return err
			}
			r = platform.Inspect(ctx, dir, st)
		}
	}
	if a.json {
		return printJSON(r)
	}
	fmt.Println(r.Release, "·", r.Arch, r.Kernel)
	for _, check := range r.Checks {
		tag := "可用"
		if !check.OK {
			tag = "检查"
		}
		fmt.Printf("[%s] %s   %s\n", tag, check.Label, check.Detail)
	}
	if r.Backend != "" {
		fmt.Println("可用计量后端", r.Backend)
	}
	if len(r.Packages) > 0 {
		fmt.Println("建议补齐", strings.Join(r.Packages, " "))
		if r.Manager != "" {
			fmt.Println("确认后可运行 sudo realmctl doctor --install")
		}
	}
	return nil
}

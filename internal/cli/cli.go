// Package cli binds the two independent roles and offline maintenance commands.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Loong1996/HopAxis/v2/internal/control"
	"github.com/Loong1996/HopAxis/v2/internal/distribution"
	"github.com/Loong1996/HopAxis/v2/internal/identity"
	"github.com/Loong1996/HopAxis/v2/internal/migration"
	"github.com/Loong1996/HopAxis/v2/internal/nativepack"
	"github.com/Loong1996/HopAxis/v2/internal/persist"
	"github.com/Loong1996/HopAxis/v2/internal/persist/backends"
	"github.com/Loong1996/HopAxis/v2/internal/updatecenter"
)

func env(key, def string) string {
	if v := os.Getenv("HOPAXIS_" + key); v != "" {
		return v
	}
	return def
}
func Run(ctx context.Context, version string, args []string) error {
	if len(args) == 0 {
		args = []string{"help"}
	}
	cmd, args := args[0], args[1:]
	fs := flag.NewFlagSet("hopaxis "+cmd, flag.ContinueOnError)
	switch cmd {
	case "update":
		return localUpdate(ctx, fs, args)
	case "uninstall", "cleanup":
		return localUninstall(fs, args)
	case "update-host":
		return dockerUpdateHost(ctx, fs, args, version)
	case "mirror":
		return distribution.Run(ctx, args, os.Stdout)
	case "status":
		hostStatus(version)
		return nil
	case "refresh-host-command":
		if len(args) != 1 {
			return updatecenter.ErrUnavailable
		}
		return repairCommand(ctx, version, args[0])
	case "version", "--version", "-v":
		if st, e := os.Stdout.Stat(); e == nil && st.Mode()&os.ModeCharDevice != 0 && runtime.GOOS == "linux" {
			if _, e := os.Stat("/opt/hopaxis/.install"); e == nil {
				hostStatus(version)
				return nil
			}
		}
		fmt.Println(version)
		return nil
	case "help", "--help", "-h":
		fmt.Println(`HopAxis · 多入口与多跳转发管理
  hopaxis mirror       校验、签名并分发国内镜像
  hopaxis update       更新本机 controller 或 node，自动识别单一角色，--check 仅检查
  hopaxis uninstall    卸载本机 controller、node 或 all，默认保留数据和重装镜像，--purge 清空受管数据并清理闲置镜像
  hopaxis cleanup      检查并清理本机无角色依赖的历史程序和镜像，--check 只读预检
  hopaxis update-host  仅在宿主机监管一个明确授权的 Compose 服务
  hopaxis controller   启动 HTTPS 管理面板和控制器
  hopaxis ha-status    查看本机控制器主备状态
` + workerCommands + `  hopaxis handoff      在线迁移与受控交接
  hopaxis database     外部数据库加密快照与迁移
  hopaxis admin        读取状态、预览、提交目录或备份
  hopaxis token        从标准输入保存 Node 的首次登记令牌
  hopaxis passwd       离线更新管理员密码，标准输入读取新密码
  hopaxis restore      将控制器备份恢复至新目录，主库加密快照使用 restore --primary --help
  hopaxis migrate      只读转换 realmctl 数据
  hopaxis merge        核对并增量合并到已有面板（默认仅预览）
  hopaxis status       查看本机 Compose 版本、监管状态和端口
  hopaxis version      查看版本

各命令可加 --help。` + workerNote)
		return nil
	case "ha-status":
		return haStatus(fs, args)
	case "controller":
		var o control.Options
		fs.StringVar(&o.HAID, "ha-id", env("HA_ID", ""), "自动接管的独立实例名，需配合 --ha-pin 和 --advertise")
		fs.StringVar(&o.HAPin, "ha-pin", env("HA_PIN", ""), "已有外部主库的自动接管指纹，在数据库与备份中查看")
		updates := fs.Bool("allow-updates", env("ALLOW_UPDATES", "") == "1", "允许更新中心监督 Linux 原生控制器升级与回滚")
		fs.StringVar(&o.UpdateBridge, "update-bridge", env("UPDATE_BRIDGE", ""), "与本机 Docker 更新服务通信的专用目录")
		fs.StringVar(&o.UpdateDir, "package-dir", env("PACKAGE_DIR", ""), "仅从本机受信版本目录检查与升级")
		fs.StringVar(&o.SSHTargets, "ssh-targets", env("SSH_TARGETS", ""), "授权 SSH 安装的本机主机和主机指纹清单绝对路径，不含登录凭据（默认关闭）")
		cacheDir, configured := os.LookupEnv("HOPAXIS_NODE_PACKAGE_DIR")
		if !configured {
			cacheDir = "auto"
		} else if cacheDir == "" {
			cacheDir = "off"
		}
		fs.StringVar(&o.NodePackageDir, "node-package-dir", cacheDir, "已核验节点安装包缓存，auto 使用专用子目录，off 关闭，也可指定独立绝对路径")
		fs.StringVar(&o.NodePackageSources, "node-package-sources", env("NODE_PACKAGE_SOURCES", env("MIRRORS", "")), "允许控制器获取节点安装包的 HTTPS 镜像根目录")
		fs.BoolVar(&o.AllowOfficialPackages, "allow-official-packages", env("ALLOW_OFFICIAL_PACKAGES", "") == "1", "授权官方包来源，设为 false 禁用正式版的 GitHub 接入与缓存")
		fs.StringVar(&o.ReleaseDir, "release-dir", env("RELEASE_DIR", ""), "公开分发目录的绝对路径（默认关闭，仅用于 mirror prepare 产物）")
		profile := "full"
		if nativepack.Split {
			profile = "light"
		}
		fs.StringVar(&o.Profile, "profile", env("PROFILE", profile), "新库默认启用全部内置应用，精简程序默认 light。已有数据库保留应用设置")
		o.Version = version
		fs.StringVar(&o.DataDir, "data", env("DATA", "data/controller"), "控制器持久目录")
		fs.StringVar(&o.Advertise, "advertise", env("ADVERTISE", ""), "对外管理地址 https://域名:端口，默认使用当前访问地址")
		fs.StringVar(&o.CertFile, "tls-cert", env("TLS_CERT", ""), "自有 PEM 证书链")
		fs.StringVar(&o.KeyFile, "tls-key", env("TLS_KEY", ""), "自有 PEM 私钥")
		fs.StringVar(&o.AuditServer, "audit-server", env("AUDIT_SERVER", ""), "独立审计存储 HTTPS 地址")
		fs.StringVar(&o.AuditClientDir, "audit-client-dir", env("AUDIT_CLIENT_DIR", ""), "独立审计存储客户端证书目录")
		fs.StringVar(&o.AuditDir, "audit-dir", env("AUDIT_DIR", ""), "审计独立存储目录，默认使用数据目录下的 security")
		fs.StringVar(&o.NodeTCP, "node-tcp-listen", env("NODE_TCP_LISTEN", ""), "仅节点的安全 TCP 监听，默认关闭")
		fs.StringVar(&o.NodeHTTP, "node-http-listen", env("NODE_HTTP_LISTEN", ""), "仅安全节点通道 HTTP Upgrade 监听，默认关闭")
		addr := fs.String("listen", env("LISTEN", "127.0.0.1:9800"), "管理 HTTPS 监听")
		fs.BoolVar(&o.UnattendedSetup, "unattended-setup", env("UNATTENDED_SETUP", "") == "1", "仅限首次无人值守部署，使用显式指定的管理员密码文件完成初始化")
		pwd := fs.String("password-file", env("ADMIN_PASSWORD_FILE", ""), "首次启动管理员密码文件，仅 SQLite 会自动生成")
		if err := parse(fs, args); err != nil {
			return err
		}
		if o.UnattendedSetup && *pwd == "" {
			return errors.New("无人值守初始化必须显式指定 --password-file 或 HOPAXIS_ADMIN_PASSWORD_FILE")
		}
		// Explicit opt-outs also cover the interactive release installer.
		// Do not grant unrelated components the broader package permission.
		o.DisableOfficialPackages = !o.AllowOfficialPackages && os.Getenv("HOPAXIS_ALLOW_OFFICIAL_PACKAGES") != ""
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "allow-official-packages" {
				o.DisableOfficialPackages = !o.AllowOfficialPackages
			}
		})
		if o.HAEnabled() {
			if e := o.ValidateHA(); e != nil {
				return e
			}
			if *updates || *pwd != "" || env("ADMIN_PASSWORD", "") != "" {
				return errors.New("自动接管不允许单机自动升级或首次管理员密码")
			}
		}
		if *updates && o.UpdateBridge != "" {
			return errors.New("请只选择原生自升级或容器更新服务中的一种")
		}
		if *updates {
			if !updatecenter.ControllerChild() {
				return updatecenter.Supervise(ctx, o.DataDir, version, o.UpdateDir, append([]string{"controller"}, args...))
			}
			abs, err := filepath.Abs(o.DataDir)
			if err != nil {
				return err
			}
			o.UpdateBridge = updatecenter.NativeBridge(abs)
		}
		if o.UpdateBridge != "" && !filepath.IsAbs(o.UpdateBridge) || o.UpdateDir != "" && !filepath.IsAbs(o.UpdateDir) {
			return errors.New("更新服务目录和版本目录须为绝对路径")
		}
		o.Advertise = strings.TrimSuffix(o.Advertise, "/")
		if err := os.MkdirAll(o.DataDir, 0700); err != nil {
			return err
		}
		if o.HAEnabled() {
			return serveDatabaseController(ctx, o, *addr)
		}
		external := persist.ExternalController(o.DataDir)
		_, statErr := os.Stat(filepath.Join(o.DataDir, "controller.db"))
		if (!external && errors.Is(statErr, os.ErrNotExist)) || *pwd != "" || env("ADMIN_PASSWORD", "") != "" {
			pass, e := initialPassword(o.DataDir, *pwd)
			if e != nil {
				return e
			}
			o.Password = pass
		} else if !external && statErr == nil {
			if secret, e := readSecret(filepath.Join(o.DataDir, "admin-password")); e == nil {
				o.Password = secret
			}
		}
		return serveDatabaseController(ctx, o, *addr)
	case "node-status", "node", "bbr-host":
		return runWorker(ctx, version, cmd, fs, args)
	case "openwrt":
		return openWrt(ctx, version, args)
	case "token", "passwd":
		return secret(cmd, fs, args)
	case "merge":
		return merge(ctx, fs, args)
	case "restore":
		if len(args) > 0 && args[0] == "--primary" {
			return restorePrimary(ctx, fs, args[1:])
		}
		if len(args) > 0 && args[0] == "--merge" {
			return merge(ctx, fs, args[1:])
		}
		secretFile := fs.String("passphrase-file", "", "age 备份解密口令文件")
		from := fs.String("from", "", "可信的 HopAxis 控制器备份路径")
		dst := fs.String("data", env("DATA", "data/controller"), "新的空数据目录")
		if e := parse(fs, args); e != nil {
			return e
		}
		if persist.ExternalController(*dst) {
			return errors.New("restore 仅用于 SQLite 空目录，外部主库请用 MySQL 或 PostgreSQL 原生工具恢复")
		}
		if *secretFile != "" {
			key, e := readSecret(*secretFile)
			if e != nil || key == "" {
				return errors.New("请检查解密口令文件")
			}
			return control.RestoreProtected(*from, *dst, key)
		}
		return control.Restore(*from, *dst)
	case "migrate":
		if len(args) > 0 && args[0] == "--merge" {
			return merge(ctx, fs, append([]string{"--format", "catalog"}, args[1:]...))
		}
		return migration.Run(args, os.Stdout, os.Stderr)
	case "handoff":
		return handoff(ctx, fs, args, version)
	case "database":
		return backends.Run(ctx, args, os.Stdout, os.Stderr, control.RestoreProtected)
	case "admin":
		return admin(ctx, fs, args)
	default:
		return fmt.Errorf("未知命令 %q，请运行 hopaxis help", cmd)
	}
}
func parse(fs *flag.FlagSet, args []string) error {
	if e := fs.Parse(args); e != nil {
		return e
	}
	if fs.NArg() != 0 {
		return errors.New("命令参数无效，请使用 --help")
	}
	return nil
}
func readSecret(path string) (string, error) {
	b, e := os.ReadFile(path)
	return strings.TrimRight(string(b), "\r\n"), e
}
func initialPassword(dir, path string) (string, error) {
	if path != "" {
		return readSecret(path)
	}
	if v := env("ADMIN_PASSWORD", ""); v != "" {
		return v, nil
	}
	name := filepath.Join(dir, "admin-password")
	pwd := identity.Random()
	f, e := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(e, os.ErrExist) {
		return readSecret(name)
	}
	if e != nil {
		return "", e
	}
	if _, e = f.WriteString(pwd + "\n"); e != nil {
		f.Close()
		return "", e
	}
	if e = f.Close(); e != nil {
		return "", e
	}
	log.Printf("管理员初始密码已写入 %s，请妥善保存", name)
	return pwd, nil
}

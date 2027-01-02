package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/Loong1996/HopAxis/v2/internal/control"
	"github.com/Loong1996/HopAxis/v2/internal/persist"
)

func restorePrimary(ctx context.Context, fs *flag.FlagSet, args []string) error {
	from := fs.String("from", "", "数据库与备份页面导出的加密主库快照")
	dir := fs.String("data", "", "隔离的新空目录，始终先恢复到 SQLite")
	digest := fs.String("sha256", "", "另行保管的完整密文 SHA-256")
	pin := fs.String("fingerprint", "", "原控制器公钥指纹")
	pass := fs.String("passphrase-file", "", "私有解密口令文件")
	isolated := fs.Bool("source-isolated", false, "确认原写入端及其副本已经隔离")
	cert := fs.String("tls-cert", "", "原面板使用的自有 TLS 证书")
	key := fs.String("tls-key", "", "原面板使用的自有 TLS 私钥")
	if err := parse(fs, args); err != nil {
		return err
	}
	if !*isolated || *from == "" || *dir == "" || *pass == "" || len(*digest) != 64 || len(*pin) != 64 {
		return errors.New("恢复主库必须指定 --from、--data、--sha256、--fingerprint、--passphrase-file 并确认 --source-isolated")
	}
	if persist.ExternalController(*dir) {
		return errors.New("请取消外库环境并使用新的 SQLite 空目录，恢复后可从面板迁移")
	}
	fi, err := os.Lstat(*pass)
	if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0077 != 0 || fi.Size() > 1026 {
		return errors.New("请使用仅限当前用户读取的普通口令文件")
	}
	password, err := readSecret(*pass)
	if err != nil || len(password) < 16 || len(password) > 1024 {
		return errors.New("请提供 16 到 1024 字节的快照解密口令")
	}
	unlock, err := lockHandoffDir(*dir)
	if err != nil {
		return err
	}
	defer unlock()
	revision, err := control.RestorePrimary(ctx, *from, *dir, password, *digest, *pin, *cert, *key)
	if err != nil {
		return err
	}
	fmt.Printf("主库已恢复至隔离的 SQLite 目录，目录版本 %d。启动前请确认唯一写入端和原 TLS 配置。开放访问前请复查备份后撤销的 API 密钥、权限与账务记录。\n", revision)
	return nil
}

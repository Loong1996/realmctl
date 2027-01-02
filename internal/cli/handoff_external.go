package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/Loong1996/HopAxis/v2/internal/control"
	"golang.org/x/sys/unix"
)

func lockHandoffDir(dir string) (func(), error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	if len(files) != 0 {
		return nil, errors.New("接管目标必须是新的空目录")
	}
	lock, err := os.OpenFile(filepath.Join(dir, "controller.db.lock"), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		lock.Close()
		return nil, err
	}
	return func() {
		os.Remove(lock.Name())
		lock.Close()
	}, nil
}

type handoffTLS struct{ cert, key, version string }

func handoffTLSFlags(fs *flag.FlagSet) *handoffTLS {
	var files handoffTLS
	fs.StringVar(&files.cert, "tls-cert", env("TLS_CERT", ""), "外部主库自有 TLS 证书链")
	fs.StringVar(&files.key, "tls-key", env("TLS_KEY", ""), "外部主库自有 TLS 私钥")
	return &files
}

func (files *handoffTLS) preflight(ctx context.Context, client *http.Client, origin string, req control.HandoffRequest) error {
	get, err := http.NewRequestWithContext(ctx, "GET", origin+"/api/v2/handoff", nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(get)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var info control.HandoffInfo
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 8192)).Decode(&info) != nil {
		return errors.New("无法预检源主库，请检查源控制器版本和更新状态")
	}
	driver := req.Driver
	if driver == "" {
		driver = "sqlite"
	}
	if info.Version != "" && info.Version != files.version {
		return errors.New("请使用与源控制器相同的 HopAxis 程序版本")
	}
	if info.Driver != driver || info.Schema != req.Schema {
		return errors.New("源与目标必须是同一数据库引擎及相同结构的 HopAxis 版本")
	}
	if info.Fingerprint != req.Fingerprint || info.Revision != *req.Revision || info.Busy {
		return errors.New("源控制器身份、目录版本或作业状态已变化，请重新核对")
	}
	if info.CustomTLS && driver != "sqlite" || files.cert != "" || files.key != "" {
		return control.VerifyHandoffTLS(info.Fingerprint, files.cert, files.key)
	}
	return nil
}

func restoreHandoff(ctx context.Context, fs *flag.FlagSet, args []string, dir *string) error {
	from := fs.String("from", "", "外部主库交接或更新前生成的 age 快照")
	digest := fs.String("sha256", "", "可信备份的完整 SHA-256")
	pass := fs.String("passphrase-file", "", "交接口令或更新备份口令文件")
	isolated := fs.Bool("source-isolated", false, "已隔离源控制器及其他副本，避免双写")
	tlsFiles := handoffTLSFlags(fs)
	if err := parse(fs, args); err != nil {
		return err
	}
	if *from == "" || *dir == "" || *pass == "" || !*isolated || len(*digest) != 64 {
		return errors.New("外部主库恢复需要 --from、--sha256、--passphrase-file、--data 和 --source-isolated")
	}
	secret, err := readSecret(*pass)
	if err != nil {
		return err
	}
	if len(secret) < 16 || len(secret) > 1024 {
		return errors.New("备份口令长度为 16 到 1024 字节")
	}
	f, err := os.Open(*from)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("仅支持普通备份文件")
	}
	sum := sha256.New()
	if _, err = io.Copy(sum, f); err != nil || hex.EncodeToString(sum.Sum(nil)) != *digest {
		return errors.New("备份 SHA-256 不匹配")
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	unlock, err := lockHandoffDir(*dir)
	if err != nil {
		return err
	}
	defer unlock()
	target, err := control.PrepareExternalTarget(ctx)
	if err != nil {
		return err
	}
	defer target.Close()
	rec, err := control.RestoreExternalBackup(ctx, target, f, secret, *dir, "", tlsFiles.cert, tlsFiles.key, -1)
	if err != nil {
		return fmt.Errorf("恢复未确认完成，请先检查目标绑定及隔离状态，重试需另一新空库: %w", err)
	}
	fmt.Printf("已恢复外部主库，目录版本 %d。请核对控制器公钥指纹 %s 及节点、账单与用量。开放访问前请复查备份后撤销的 API 密钥和权限。\n", rec.Revision, rec.Fingerprint)
	return nil
}

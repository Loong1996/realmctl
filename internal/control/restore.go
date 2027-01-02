package control

import (
	"database/sql"
	"errors"
	"filippo.io/age"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"

	"github.com/Loong1996/HopAxis/v2/internal/persist"
)

// Restore uses a staged database and never replaces a live database or a WAL.
func Restore(from, dir string) error { return RestoreProtected(from, dir, "") }
func RestoreProtected(from, dir, passphrase string) error {
	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("仅支持普通备份文件")
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	files, e := os.ReadDir(dir)
	if e != nil {
		return e
	}
	if len(files) != 0 {
		return errors.New("恢复目的目录必须为空，请先隔离原控制器")
	}
	tmp, e := os.CreateTemp(dir, ".restore-")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	var source io.Reader = src
	if passphrase != "" {
		id, err := age.NewScryptIdentity(passphrase)
		if err != nil {
			tmp.Close()
			return err
		}
		id.SetMaxWorkFactor(20)
		source, err = age.Decrypt(src, id)
		if err != nil {
			tmp.Close()
			return errors.New("备份口令不正确或加密包已损坏")
		}
	}
	if _, e = io.Copy(tmp, source); e == nil {
		e = tmp.Sync()
	}
	closeErr := tmp.Close()
	if e != nil || closeErr != nil {
		return errors.Join(e, closeErr)
	}
	abs, e := filepath.Abs(tmp.Name())
	if e != nil {
		return e
	}
	uri := url.URL{Scheme: "file", Path: abs}
	db, e := sql.Open("sqlite", uri.String()+"?mode=ro&immutable=1")
	if e != nil {
		return e
	}
	defer db.Close()
	var result string
	if err = db.QueryRow("PRAGMA integrity_check").Scan(&result); err != nil || result != "ok" {
		return errors.New("备份完整性校验失败")
	}
	var c credentials
	if err = persist.Load(db, "auth", &c); err != nil || len(c.PasswordHash) == 0 {
		return errors.New("未找到控制器身份")
	}
	if _, e = c.Root.TLS(); e != nil {
		return e
	}
	if _, e = c.Server.TLS(); e != nil {
		return e
	}
	s, e := current(db)
	if e != nil {
		return fmt.Errorf("目录版本不可读: %w", e)
	}
	if _, e = active(db); e != nil {
		return e
	}
	if e = db.Close(); e != nil {
		return e
	}
	if err = os.Link(tmp.Name(), filepath.Join(dir, "controller.db")); err != nil {
		return err
	}
	fmt.Printf("已恢复版本 %d。请确认原控制器已隔离，核对节点版本和统计缺口。开放访问前请复查备份后撤销的 API 密钥和权限。\n", s.Revision)
	return nil
}

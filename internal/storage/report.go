package storage

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	TrafficDays   = 93
	TrafficMonths = 24
	AuditRotation = 2 << 20
)

type Report struct {
	TrafficDays    int     `json:"traffic_days"`
	TrafficMonths  int     `json:"traffic_months"`
	AuditRotation  int64   `json:"audit_rotation_bytes"`
	LogBytes       int64   `json:"log_bytes"`
	LogLimit       int64   `json:"log_limit"`
	LegacyBytes    int64   `json:"legacy_bytes"`
	LegacyConflict bool    `json:"legacy_conflict,omitempty"`
	HistoryBytes   int64   `json:"history_bytes"`
	HistoryCount   int     `json:"history_count"`
	TrafficBytes   int64   `json:"traffic_bytes"`
	AuditBytes     int64   `json:"audit_bytes"`
	StateBytes     int64   `json:"state_bytes"`
	FreeBytes      *uint64 `json:"free_bytes,omitempty"`
	Warning        string  `json:"warning,omitempty"`
	Incomplete     bool    `json:"incomplete,omitempty"`
}

func Warning(free uint64, ok bool, writeFailed bool) string {
	switch {
	case ok && free < ReserveBytes:
		return "磁盘可用空间低于 64 MiB，Realm 运行日志暂停写入，请尽快释放空间"
	case writeFailed:
		return "Realm 运行日志写入异常，请检查数据目录权限与剩余空间"
	case ok && free < WarnBytes:
		return "数据目录所在磁盘可用空间低于 512 MiB，请及时清理"
	}
	return ""
}

// Read only the named data files. Never follow symlinks, traverse user
// subdirectories, or expose log contents in a diagnostic response.
func Inspect(dir string) Report {
	r := Report{TrafficDays: TrafficDays, TrafficMonths: TrafficMonths, AuditRotation: AuditRotation, LogLimit: 2 * LogBytes * (1 + Backups)}
	if free, ok := Free(dir); ok {
		r.FreeBytes = &free
		r.Warning = Warning(free, true, false)
	} else {
		r.Incomplete = true
	}
	size := func(path string) int64 {
		st, err := os.Lstat(filepath.Join(dir, path))
		if err == nil && st.Mode().IsRegular() {
			return st.Size()
		}
		if !os.IsNotExist(err) {
			r.Incomplete = true
		}
		return 0
	}
	isDir := func(name string) bool {
		st, err := os.Lstat(filepath.Join(dir, name))
		if err == nil && st.IsDir() {
			return true
		}
		if !os.IsNotExist(err) {
			r.Incomplete = true
		}
		return false
	}
	archives := isDir(Archive)
	for _, name := range []string{NormalLog, ErrorLog} {
		n := size(name)
		if n > LogBytes {
			r.LegacyBytes += n
		} else {
			r.LogBytes += n
		}
		if archives {
			base := filepath.Join(Archive, name)
			for i := 1; i <= Backups; i++ {
				r.LogBytes += size(fmt.Sprintf("%s.%d", base, i))
			}
			legacy := base + ".legacy"
			r.LegacyBytes += size(legacy)
			if n > LogBytes {
				if _, err := os.Lstat(filepath.Join(dir, legacy)); err == nil {
					r.LegacyConflict = true
				}
			}
		}
	}
	if isDir("history") {
		files, err := os.ReadDir(filepath.Join(dir, "history"))
		if err != nil {
			r.Incomplete = true
		}
		for _, f := range files {
			if strings.HasSuffix(f.Name(), ".json") && f.Type().IsRegular() {
				r.HistoryCount++
				r.HistoryBytes += size(filepath.Join("history", f.Name()))
			}
		}
	}
	r.AuditBytes = size("app-audit.jsonl") + size("app-audit.jsonl.1")
	r.TrafficBytes = size("traffic.json") + size("traffic.recent.json")
	r.StateBytes = size("state.json") + size("integrations.json") + size("alerts.json") + size("ssh-upgrade.json")
	return r
}

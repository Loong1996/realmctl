package storage

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	HistoryMaxBytes      = 64 << 20
	TrafficDays          = 93
	TrafficMonths        = 24
	TrafficSnapshotBytes = 112 << 20
	TrafficDeltaBytes    = 16 << 20
	TrafficMaxBytes      = TrafficSnapshotBytes + TrafficDeltaBytes
	AuditRotation        = 2 << 20
)

type Report struct {
	WorkflowBytes   int64   `json:"workflow_bytes"`
	WorkflowCount   int     `json:"workflow_files"`
	CatalogBytes    int64   `json:"catalog_bytes"`
	HealthBytes     int64   `json:"health_bytes"`
	HistoryLimit    int64   `json:"history_limit"`
	CacheBytes      int64   `json:"cache_bytes"`
	TrafficDays     int     `json:"traffic_days"`
	TrafficMonths   int     `json:"traffic_months"`
	AuditRotation   int64   `json:"audit_rotation_bytes"`
	LogBytes        int64   `json:"log_bytes"`
	LogLimit        int64   `json:"log_limit"`
	LegacyBytes     int64   `json:"legacy_bytes"`
	LegacyConflict  bool    `json:"legacy_conflict,omitempty"`
	HistoryBytes    int64   `json:"history_bytes"`
	HistoryCount    int     `json:"history_count"`
	TrafficBytes    int64   `json:"traffic_bytes"`
	TrafficLimit    int64   `json:"traffic_limit"`
	TrafficOversize bool    `json:"traffic_oversize,omitempty"`
	AuditBytes      int64   `json:"audit_bytes"`
	StateBytes      int64   `json:"state_bytes"`
	FreeBytes       *uint64 `json:"free_bytes,omitempty"`
	Warning         string  `json:"warning,omitempty"`
	Incomplete      bool    `json:"incomplete,omitempty"`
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
	r := Report{HistoryLimit: HistoryMaxBytes, TrafficDays: TrafficDays, TrafficMonths: TrafficMonths, AuditRotation: AuditRotation, LogLimit: 2 * LogBytes * (1 + Backups)}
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
	if isDir("workflows") {
		files, err := os.ReadDir(filepath.Join(dir, "workflows"))
		if err != nil {
			r.Incomplete = true
		}
		for _, f := range files {
			if !f.Type().IsRegular() {
				r.Incomplete = true
				continue
			}
			bytes := size(filepath.Join("workflows", f.Name()))
			switch f.Name() {
			case "catalog.json", "limits.json":
				r.CatalogBytes += bytes
			case "health.json":
				r.HealthBytes += bytes
			default:
				if strings.HasSuffix(f.Name(), ".json") {
					r.WorkflowCount++
					r.WorkflowBytes += bytes
				} else if StagingFile("workflows", f.Name()) {
					r.CacheBytes += bytes
				}
			}
		}
	}
	for _, folder := range []string{"", "api-tls"} {
		if folder != "" && !isDir(folder) {
			continue
		}
		entries, e := os.ReadDir(filepath.Join(dir, folder))
		if e != nil {
			r.Incomplete = true
			continue
		}
		for _, f := range entries {
			if StagingFile(folder, f.Name()) && f.Type().IsRegular() {
				r.CacheBytes += size(filepath.Join(folder, f.Name()))
			}
		}
	}
	r.AuditBytes = size("app-audit.jsonl") + size("app-audit.jsonl.1")
	base, delta := size("traffic.json"), size("traffic.recent.json")
	r.TrafficBytes = base + delta
	r.TrafficLimit = TrafficMaxBytes
	r.TrafficOversize = base > TrafficSnapshotBytes || delta > TrafficDeltaBytes
	r.StateBytes = size("state.json") + size("integrations.json") + size("alerts.json") + size("ssh-upgrade.json") + size("ssh_jumps.json") + size("ssh_jump_v1.conf") + size("ssh_hosts")
	r.StateBytes += size("api-listener.json") + size("api-listener.disabled.json") + size("panel-https.pem")
	for folder, files := range map[string][]string{
		"ssh-profiles":  {"profiles.json", "master.key"},
		"panel-account": {"owner.json"},
		"panel-mfa":     {"factors.json"},
		"api-tls":       {"issuer.pem", "local.pem", "account.pem", "public.pem"},
	} {
		if isDir(folder) {
			for _, file := range files {
				r.StateBytes += size(filepath.Join(folder, file))
			}
		}
	}
	return r
}

// Match only CreateTemp patterns used by this service. User exports,
// upgrades, arbitrary dotfiles and the authoritative data files never match.
var staleData = regexp.MustCompile(`^\.(state\.json|traffic\.json|traffic\.recent\.json|integrations\.json|ssh-upgrade\.json|alerts\.json|ssh_jumps\.json|api-listener(\.disabled)?\.json|panel-https\.pem|ssh_jump_v1\.conf|ssh-hosts)-[0-9]{1,10}$`)
var staleTLS = regexp.MustCompile(`^\.(issuer|account|local|public)\.pem-[0-9]{1,10}$`)
var staleFlow = regexp.MustCompile(`^\.(catalog|health|limits|[a-f0-9]{32})\.json-[0-9]{1,10}$`)

func StagingFile(folder, name string) bool {
	switch folder {
	case "":
		return staleData.MatchString(name)
	case "api-tls":
		return staleTLS.MatchString(name)
	case "workflows":
		return staleFlow.MatchString(name)
	}
	return false
}

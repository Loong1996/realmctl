package upgrade

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// Adopt is a distinct, explicit review action. A normal upgrade never
	// registers a previously unmanaged service.
	Adopt       = "adopt"
	SiteBase    = "/var/lib/realmctl-ssh-updates"
	SiteRecord  = "installation.json"
	SitePending = "registration-pending.json"
)

// Site is derived on the target, never supplied by an HTTP caller. The
// worker independently discovers it again under lock before writing.
// PID and Stamp are bound to a single preview, not persisted as trust roots.
type Site struct {
	Dir          string `json:"directory"`
	Data         string `json:"data_dir"`
	Node         string `json:"node"`
	Unit         string `json:"unit"`
	Peer         string `json:"peer,omitempty"`
	Listen       string `json:"listen,omitempty"`
	PID          int    `json:"pid"`
	Stamp        string `json:"stamp"`
	Registered   bool   `json:"registered"`
	PortConflict bool   `json:"port_conflict,omitempty"`
}

type Inspection struct {
	Site        Site   `json:"site"`
	Active      Image  `json:"active"`
	Backup      Backup `json:"backup"`
	Interrupted bool   `json:"interrupted"`
	Free        uint64 `json:"free"`
	ConfigBytes uint64 `json:"config_bytes"`
	Rules       int    `json:"rules"`
}

// A previous installation need not have enabled peer management at all.
// Never synthesize or replace its certificate during inspection.
func (s Site) ID() string {
	if s.Peer != "" {
		return s.Peer
	}
	return Digest([]byte("realmctl-local-service\x00" + s.Node + "\x00" + s.Dir + "\x00" + s.Data))
}

func NodeID() string {
	data, e := regular("/etc/machine-id", 128)
	if e != nil {
		return ""
	}
	id := strings.TrimSpace(string(data))
	if len(id) != 32 || strings.Trim(id, "0") == "" {
		return ""
	}
	return Digest([]byte("realmctl.systemd.node.v1\x00" + id))
}

func safeDirectory(p string) bool {
	return p != "/" && filepath.IsAbs(p) && filepath.Clean(p) == p && strings.TrimSpace(p) == p &&
		len(p) <= 2048 && utf8.ValidString(p) && strings.IndexFunc(p, unicode.IsControl) < 0
}

func (s Site) Valid() bool {
	return safeDirectory(s.Dir) && safeDirectory(s.Data) && ValidHash(s.Node) && ValidHash(s.Unit) && ValidHash(s.Stamp) &&
		(s.Peer == "" || ValidHash(s.Peer)) && len(s.Listen) <= 300 && strings.IndexFunc(s.Listen, unicode.IsControl) < 0 && s.PID >= 0
}

func (s Site) SupportsPair() bool {
	if s.PortConflict {
		return false
	}
	if s.Listen == "" {
		return true
	}
	h, p, e := net.SplitHostPort(s.Listen)
	port, err := strconv.Atoi(p)
	return e == nil && net.ParseIP(h).IsLoopback() && err == nil && port > 0 && port <= 65535 && port != 22 && port != 8687
}

func (s Site) sameInstallation(now Site) bool {
	return s.Dir == now.Dir && s.Data == now.Data && s.Node == now.Node && s.Unit == now.Unit && (s.Peer == "" || s.Peer == now.Peer)
}

func (r Request) checkSite() error {
	if r.Site == nil {
		if !r.Claim && r.Pair == "" {
			return nil
		}
	} else if r.Site.Valid() && r.Site.ID() == r.Server && (r.Site.Registered || r.Claim) &&
		(!r.Claim || r.Action == Upgrade) && (r.Pair == "" || r.Claim && (r.Pair == "read" || r.Pair == "manage") && r.Site.SupportsPair()) {
		return nil
	}
	return errors.New("接管预览无效，请重新核对目标机和权限")
}

// The persistent record binds a known systemd service to its root and data
// directory. The only accepted operations are still realmctl upgrade/rollback.
type registration struct {
	Site  Site   `json:"site"`
	Task  string `json:"task"`
	Pair  string `json:"pair,omitempty"`
	Build Image  `json:"build"`
}

func siteFile(name string) string { return filepath.Join(SiteBase, name) }

func absent(path string) bool {
	_, err := os.Lstat(path)
	return os.IsNotExist(err)
}

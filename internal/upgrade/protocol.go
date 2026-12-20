// Package upgrade defines the private protocol between a realmctl owner and
// the fixed, short-lived upgrade worker on an SSH-provisioned Linux machine.
package upgrade

import (
	"crypto/sha256"
	"encoding/pem"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	WorkerProtocol = "realmctl-upgrade-v1"
	Upgrade        = "upgrade"
	Rollback       = "rollback"
)

var (
	hexID       = regexp.MustCompile("^[0-9a-f]{36}$")
	hexHash     = regexp.MustCompile("^[0-9a-f]{64}$")
	versionName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._+-]{0,95}$`)
	tag         = regexp.MustCompile(`^v([0-9]{1,9})\.([0-9]{1,9})\.([0-9]{1,9})$`)
)

func ValidHash(h string) bool    { return hexHash.MatchString(h) }
func ValidID(id string) bool     { return hexID.MatchString(id) }
func ValidVersion(v string) bool { return v == "current" || v == "latest" || tag.MatchString(v) }
func Digest(b []byte) string     { return fmt.Sprintf("%x", sha256.Sum256(b)) }

type Image struct {
	Version string `json:"version"`
	Hash    string `json:"sha256"`
}

func (i Image) Valid() bool { return versionName.MatchString(i.Version) && hexHash.MatchString(i.Hash) }

// A backup is usable only when the installed file is still the exact build
// which replaced it. Never restore an unrelated, manually replaced program.
type Backup struct {
	Old Image `json:"old"`
	New Image `json:"new"`
}

func (b Backup) Matches(current Image) bool {
	return current.Valid() && b.Old.Valid() && b.New == current && b.Old.Hash != current.Hash
}

type Request struct {
	ID     string `json:"id"`
	Action string `json:"action"`
	Server string `json:"server"`
	From   Image  `json:"from"`
	To     Image  `json:"to"`
	Site   *Site  `json:"site,omitempty"`
	Claim  bool   `json:"claim,omitempty"`
	Pair   string `json:"pair,omitempty"`
}

func (r Request) Check() error {
	if !ValidID(r.ID) || !hexHash.MatchString(r.Server) || !r.From.Valid() || !r.To.Valid() || (r.Action != Upgrade && r.Action != Rollback) {
		return errors.New("升级清单格式无效")
	}
	if err := r.checkSite(); err != nil {
		return err
	}
	if r.Action == Upgrade && older(r.To.Version, r.From.Version) {
		return errors.New("目标版本低于在用版本，如需还原请使用回滚")
	}
	return nil
}

func older(next, current string) bool {
	a, b := tag.FindStringSubmatch(next), tag.FindStringSubmatch(current)
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	for i := 1; i < len(a); i++ {
		x, _ := strconv.Atoi(a[i])
		y, _ := strconv.Atoi(b[i])
		if x != y {
			return x < y
		}
	}
	return false
}

type Result struct {
	ID      string `json:"id"`
	State   string `json:"state"`
	Problem string `json:"problem,omitempty"`
}

func (r Result) Valid(id string) bool {
	if r.ID != id || !ValidID(id) || len(r.Problem) > 512 || strings.ContainsAny(r.Problem, "\r\n\x00") {
		return false
	}
	switch r.State {
	case "succeeded", "unchanged":
		return r.Problem == ""
	case "failed", "rolled_back", "rollback_failed":
		return r.Problem != ""
	}
	return false
}

// ServerID uses the same public certificate fingerprint as realmctl peers.
// The private key and the owner's API token never cross SSH.
func ServerID(dir string) string {
	raw, err := regular(filepath.Join(dir, "peer-identity.pem"), 65536)
	if err != nil {
		return ""
	}
	cert, _ := pem.Decode(raw)
	if cert == nil || cert.Type != "CERTIFICATE" {
		return ""
	}
	return Digest(cert.Bytes)
}

package sshlink

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"realmctl/internal/paths"
	"realmctl/internal/store"
)

const (
	ProfileSystem   = "system"
	ProfilePassword = "password"
	ProfileKey      = "key"
	profileDir      = "ssh-profiles"
	profileFile     = "profiles.json"
	maxProfiles     = 512
	maxProfileBytes = 12 << 20
	maxSecretBytes  = 24 << 10
)

var (
	errProfile   = errors.New("SSH 主机资料不可用，请检查目录权限和备份")
	errSecret    = errors.New("SSH 凭据无法解密，请核对主机密钥文件与备份")
	ErrDuplicate = errors.New("该名称已在 SSH 清单中，请选择其他别名或编辑原记录")
)

// Profile is the public, owner-only projection. Secrets and encrypted blobs
// are never fields of inventory responses, deployments or application data.
type Profile struct {
	Name        string `json:"name"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	User        string `json:"user"`
	Auth        string `json:"auth"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Via         string `json:"via,omitempty"`
}

type Credential struct {
	Password   string `json:"password,omitempty"`
	PrivateKey string `json:"private_key,omitempty"`
	Passphrase string `json:"passphrase,omitempty"`
}

type sealedProfile struct {
	Profile
	Encrypted []byte `json:"encrypted,omitempty"`
}

func profileRoot(dir string) string { return filepath.Join(dir, profileDir) }

func inventoryLock(dir string) (*os.File, error) {
	root := profileRoot(dir)
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, errProfile
	}
	fi, err := os.Lstat(root)
	if err != nil || !fi.IsDir() || fi.Mode().Perm()&0077 != 0 {
		return nil, errProfile
	}
	return paths.LockWithin(root, 2*time.Second)
}

func validFingerprint(fp string) bool {
	if !strings.HasPrefix(fp, "SHA256:") {
		return false
	}
	b, err := base64.RawStdEncoding.Strict().DecodeString(strings.TrimPrefix(fp, "SHA256:"))
	return err == nil && len(b) == sha256.Size && "SHA256:"+base64.RawStdEncoding.EncodeToString(b) == fp
}

// Alias keys never reach OpenSSH. Resolve them through the approved profile
// before parsing the endpoint; the SSH host and user grammar stays ASCII.
var profileAlias = regexp.MustCompile(`^[\p{Han}A-Za-z0-9_][\p{Han}A-Za-z0-9_.·（） -]{0,63}$`)

func validAlias(s string) bool {
	return profileAlias.MatchString(s) && strings.TrimSpace(s) == s && net.ParseIP(s) == nil && !strings.EqualFold(s, "none")
}

// A stored jump can also refer to a removed profile. Keep the binding
// readable so route() can block the connection until it is repaired.
func validReference(name string) bool {
	if validAlias(name) {
		return true
	}
	_, err := arguments(name)
	return err == nil && !strings.EqualFold(name, "none")
}

func (p Profile) Addr() string {
	return net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
}
func (p Profile) Endpoint() string {
	if p.User == "" {
		return p.Addr()
	}
	return p.User + "@" + p.Addr()
}
func (p Profile) native() bool { return p.Auth == ProfilePassword || p.Auth == ProfileKey }

func validateHost(host string, port int) error {
	if len(host) == 0 || len(host) > 253 || port < 1 || port > 65535 {
		return errors.New("请输入有效的主机地址和 SSH 端口")
	}
	if ip := net.ParseIP(host); ip != nil {
		if !ip.IsMulticast() && !ip.IsUnspecified() {
			return nil
		}
	} else if hostName.MatchString(host) && !strings.Contains(host, "..") {
		return nil
	}
	return errors.New("请输入有效的 IP 或主机名，不要包含协议、路径或 SSH 参数")
}

func (p Profile) validate() error {
	if !validAlias(p.Name) {
		return errors.New("别名请用 1 至 64 个字符，支持中文、英文、数字、空格及 ._-·（），不能是 IP 或 none")
	}
	if err := validateHost(p.Host, p.Port); err != nil {
		return err
	}
	if p.User != "" && !userName.MatchString(p.User) || p.native() && p.User == "" {
		return errors.New("请填写正确的 SSH 登录账号")
	}
	if p.Auth == ProfileSystem && p.Fingerprint == "" {
		return nil
	}
	if !p.native() {
		return errors.New("请选择系统 OpenSSH、密码或私钥认证")
	}
	if !validFingerprint(p.Fingerprint) {
		return errors.New("请先独立核对并确认目标服务器的 SHA256 主机指纹")
	}
	return nil
}

// ParseProfile accepts an SSH address without interpreting any ssh options.
func ParseProfile(name, target string) (Profile, error) {
	p := Profile{Name: name, Auth: ProfileSystem, Port: 22}
	if _, err := arguments(target); err != nil {
		return p, err
	}
	if user, h, ok := strings.Cut(target, "@"); ok {
		p.User = user
		target = h
	}
	if h, n, err := net.SplitHostPort(target); err == nil {
		p.Host = h
		p.Port, _ = strconv.Atoi(n)
	} else {
		p.Host = strings.Trim(target, "[]")
	}
	return p, p.validate()
}

func profileKey(dir string, create bool) (cipher.AEAD, error) {
	root := profileRoot(dir)
	key, err := privateFile(root, "master.key", 32)
	if err != nil {
		return nil, errSecret
	}
	if key == nil && create {
		key = make([]byte, 32)
		if _, err = io.ReadFull(rand.Reader, key); err != nil {
			return nil, errSecret
		}
		if err = store.WritePrivate(filepath.Join(root, "master.key"), key); err != nil {
			return nil, errSecret
		}
	}
	defer clear(key)
	if len(key) != 32 {
		return nil, errSecret
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errSecret
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// Changing the destination, account, authentication or pinned key cannot
// silently forward a saved password to another endpoint. Routing may change.
func (p Profile) binding() []byte {
	p.Via = ""
	raw, _ := json.Marshal(p)
	return raw
}
func (p sealedProfile) credential(dir string) (Credential, error) {
	var c Credential
	a, err := profileKey(dir, false)
	if err != nil {
		return c, errSecret
	}
	raw, err := a.Open(nil, nil, p.Encrypted, p.binding())
	if err != nil {
		return c, errSecret
	}
	defer clear(raw)
	if json.Unmarshal(raw, &c) != nil {
		return Credential{}, errSecret
	}
	return c, nil
}
func (c Credential) signer() (ssh.Signer, error) {
	b := []byte(c.PrivateKey)
	defer clear(b)
	if c.Passphrase != "" {
		return ssh.ParsePrivateKeyWithPassphrase(b, []byte(c.Passphrase))
	}
	return ssh.ParsePrivateKey(b)
}

func sealProfile(dir string, p Profile, c Credential, previous sealedProfile, createKey bool) (sealedProfile, error) {
	record := sealedProfile{Profile: p}
	if !p.native() {
		if c != (Credential{}) {
			return record, errors.New("系统 OpenSSH 模式不能提交密码或私钥")
		}
		return record, nil
	}
	if c == (Credential{}) && len(previous.Encrypted) > 0 && string(previous.binding()) == string(p.binding()) {
		record.Encrypted = previous.Encrypted
		_, err := record.credential(dir)
		return record, err
	}
	switch p.Auth {
	case ProfilePassword:
		if c.Password == "" || len(c.Password) > 1024 || c.PrivateKey != "" || c.Passphrase != "" {
			return record, errors.New("请提供目标机 SSH 密码，最多 1024 字节")
		}
	case ProfileKey:
		if c.Password != "" || c.PrivateKey == "" || len(c.PrivateKey) > maxSecretBytes || len(c.Passphrase) > 1024 {
			return record, errors.New("请输入 SSH 私钥，最多 24 KiB")
		}
		if _, err := c.signer(); err != nil {
			return record, errors.New("私钥格式或私钥口令不正确")
		}
	}
	a, err := profileKey(dir, createKey)
	if err != nil {
		return record, err
	}
	raw, err := json.Marshal(c)
	if err != nil {
		return record, errSecret
	}
	defer clear(raw)
	record.Encrypted = a.Seal(nil, nil, raw, p.binding())
	return record, nil
}

func loadProfiles(dir string) (map[string]sealedProfile, error) {
	rows := map[string]sealedProfile{}
	root := profileRoot(dir)
	fi, err := os.Lstat(root)
	if os.IsNotExist(err) {
		return rows, nil
	}
	if err != nil || !fi.IsDir() || fi.Mode().Perm()&0077 != 0 {
		return nil, errProfile
	}
	data, e := privateFile(root, profileFile, maxProfileBytes)
	if e != nil || data != nil && (json.Unmarshal(data, &rows) != nil || rows == nil || len(rows) > maxProfiles) {
		return nil, errProfile
	}
	for id, r := range rows {
		if id != r.Name || r.validate() != nil || r.native() != (len(r.Encrypted) > 0) {
			return nil, errProfile
		}
		if r.Via != "" {
			if !validReference(r.Via) || r.Via == id {
				return nil, errProfile
			}
		}
	}
	return rows, nil
}
func saveProfiles(dir string, rows map[string]sealedProfile) error {
	raw, err := json.Marshal(rows)
	if err != nil || len(raw) > maxProfileBytes || len(rows) > maxProfiles {
		return errors.New("主机资料达到容量上限，请先清理不使用的记录")
	}
	if store.WritePrivate(filepath.Join(profileRoot(dir), profileFile), raw) != nil {
		return errProfile
	}
	return nil
}

func (v InventoryView) endpoint(name string) string {
	if p, ok := v.profiles[name]; ok {
		return p.Endpoint()
	}
	return name
}
func (v InventoryView) checkVia(target, via string, native bool) error {
	if via == "" {
		return nil
	}
	if !v.contains(via) || target == via || strings.EqualFold(via, "none") {
		return errors.New("请选择清单内另一台可用的跳板")
	}
	if v.Jumps[via] != "" {
		return errors.New("这里只支持经单台前置机跳转")
	}
	for _, parent := range v.Jumps {
		if parent == target {
			return errors.New("请先解除使用该跳板的其他关系")
		}
	}
	if !native && v.profiles[via].native() {
		return errors.New("使用托管凭据跳板时，请为目标机也配置密码或私钥并核对指纹")
	}
	return nil
}

// SaveProfile only replaces an existing mapping with explicit intent and a
// matching revision. Concurrent panel and CLI writers use the same lock.
func SaveProfile(dir string, p Profile, c Credential, revision string, replace bool) error {
	if err := p.validate(); err != nil {
		return err
	}
	lock, err := inventoryLock(dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	v, err := Routes(dir)
	if err != nil {
		return err
	}
	if revision != v.Revision {
		return ErrChanged
	}
	old, exists := v.profiles[p.Name]
	if !exists && (v.contains(p.Name) || v.Jumps[p.Name] != "") {
		return ErrDuplicate
	}
	if !exists && replace {
		return ErrChanged
	}
	if exists && !replace {
		if p == old.Profile && c == (Credential{}) {
			return nil
		}
		return ErrDuplicate
	}
	for name, row := range v.profiles {
		if name != p.Name && strings.EqualFold(name, p.Name) {
			return ErrDuplicate
		}
		if name != p.Name && strings.EqualFold(row.Endpoint(), p.Endpoint()) {
			return errors.New("同一账号和 SSH 地址已登记为其他别名")
		}
	}
	if err = v.checkVia(p.Name, p.Via, p.native()); err != nil {
		return err
	}
	for child, parent := range v.Jumps {
		if parent == p.Name && p.native() && !v.profiles[child].native() {
			return errors.New("请先为使用此跳板的目标机配置托管凭据")
		}
	}
	create := true
	for _, row := range v.profiles {
		if row.native() {
			create = false
			break
		}
	}
	record, err := sealProfile(dir, p, c, old, create)
	if err != nil {
		return err
	}
	if p.Via != "" && !p.native() {
		if err = ensureJumpConfig(dir); err != nil {
			return err
		}
	}
	v.profiles[p.Name] = record
	return saveProfiles(dir, v.profiles)
}

func (v *InventoryView) includeProfiles(dir string) error {
	var err error
	v.profiles, err = loadProfiles(dir)
	if err != nil {
		return err
	}
	v.Profiles = map[string]Profile{}
	for name, row := range v.profiles {
		if v.contains(name) || v.Jumps[name] != "" {
			return errProfile
		}
		v.Profiles[name] = row.Profile
		if row.Via != "" {
			v.Jumps[name] = row.Via
		}
	}
	for name := range v.Profiles {
		v.Hosts = append(v.Hosts, name)
	}
	slices.Sort(v.Hosts)
	for _, via := range v.Jumps {
		if v.Jumps[via] != "" {
			return errRoute
		}
	}
	raw, _ := json.Marshal([]any{v.Hosts, v.Jumps, v.profiles})
	digest := sha256.Sum256(raw)
	v.Revision = hex.EncodeToString(digest[:])
	return nil
}

// Identities includes mapped destinations for private-address filtering.
func Identities(dir string) ([]string, error) {
	v, err := Routes(dir)
	if err != nil {
		return nil, err
	}
	out := slices.Clone(v.Hosts)
	for _, p := range v.Profiles {
		out = append(out, p.Endpoint())
	}
	return out, nil
}

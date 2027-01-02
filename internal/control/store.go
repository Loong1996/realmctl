// Package control implements HopAxis' single writer. Only Node processes own listeners.
package control

import (
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Loong1996/HopAxis/v2/internal/hostguard"
	"github.com/Loong1996/HopAxis/v2/internal/identity"
	"github.com/Loong1996/HopAxis/v2/internal/nativepack"
	"github.com/Loong1996/HopAxis/v2/internal/persist"
	"github.com/Loong1996/HopAxis/v2/internal/spec"
	"golang.org/x/crypto/bcrypt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const schema = `
CREATE TABLE IF NOT EXISTS versions (revision INTEGER PRIMARY KEY, body BLOB NOT NULL, summary BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS jobs (revision INTEGER PRIMARY KEY AUTOINCREMENT,id TEXT NOT NULL UNIQUE,body BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS assignments (id TEXT PRIMARY KEY,body BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS nodes (id TEXT PRIMARY KEY, cert TEXT NOT NULL DEFAULT '', token TEXT, expires INTEGER, status BLOB);
CREATE TABLE IF NOT EXISTS api_keys (id TEXT PRIMARY KEY,digest TEXT NOT NULL UNIQUE,body BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS batches (node TEXT NOT NULL, id TEXT NOT NULL, digest TEXT NOT NULL, at INTEGER NOT NULL, PRIMARY KEY(node,id));
CREATE TABLE IF NOT EXISTS usage (day TEXT NOT NULL,node TEXT NOT NULL,role TEXT NOT NULL,service TEXT NOT NULL,listener TEXT NOT NULL,rx INTEGER NOT NULL,tx INTEGER NOT NULL,incomplete INTEGER NOT NULL,PRIMARY KEY(day,node,role,service,listener));
CREATE TABLE IF NOT EXISTS events (seq INTEGER PRIMARY KEY, at TEXT NOT NULL, actor TEXT NOT NULL, action TEXT NOT NULL, object TEXT NOT NULL);
`

type Options struct {
	UnattendedSetup                                          bool
	AuditDir, AuditServer, AuditClientDir                    string
	NodeHTTP, NodeTCP                                        string
	HAID, HAPin                                              string
	SSHTargets                                               string
	NodePackageDir, NodePackageSources                       string
	AllowOfficialPackages, DisableOfficialPackages           bool
	UpdateBridge, UpdateDir                                  string
	ReleaseDir                                               string
	Profile                                                  string
	DataDir, Version, Advertise, Password, CertFile, KeyFile string
}
type credentials struct {
	Root, Server identity.Pair
	PasswordHash []byte
}
type snapshot struct {
	Revision int64
	Catalog  spec.Catalog
	Plan     spec.Plan
}
type preview struct {
	ix                   ixBook
	plugin               *pluginBinding
	memberKernels        *kernelApproval
	session, kernelProof string
	actor                string
	expires              time.Time
	base                 int64
	next                 snapshot
}
type Server struct {
	rejoin           rejoinState
	startup          panelStartup
	links            secureSettings
	records          recordService
	settingsCache    map[string]settingsRecord
	console          controllerSettings
	channels         channelPool
	ha               haRuntime
	journal          panelJournal
	database         databaseRuntime
	access           accessState
	ix               ixRuntime
	flows            flowRuntime
	delivery         deliveryStatus
	sshUpgrade       map[string]upgradeTicket
	carrier          carrierRuntime
	widgetAssets     widgetAssets
	site             siteRuntime
	ingressReviews   map[string]ingressReview
	supportTimer     *time.Timer
	support          *supportBatch
	health           healthRuntime
	payRuntime       paymentRuntime
	traffic          communicationRuntime
	portalAuth       portalAuthRuntime
	managementRelays managementRelayCache
	remote           sshRuntime
	installations    installationProgress
	nodePackages     nodePackageRuntime
	settledUsage     map[string]meteredWindow
	dashboard        dashboardIndex
	externalServices map[string]externalServiceSnapshot
	updates          updateRuntime
	sources          sourceStats
	apps             appRegistry
	accountLimits    *accountLimitRuntime
	inflight         *deployment
	heartbeat        *heartbeatIndex
	handoff          handoffState
	stop             context.CancelFunc
	workers          sync.WaitGroup
	options          Options
	db               *persist.Store
	auth             credentials
	fingerprint      string
	tls              *tls.Config
	mu               sync.Mutex
	plans            map[string]preview
	sessions         map[string]time.Time
	verified         map[string]time.Time
	siteImported     bool
	attempts         map[string]attempt
}
type fail struct {
	code int
	msg  string
}

func (e *fail) Error() string            { return e.msg }
func problem(code int, msg string) error { return &fail{code, msg} }

func Open(o Options) (*Server, error) {
	if o.ReleaseDir != "" && !filepath.IsAbs(o.ReleaseDir) {
		return nil, errors.New("分发目录必须使用独立绝对路径")
	}
	if o.Profile != "" && o.Profile != "light" && o.Profile != "full" {
		return nil, errors.New("首次安装模式仅限 light 或 full")
	}
	var host string
	if o.Advertise != "" {
		u, e := url.Parse(o.Advertise)
		if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" {
			return nil, errors.New("对外管理地址须为 https://主机:端口")
		}
		host = u.Hostname()
	}
	if err := o.ValidateHA(); err != nil {
		return nil, err
	}
	var db *persist.Store
	var e error
	if o.HAEnabled() {
		db, e = persist.OpenExistingController(o.DataDir, primarySchema(), o.haCheck(host))
	} else {
		db, e = persist.Open(o.DataDir, "controller", primarySchema())
	}
	if e != nil {
		return nil, e
	}
	if err := checkHandoff(o.DataDir); err != nil {
		db.Close()
		return nil, err
	}
	if err := nativepack.Configure(o.DataDir, o.Version, o.AllowOfficialPackages); err != nil {
		db.Close()
		return nil, err
	}
	s := &Server{options: o, db: db, plans: map[string]preview{}, sessions: map[string]time.Time{}, attempts: map[string]attempt{}}
	if !o.HAEnabled() {
		if e = s.activateSite(); e != nil {
			db.Close()
			return nil, e
		}
	}
	if e = s.init(host); e != nil {
		db.Close()
		return nil, e
	}
	if o.HAEnabled() {
		s.ha.started = time.Now()
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		e := s.CheckWriter(c)
		cancel()
		p, _, pe := s.db.Primary()
		if e != nil || pe != nil || !identity.Matches(o.HAPin, clusterPin(p, s.auth.Root.Cert, s.fingerprint, o.Advertise)) {
			db.Close()
			return nil, errors.New("启动前核对主库写锁或自动接管指纹失败")
		}
		if err := audit(s.db, "system", "ha_active", o.HAID); err != nil {
			db.Close()
			return nil, err
		}
	}
	if e = s.loadConsoleSettings(); e != nil {
		db.Close()
		return nil, e
	}
	if e = s.site.load(db); e != nil {
		db.Close()
		return nil, e
	}
	if e = s.initNodePackages(); e != nil {
		db.Close()
		return nil, e
	}
	if e = s.apps.load(db); e != nil {
		db.Close()
		return nil, e
	}
	if e = recoverMeteredPorts(db); e != nil {
		db.Close()
		return nil, e
	}
	if e = db.Update(captureLogicalScopes); e != nil {
		db.Close()
		return nil, e
	}
	s.options.Password = ""
	if settings, err := s.visibleUpdateSettings(); err == nil {
		s.updateBadge(settings)
	}
	if e = s.initSSH(); e != nil {
		db.Close()
		return nil, e
	}
	if e = s.initCommunication(); e != nil {
		db.Close()
		return nil, e
	}
	s.access.wake = make(chan struct{}, 1)
	s.ix.wake = make(chan struct{}, 1)
	if e = s.loadLinks(); e != nil {
		db.Close()
		return nil, e
	}
	if e = s.startRecords(); e != nil {
		db.Close()
		return nil, e
	}
	s.startWorkers()
	return s, nil
}
func (s *Server) startWorkers() {
	ctx, cancel := context.WithCancel(context.Background())
	s.stop = cancel
	s.remote.context = ctx
	for _, m := range modules {
		if m.Run != nil {
			s.workers.Go(func() { s.runModule(ctx, m) })
		}
	}
}
func (s *Server) Close() error {
	s.stopRecovery("shutdown")
	s.links.listeners.stop()
	s.database.close()
	s.CloseManagementEvents()
	s.channels.wait.Wait()
	s.mu.Lock()
	if s.supportTimer != nil {
		s.supportTimer.Stop()
	}
	s.support = nil
	s.mu.Unlock()
	if s.stop != nil {
		s.stop()
		s.workers.Wait()
	}
	return errors.Join(s.records.close(), s.db.Close())
}
func (s *Server) TLSConfig() *tls.Config {
	cfg := s.tls.Clone()
	if s.options.CertFile == "" {
		identity.RefreshPanelTLS(cfg, s.auth.Root, time.Now)
	}
	return cfg
}
func (s *Server) Fingerprint() string { return s.fingerprint }
func (s *Server) init(host string) error {
	err := persist.Load(s.db, "auth", &s.auth)
	if errors.Is(err, sql.ErrNoRows) {
		if s.options.HAEnabled() {
			return errors.New("自动接管不允许创建新的控制器身份")
		}
		if n := len(s.options.Password); n < 12 || n > 72 {
			return errors.New("首次启动请设置 12 至 72 字节的管理员密码文件")
		}
		if s.auth.PasswordHash, err = bcrypt.GenerateFromPassword([]byte(s.options.Password), 12); err != nil {
			return err
		}
		if s.auth.Root, err = identity.Authority("HopAxis Management"); err != nil {
			return err
		}
		if s.auth.Server, err = s.auth.Root.PanelServer("HopAxis", "localhost", "127.0.0.1", "::1", "controller", host); err != nil {
			return err
		}
		err = s.db.Update(func(tx *sql.Tx) error {
			if err := resetRecovery(tx, s.auth, s.options.Password); err != nil {
				return err
			}
			if e := persist.Save(tx, "auth", s.auth); e != nil {
				return e
			}
			// Only creation of a controller identity can require the new wizard.
			s.startup.Required = !s.options.UnattendedSetup
			if err := persist.Save(tx, startupKey, s.startup); err != nil {
				return err
			}
			if err := persist.Save(tx, firstSetupKey, s.startup.Required); err != nil {
				return err
			}
			if err := persist.Save(tx, appKey, appDefaults(s.options.Profile)); err != nil {
				return err
			}
			if err := s.initUpdateSettings(tx); err != nil {
				return err
			}
			if e := persist.Save(tx, communicationKey, defaultCommunication("adaptive")); e != nil {
				return e
			}
			return commitVersion(tx, snapshot{}, spec.Job{Actor: "system"})
		})
	}
	if err != nil {
		return err
	}
	if err := persist.Load(s.db, startupKey, &s.startup); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var cert tls.Certificate
	var e error
	if s.options.CertFile != "" || s.options.KeyFile != "" {
		cert, e = identity.LoadTLS(s.options.CertFile, s.options.KeyFile)
	} else {
		// Reissue older, overlong management leaves without replacing the
		// CA or key pinned by deployed Nodes. Never modify an operator cert.
		saved := s.auth.Server
		if s.auth.Server, e = s.auth.Root.RenewPanel(saved, time.Now()); e != nil {
			return e
		}
		if s.auth.Server != saved {
			if err = persist.Save(s.db, "auth", s.auth); err != nil {
				return err
			}
		}
		cert, e = s.auth.Server.TLS()
	}
	if e != nil {
		return e
	}
	if s.options.CertFile == "" {
		path := filepath.Join(s.options.DataDir, "controller-ca.pem")
		if e := os.WriteFile(path, []byte(s.auth.Root.Cert), 0600); e != nil {
			return e
		}
	}
	s.fingerprint = identity.Fingerprint(cert.Leaf)
	roots, e := s.auth.Root.Root()
	if e != nil {
		return e
	}
	s.tls = &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{cert}, ClientAuth: tls.VerifyClientCertIfGiven, ClientCAs: roots}
	return nil
}

func audit(db persist.DB, actor, action, object string) error {
	_, err := db.Exec("INSERT INTO events(at,actor,action,object) VALUES(?,?,?,?)", time.Now().UTC().Format(time.RFC3339Nano), actor, action, object)
	return err
}
func read[T any](db persist.DB, q string, a ...any) (out T, err error) {
	rows, err := db.Query(q, a...)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return out, err
		}
		return out, sql.ErrNoRows
	}
	// Decode before closing the row. RawBytes borrows the driver's buffer
	// until Next, Scan or Close, avoiding a second copy of large snapshots.
	var b sql.RawBytes
	if err := rows.Scan(&b); err != nil {
		return out, err
	}
	err = json.Unmarshal(b, &out)
	if closeErr := rows.Close(); closeErr != nil {
		var zero T
		return zero, closeErr
	}
	return out, err
}
func list[T any](db persist.DB, q string) ([]T, error) {
	rows, e := db.Query(q)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		var b []byte
		var item T
		if e = rows.Scan(&b); e != nil {
			return nil, e
		}
		if e = json.Unmarshal(b, &item); e != nil {
			return nil, e
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
func current(db persist.DB) (snapshot, error) {
	cur, err := read[snapshot](db, "SELECT body FROM versions ORDER BY revision DESC LIMIT 1")
	if err == nil {
		cur.Plan.MeterPools, err = meterPools(db)
	}
	if err == nil {
		err = attachMeteredHolds(db, &cur)
	}
	if err == nil {
		err = attachSelfHolds(db, &cur)
	}
	if err == nil {
		err = attachCommerceHolds(db, &cur)
	}
	if err == nil {
		wg, e := loadManagedWG(db)
		err = e
		cur.Plan.ManagedWG = wg.routes()
	}
	if err == nil {
		err = ixAttach(db, &cur)
	}
	return cur, err
}
func commitVersion(tx *sql.Tx, next snapshot, j spec.Job) error {
	head := spec.History{Revision: next.Revision, CreatedAt: time.Now().UTC(), Actor: j.Actor, Changes: j.Changes}
	body, err := json.Marshal(next)
	if err != nil {
		return err
	}
	h, err := json.Marshal(head)
	if err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO versions VALUES(?,?,?)", next.Revision, body, h); err != nil {
		return err
	}
	// A deleted ID must never retain active credentials on recreation.
	var removed []string
	rows, err := tx.Query("SELECT id FROM nodes UNION SELECT id FROM assignments")
	if err != nil {
		return err
	}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		if _, ok := getNode(next.Catalog, id); !ok {
			removed = append(removed, id)
		}
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, id := range removed {
		if _, err = tx.Exec("UPDATE maintenance SET request=NULL,status='revoked' WHERE node=? AND status='pending'", id); err != nil {
			return err
		}
		if _, err = tx.Exec("DELETE FROM nodes WHERE id=?", id); err != nil {
			return err
		}
		if _, err = tx.Exec("DELETE FROM kv WHERE k=? AND k LIKE 'assignment-head/%'", "assignment-head/"+id); err != nil {
			return err
		}
		if _, err = tx.Exec("DELETE FROM assignments WHERE id=?", id); err != nil {
			return err
		}
	}
	if err := saveLogicalLinks(tx, next); err != nil {
		return err
	}
	if err := pruneEntrySettings(tx, next.Catalog, removed); err != nil {
		return err
	}
	if err := syncBudgets(tx, next.Plan); err != nil {
		return err
	}
	if err := pruneHostInventory(tx, next, removed); err != nil {
		return err
	}
	if err := pruneCommunication(tx, removed); err != nil {
		return err
	}
	if err := powerCancel(tx, removed, "节点已删除"); err != nil {
		return err
	}
	if err := disableAddressWatch(tx, removed); err != nil {
		return err
	}
	if err := pruneMetrics(tx, removed); err != nil {
		return err
	}
	if err := pruneOpsHosts(tx, next.Catalog); err != nil {
		return err
	}
	if err := pruneDispatchQuotas(tx, next.Catalog); err != nil {
		return err
	}
	if err := pruneBoard(tx, next.Catalog); err != nil {
		return err
	}
	if err := ixPrune(tx, next.Catalog); err != nil {
		return err
	}
	if err := syncAccessNames(tx, next.Catalog.AccessGroups); err != nil {
		return err
	}
	if err := commitTargetPolicy(tx, next.Catalog, j); err != nil {
		return err
	}
	return audit(tx, j.Actor, "commit", fmt.Sprint(next.Revision))
}
func getNode(c spec.Catalog, id string) (spec.Node, bool) {
	for _, n := range c.Nodes {
		if n.ID == id {
			return n, true
		}
	}
	return spec.Node{}, false
}
func status(db persist.DB, id string) (spec.NodeStatus, error) {
	n := spec.NodeStatus{ID: id}
	var b []byte
	var cert string
	e := db.QueryRow("SELECT cert,status FROM nodes WHERE id=?", id).Scan(&cert, &b)
	if errors.Is(e, sql.ErrNoRows) {
		return n, nil
	}
	if e != nil {
		return n, e
	}
	e = decodeNodeStatus(&n, cert != "", b)
	return n, e
}

type stateRead struct {
	reuseCatalog bool
	skipUsage    bool
	day          string
}

func (s *Server) state(controller string, admin bool) (spec.State, error) {
	return s.projectState(controller, admin, stateRead{})
}

func (s *Server) projectState(controller string, admin bool, view stateRead) (spec.State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, e := current(s.db)
	if e != nil {
		return spec.State{}, e
	}
	return s.readState(controller, admin, cur, view)
}

// Server.mu is held by the caller throughout the projection.
func (s *Server) readState(controller string, admin bool, cur snapshot, view stateRead) (spec.State, error) {
	var e error
	out := spec.State{Version: s.options.Version, Revision: cur.Revision}
	if !view.reuseCatalog {
		out.Catalog, out.Plan = cur.Catalog, cur.Plan
		if !admin {
			publicSelfState(&out)
		}
	}
	if admin {
		if notice := s.updates.notice.Load(); notice != nil {
			out.UpdateAvailable = *notice
		}
		out.SitePages = s.siteMenu("admin")
		if out.EntryVisibility, e = readEntryVisibility(s.db); e != nil {
			return out, e
		}
		out.DisabledPages = s.disabledPages()
		apps := s.apps.value.Load()
		out.HiddenPages = apps.Hidden
		if apps.Menu.UseCase != "" || apps.Menu.Favorites != nil {
			out.Menu = &apps.Menu
		}
		out.ExternalDatabase = s.db.External()
		out.Fingerprint = s.fingerprint
		out.Controller = controller
		if out.Keys, e = list[spec.APIKey](s.db, "SELECT body FROM api_keys ORDER BY rowid DESC"); e != nil {
			return out, e
		}
	}
	if out.Nodes, e = stateNodes(s.db, cur.Catalog.Nodes); e != nil {
		return out, e
	}
	for i, node := range cur.Catalog.Nodes {
		st := &out.Nodes[i]
		st.GOSTWGGrants = nil
		if admin {
			setPrimaryStatus(node, st, time.Now())
		} else {
			st.Resources = nil
			st.Update = nil
			st.Drivers = slices.DeleteFunc(st.Drivers, func(d string) bool {
				switch d {
				case "delivery-host-legacy", spec.PathProbeFeature, spec.AutoPortFeature, spec.DeliveryFeature, spec.RouteHealthFeature, spec.RouteProbeFeature, spec.IXFeature, spec.ContinuityFeature, spec.PluginBBRAuto, spec.SourceFeature, spec.ExternalServiceFeature, spec.LifecycleFeature, hostguard.Recovery, hostguard.Conntrack,
					spec.SelfTargetFeature, spec.ManagementRelayFeature, spec.ManagementRelayFrontFeature, spec.ManagementRelayTCPFeature, spec.ManagementRelayTCPFrontOnly,
					spec.KernelFeature, spec.PluginFeature, spec.PluginBBRWrite, spec.PluginBBRFeature, spec.PluginBBRAdvanced, spec.IngressManaged,
					spec.PowerFeature, spec.SupportFeature, spec.IngressFeature, spec.IngressNFT, spec.IngressIPTables,
					spec.ManagedWGFeature, spec.ForwardxWGFeature, spec.MimicFeature, spec.HealthFeature, spec.CarrierFeature:
					return true
				}
				return strings.HasPrefix(d, "upgrade-") || strings.HasPrefix(d, "delivery-linux-") || strings.HasPrefix(d, spec.NodePermissions) || strings.HasPrefix(d, spec.FirewallFeature) || d == spec.PluginBBRUnavailable || strings.HasPrefix(d, spec.PluginBBRHost) || strings.HasPrefix(d, "mimic-needs-") || strings.HasPrefix(d, "forwardxwg-needs-")
			})
		}
	}
	if out.Jobs, e = list[spec.Job](s.db, "SELECT body FROM jobs ORDER BY revision DESC LIMIT 50"); e != nil {
		return out, e
	}
	if !view.reuseCatalog {
		if out.History, e = list[spec.History](s.db, "SELECT summary FROM versions ORDER BY revision DESC LIMIT 50"); e != nil {
			return out, e
		}
	}
	if !view.skipUsage {
		if view.day != "" {
			out.Usage, e = stateUsageDay(s.db, view.day)
		} else {
			out.Usage, e = stateUsage(s.db)
		}
	}
	return out, e
}

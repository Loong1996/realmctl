package updatecenter

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// No paths, environment, passwords, image references or command lines cross
// the mailbox. Only the standard single-controller installation is eligible.
const (
	dbRequest = "database-request.json"
	dbResult  = "database-result.json"
)

type dbOrder struct {
	ID, Driver, Generation string
	Created                time.Time
}

type DatabaseResult struct {
	ID     string `json:"id"`
	Driver string `json:"driver"`
	State  string `json:"state"`
}

var regexpContainerID = regexp.MustCompile("^[0-9a-f]{64}$")

// ManagedDatabaseDir is the mount destination inside the database container.
// The host mountpoint is determined by the Docker daemon.
func ManagedDatabaseDir(driver string) string {
	switch driver {
	case "mysql":
		return "/var/lib/mysql"
	case "postgres":
		return "/var/lib/postgresql/data"
	}
	return ""
}

func databaseDriver(v string) bool { return ManagedDatabaseDir(v) != "" }

func CanProvision(dir string) (Status, bool) {
	st, e := Read(dir, Controller)
	if e != nil || st.Phase != Idle {
		return Status{}, false
	}
	p, e := ReadPorts(dir, st)
	// Older panels reject unknown fields in ports.json. Keep its format
	// intact when a new supervisor is paired with an older panel.
	return st, e == nil && (p.Supervisor == "v2.17.0" || Newer(p.Supervisor, "v2.17.0"))
}

func Provision(dir, driver string) (DatabaseResult, error) {
	st, ok := CanProvision(dir)
	if !ok || !databaseDriver(driver) {
		return DatabaseResult{}, ErrUnavailable
	}
	var old dbOrder
	if readJSON(dir, dbRequest, &old) == nil && old.Generation == st.Generation && time.Since(old.Created) < 12*time.Minute {
		prior := DatabaseProgress(dir, old.ID)
		if prior.State == "pending" {
			if old.Driver != driver {
				return DatabaseResult{}, ErrBusy
			}
			return prior, nil
		}
	}
	req := dbOrder{rand.Text(), driver, st.Generation, time.Now().UTC()}
	return DatabaseResult{req.ID, driver, "pending"}, writeJSON(dir, dbRequest, req, 0600)
}
func DatabaseProgress(dir, id string) DatabaseResult {
	var resp DatabaseResult
	if readJSON(dir, dbResult, &resp) == nil && resp.ID == id && idFormat.MatchString(id) {
		return resp
	}
	var req dbOrder
	if readJSON(dir, dbRequest, &req) == nil && req.ID == id && time.Since(req.Created) < 12*time.Minute {
		return DatabaseResult{id, req.Driver, "pending"}
	}
	return DatabaseResult{State: "expired"}
}

func (d *composePlatform) pollDatabase(ctx context.Context, st Status) {
	var q dbOrder
	if d.base.host == 0 || st.Phase != Idle || readJSON(d.Bridge, dbRequest, &q) != nil || q.Generation != st.Generation || !idFormat.MatchString(q.ID) || !databaseDriver(q.Driver) || time.Since(q.Created) > 2*time.Minute || time.Until(q.Created) > time.Minute {
		return
	}
	if DatabaseProgress(d.Bridge, q.ID).State != "pending" {
		return
	}
	state := "invalid"
	if d.base == d.panelBase() {
		if current, err := d.current(ctx); err == nil && current.Version == st.Version {
			state = d.startDatabase(ctx, q.Driver)
		}
	}
	_ = writeJSON(d.Bridge, dbResult, DatabaseResult{q.ID, q.Driver, state}, 0644)
}

// Use a subdirectory mount, never the whole panel volume. The image sees
// only its socket and init credentials. Neither service has a network.
func (d *composePlatform) databaseArgs(driver string) ([]string, error) {
	if !databaseDriver(driver) || d.base.host == 0 {
		return nil, ErrUnavailable
	}
	name := d.Project + "-" + driver
	data := ManagedDatabaseDir(driver)
	args := []string{"container", "create", "--name", name, "--network", "none", "--restart", "unless-stopped", "--security-opt", "no-new-privileges:true", "--label", "io.hopaxis.install=" + d.base.marker, "--label", "io.hopaxis.database=" + driver,
		"--mount", "type=volume,src=" + name + ",dst=" + data,
		"--mount", "type=volume,src=" + d.Project + "-data,volume-subpath=managed/" + driver + ",dst=/run/hopaxis,volume-nocopy",
		"--health-interval", "5s", "--health-retries", "12", "--health-timeout", "4s"}
	if driver == "mysql" {
		return append(args, "--health-cmd", "grep -qx mysqld /proc/1/comm && mysqladmin --socket=/run/hopaxis/socket/mysql.sock ping --silent", "-e", "MYSQL_ROOT_PASSWORD_FILE=/run/hopaxis/root", "-e", "MYSQL_ROOT_HOST=localhost", "-e", "MYSQL_DATABASE=hopaxis", "-e", "MYSQL_USER=hopaxis", "-e", "MYSQL_PASSWORD_FILE=/run/hopaxis/password", "mysql:8.4", "--socket=/run/hopaxis/socket/mysql.sock", "--skip-networking", "--mysqlx=0", "--skip-log-bin", "--performance-schema=OFF", "--innodb-buffer-pool-size=64M"), nil
	}
	// The application account is not the database superuser. Keep the init
	// script in the root-owned directory, never execute files from the bridge.
	initSQL := filepath.Join(d.StateDir, "postgres-init.sql")
	const sql = `DO $$ BEGIN EXECUTE format('CREATE USER hopaxis PASSWORD %L',pg_read_file('/run/hopaxis/password')); END $$;
ALTER DATABASE hopaxis OWNER TO hopaxis;
`
	if err := os.WriteFile(initSQL, []byte(sql), 0600); err != nil {
		return nil, err
	}
	if err := os.Chmod(initSQL, 0444); err != nil {
		return nil, err
	}
	return append(args, "--health-cmd", "grep -qx postgres /proc/1/comm && pg_isready -h /run/hopaxis/socket -d hopaxis -U hopaxis", "--mount", "type=bind,src="+initSQL+",dst=/docker-entrypoint-initdb.d/10-hopaxis.sql,readonly", "-e", "POSTGRES_DB=hopaxis", "-e", "POSTGRES_PASSWORD_FILE=/run/hopaxis/root", "-e", "POSTGRES_INITDB_ARGS=--auth-local=scram-sha-256", "postgres:17-alpine", "-c", "listen_addresses=", "-c", "unix_socket_directories=/var/run/postgresql,/run/hopaxis/socket"), nil
}

func (d *composePlatform) startDatabase(ctx context.Context, driver string) string {
	if !databaseDriver(driver) {
		return "invalid"
	}
	name := d.Project + "-" + driver
	run := func(args ...string) (string, error) {
		b, e := d.run(ctx, 20*time.Second, args...)
		return strings.TrimSpace(string(b)), e
	}
	exists, e := run("volume", "ls", "--quiet", "--filter", "name=^"+name+"$")
	if e != nil {
		return "unavailable"
	}
	if exists == "" {
		if _, e = run("volume", "create", "--label", "io.hopaxis.install="+d.base.marker, "--label", "io.hopaxis.database="+driver, name); e != nil {
			return "volume"
		}
	}
	raw, e := run("volume", "inspect", name)
	var volumes []struct {
		Name, Driver, Scope string
		Labels, Options     map[string]string
	}
	if e != nil || json.Unmarshal([]byte(raw), &volumes) != nil || len(volumes) != 1 {
		return "volume"
	}
	v := volumes[0]
	if v.Name != name || v.Driver != "local" || v.Scope != "local" || len(v.Options) > 0 || v.Labels["io.hopaxis.install"] != d.base.marker || v.Labels["io.hopaxis.database"] != driver {
		return "conflict"
	}
	users, e := run("container", "ls", "-aq", "--no-trunc", "--filter", "volume="+name)
	if e != nil {
		return "unavailable"
	}
	cid, e := run("container", "ls", "-aq", "--no-trunc", "--filter", "name=^/"+name+"$")
	if e != nil || users != cid {
		return "conflict"
	}
	if cid == "" {
		args, err := d.databaseArgs(driver)
		if err != nil {
			return "create"
		}
		out, err := d.run(ctx, 10*time.Minute, args...)
		if err != nil {
			return "create"
		}
		cid = strings.TrimSpace(string(out))
	}
	if !regexpContainerID.MatchString(cid) {
		return "conflict"
	}
	for i := 0; i < 90; i++ {
		raw, err := run("container", "inspect", cid)
		var rows []struct {
			Config struct{ Labels map[string]string }
			State  struct {
				Running bool
				Health  struct{ Status string }
			}
			HostConfig struct {
				NetworkMode  string
				Privileged   bool
				PortBindings map[string]any
			}
		}
		if err != nil || json.Unmarshal([]byte(raw), &rows) != nil || len(rows) != 1 {
			return "unavailable"
		}
		row := rows[0]
		if row.Config.Labels["io.hopaxis.install"] != d.base.marker || row.Config.Labels["io.hopaxis.database"] != driver || row.HostConfig.NetworkMode != "none" || row.HostConfig.Privileged || len(row.HostConfig.PortBindings) != 0 {
			return "conflict"
		}
		if !row.State.Running {
			if i != 0 {
				return "start"
			}
			if _, e = run("container", "start", cid); e != nil {
				return "start"
			}
		} else if row.State.Health.Status == "healthy" {
			return "ready"
		}
		select {
		case <-ctx.Done():
			return "expired"
		case <-time.After(time.Second):
		}
	}
	return "timeout"
}

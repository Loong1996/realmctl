# Upgrade and roll back

Back up your data and open `/admin`. In Node maintenance, check the architecture, execution permissions and free space before a rollout. For a managed systemd service on a `noexec` mount, use the verified SSH repair or copy the host command. After a successful switch, the node removes redundant private downloads and keeps the previous program, offline sources and shared caches.

On Linux, preview with `sudo hopaxis update --check` and run `sudo hopaxis update`. Add `controller` or `node` on a dual-role server. Compose users can also [update the host supervisor](../../docs/compose-supervisor.md). Preview a removal with `sudo hopaxis uninstall --check`. Removal preserves data by default. The `--purge` flag permanently deletes managed data for the selected role. See [local commands](../../docs/manage.md).

In v2.18.1, an online Node checks its verified local cache first. The controller serves the requested version and architecture and retrieves missing packages from authorized sources. Direct GitHub fallback requires both policies to allow it. Explicit mirrors and offline directories take priority. Older Nodes still use their previous download policy for the first upgrade. Compose image delivery requires an updated host service. Open Node maintenance to view progress or generate a single-use command for the original host.

After upgrading the entry and relay nodes, show the allowlists on the route map. To check one IX port, open the node details and search the inbound access list. Start route diagnostics and make a real client request. Check TCP and UDP separately. A silent UDP destination may be ignoring empty datagrams. Compare traffic in both directions at each hop. You can subscribe to incidents and recovery by protocol in Notifications.

Native and Docker nodes now allow on-demand measurements and individually approved route tracing by default. Check the actual measurement port in Monitoring before allowing traffic from the adjacent upstream node. Firewall rules stay unchanged. Explicit port choices and restrictions still apply. See the [delivery policy](../../docs/node-mirrors.md) and [diagnostics reference](../../docs/route-health.md).

The online Docker installer enrolls the controller on supported Linux hosts with root and systemd. Authorize other deployments separately. Node upgrades target the running panel version by default. You can choose another compatible release newer than the selected nodes. Native Linux nodes and standalone Docker nodes on v2.18.1 allow binary updates by default. On systemd hosts, new release installations using the Compose wizard also set up image updates. Check node details before enrolling an existing service. The primary administrator can choose a version and target in the Update Center. The commands below only run preflight checks.

## Grant local permission

Verify `setup-updates.sh` from the matching release. For an official native Linux controller, run this check.

```sh
sudo sh setup-updates.sh native controller
```

For the official single-file Compose deployment, check your actual project and configuration path. This example assumes project `hopaxis`.

```sh
sudo sh setup-updates.sh docker controller --project hopaxis --file /opt/hopaxis/compose.yaml
```

After checking the result and taking a backup, append `--apply` to the selected command. It can restart the service or recreate the container. Consult the [Update Center reference](../../docs/update-center.md) before using a custom Compose stack or a different service manager. Keep the Docker socket outside the controller container.

## Roll out in stages

Check for updates and review the release notes and reported capabilities. Upgrade the controller first. Sign in again and wait for Nodes to reconnect. Upgrade a small wave, verify the listeners, order queue and traffic, then continue.

For restricted networks, use a trusted local directory or HTTPS mirror. With fallback disabled and no release index, select a version manually.

## Recover from failure

Review the job and supervisor receipt. If the candidate fails readiness checks, wait for automatic recovery. For manual rollback, check whether a previous build is present or choose a compatible historical release.

Program rollback retains current data. Resolve any compatibility warnings about permissions, metering or pending work in the current version. Restoring a database uses a [separate process](recovery.md).

## Older one-click Docker hosts

As of v2.15.0 the standard one-click Docker panel installs and upgrades the controller, host CLI and dedicated supervisor together. From v2.14.0, select host synchronization in the old Update Center. For missing commands or supervisors on default installations, verify your backup and the release source, then run the following on the Linux host.

```sh
curl -fsSL https://github.com/Loong1996/HopAxis/releases/download/v2.18.1/install.sh | sudo sh -s -- --upgrade-panel
sudo hopaxis status
```

The installer verifies deployment records and updates the command and dedicated supervisor. First-time enrollment on a standard systemd host requires approval to recreate the panel container with its original volumes. The panel upgrade requires administrator authentication. Check shared launchers or custom units separately. Use `sudo hopaxis-cli status` if that name appears.

For subsequent upgrades use Update Center or `sudo hopaxis update controller`. Eligible hosts synchronize automatically after controller readiness. Check all three versions with `sudo hopaxis status`. To refresh the CLI and an enrolled supervisor without upgrading the panel, use `--repair-host`.

## Release indicator and cleanup

Use **中** or **EN** at the bottom of the desktop sidebar. Hover over the version or select it to check for updates. Green means current at the last check, yellow indicates an available update, red marks an important update and gray means unverified. Upgrading requires administrator approval.

Run `sudo hopaxis uninstall` for the interactive menu. Preview the permanent removal of local panel data with `sudo hopaxis uninstall controller --purge --check`. Removing the last role cleans up verified old commands. After all roles are gone, check for remaining files with `sudo hopaxis cleanup --check`. If the CLI is missing, the verified release installer supports `--cleanup --check` without reinstalling the application.

## Backups and migration

Open **Databases and backups** to check storage, size and the last backup. An encrypted primary backup restores business data on the same controller. To move servers, choose **Export site package** and optionally include the local audit archive. The package contains private keys, accounts, two-step verification, nodes, plans, orders, usage, panel settings and managed listeners. Handle external audit stores, host-provided certificates and local node records separately. Package caches are excluded.

1. Pause writes and finish pending tasks. Export with an independent passphrase. Download promptly and store the file, SHA-256, passphrase and controller public key fingerprint separately off the server.
2. Install the same version on the new host. Choose **Import a backup**, select an empty target and verify the file and summary. The browser limit is 2 GiB. Legacy primary snapshots lack local attachments.
3. Stop the old controller and any standby writers. Confirm isolation and import. Sign in with the original credentials and check the certificate, address, port bindings, node heartbeats, invoices and usage. Keep only one writer active.

Routine actions use your signed-in administrator session. Sensitive actions including permissions, credential changes, backups, switching databases and restoring data share a fixed 10-minute verification period from login or reauthentication. Signing out or changing your password or authenticator ends it. See [node recovery](recovery.md) to reclaim nodes separately.

## Removal and retention

`sudo hopaxis uninstall controller` keeps configuration and data by default and stops managed databases. Use `sudo python3 -I /opt/hopaxis/hopaxis-panel.py reinstall` to restore the deployment. Keep `hopaxis-panel-data` even with a separate database. It holds keys, identity and database bindings.

Before permanent removal, run `sudo hopaxis uninstall controller --purge --check`. Verify your backups and then run `sudo hopaxis uninstall controller --purge`. This deletes the panel's own volumes, including previously active managed databases, retained panel directories and optional package caches. External databases and other projects' volumes are preserved.

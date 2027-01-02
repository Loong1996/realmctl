# HopAxis

**English** · [简体中文](README.zh-CN.md) · [Handbook](https://loong1996.github.io/HopAxis/en/) · [Release v2.18.1](https://github.com/Loong1996/HopAxis/releases/tag/v2.18.1) · [Offline guide](https://loong1996.github.io/HopAxis/HopAxis-handbook.zip)

HopAxis manages **TCP and UDP forwarding** across Linux hosts. Define entry ports, fixed IX relays and access rules once in a route template. Choose a destination, preview the path and check that every affected node has applied the change.

<p align="center">
  <img src="docs/images/classic-desktop-en.png" width="73%" alt="Classic desktop view with two entries sharing one Hong Kong IX relay">
  <img src="docs/images/classic-mobile-en.png" width="22%" alt="Classic mobile view with five test routes grouped by template">
</p>

**Installing or moving v2.18.1**　New panels use SQLite by default. The one-click Docker installer can provision MySQL 8.4 or PostgreSQL 17 on dedicated volumes, or connect to an empty external database. Reuse retained data after a reinstall. To move servers, export a site package in **Databases and backups**. Keep its passphrase, SHA-256 and original controller fingerprint separately. Verify the package in [setup](handbook/en/index.md) on the same release and stop the old controller before importing. [Backups and removal](handbook/en/maintenance.md)

Routine administrator actions use the signed-in session. For sensitive operations, a full login or verification lasts 10 minutes in that browser session. Signing out or changing security credentials invalidates it.

**For node-only recovery**, upgrade the controller, sign in as the primary admin, then upgrade Node. Check **Nodes → Recover nodes → View details** for every node. If two-step verification is enabled, export the encrypted node recovery file under **Database and backups** and keep it off the server, separate from the password. Recovery is closed by default. [Recovery guide](handbook/en/recovery.md) · [Release notes](docs/releases/v2.18.1.md)

The first setup wizard offers seven Classic colors and Windows display options. Pair an authenticator with one code. Dedicated TCP listeners and Docker publishing take effect on **Finish setup**.

**v2.18.1 uses Classic by default.** The desktop view shows two entries sharing a relay. The phone view groups the same five local test routes by template. Upgrades preserve published themes and personal colors. On Windows desktops, turn display scaling compensation on or off under Language and appearance.

Switch between English and Chinese at the bottom of the desktop sidebar. Hover over the version or select it to check for updates. Green means current at the last check, yellow indicates an available update, red marks an important update and gray means unverified. The setup wizard defaults to English and Personal use. Personal use includes IX relays and link monitoring. Entry and exit groups, the port pool and dispatch quotas appear in Favorites. Choose Business to manage customers, or expand Customize apps to adjust either preset.

### Upgrade an existing Docker panel

Standard one-click installations now install and update the controller, host command and dedicated supervisor together. On v2.14.0, select host synchronization in Update Center. For older default installations with missing commands or a missing supervisor, check your backup and the release source before running this on the Linux host. First-time enrollment requires approval to recreate the container.

```sh
curl -fsSL https://github.com/Loong1996/HopAxis/releases/download/v2.18.1/install.sh | sudo sh -s -- --upgrade-panel
sudo hopaxis status
```

Use `hopaxis-cli` if the installer reports that name. In **Node channels → Edit listeners**, you can publish a port such as TCP 9801 on demand. Confirm the brief controller restart, restrict allowed sources and review your cloud firewall before switching nodes. [Host commands](handbook/en/maintenance.md) · [Node channels](handbook/en/connect.md)

Run `sudo hopaxis uninstall` to keep data and images for offline reinstallation, purge the installation or clean up leftovers. Preview with `sudo hopaxis uninstall controller --purge --check`. Purging permanently removes local panel data and reclaims unused managed images. Back up first. Removing the last role also cleans up verified old commands including `hopaxis-cli`.

## Install the panel

On a new Linux host with Docker Engine and Compose v2, run this in a trusted root shell. The command executes the [installer](https://github.com/Loong1996/HopAxis/blob/main/scripts/install-panel-docker.sh). For remote nodes, [configure a reachable HTTPS address](https://loong1996.github.io/HopAxis/en/connect.html) before installation.

```bash
curl -fsSL https://raw.githubusercontent.com/Loong1996/HopAxis/main/scripts/install-panel-docker.sh | bash -s -- install --language en-US
```

The panel listens on `127.0.0.1:9800` by default. For a remote server, run this on your computer and keep the tunnel open.

```sh
ssh -N -L 127.0.0.1:9800:127.0.0.1:9800 user@server
```

1. Verify the certificate and read the initial password using the paths printed by the installer. Sign in to the [admin console](https://127.0.0.1:9800/admin) and finish the six-step setup. Keep mTLS as the default or configure a [dedicated node channel](docs/secure-channels.md). [Connection audit](docs/connection-audit.md) is opt-in through the plugin center.
2. In the [admin console](https://127.0.0.1:9800/admin), open **Nodes**, add a node and copy its enrollment command. Run it once on the forwarding host. Keep the command private.
3. [Create your first route](https://loong1996.github.io/HopAxis/en/route.html) and test it with the destination application. To open the customer portal, enable Users and plans under App center → Built-in apps. Customers sign in at [the root URL](https://127.0.0.1:9800/) or `/portal`.

The controller manages configuration. A separate Node forwards traffic, even when it runs on the controller host. Remote nodes need their own path to the controller.

## Next steps

- [Native, Docker and offline installation](https://loong1996.github.io/HopAxis/en/) · [Upgrade and rollback](https://loong1996.github.io/HopAxis/en/maintenance.html) · [Troubleshooting](https://loong1996.github.io/HopAxis/en/diagnose.html)
- [Access rules](https://loong1996.github.io/HopAxis/en/access.html) · [Self-service plans](https://loong1996.github.io/HopAxis/en/plans.html) · [Apps and themes](https://loong1996.github.io/HopAxis/en/extensions.html)
- [Feature settings](https://loong1996.github.io/HopAxis/en/settings.html) · [API and SDKs](sdk/README.md) · [Migration from realmctl](docs/migration.md) · [Third-party licenses](licenses/)

## Build from source

Go 1.26.12 can build the checked-in panel assets directly.

```sh
go build -trimpath -o bin/hopaxis ./cmd/hopaxis
```

After editing the [React frontend](https://github.com/Loong1996/HopAxis/blob/main/frontend/README.md), regenerate and verify its assets before the Go build.

```sh
cd frontend && npm ci --ignore-scripts && npm run build && npm run check
```

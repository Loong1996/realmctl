# Install HopAxis

Run one HTTPS controller to manage routes and accounts. Each forwarding host runs a Node. Both can share a machine with separate data directories.

## Install with Docker

Use a clean host with Bash 4.4 or later, curl, tar, sha256sum, flock, Docker Engine and Compose v2. Run this as root in a trusted session. It executes the project's [installer](../../scripts/install-panel-docker.sh). You can download and review it first.

```bash
curl -fsSL https://raw.githubusercontent.com/Loong1996/HopAxis/main/scripts/install-panel-docker.sh | bash -s -- install --language en-US
```

The default HTTPS listener is local to the host on port 9800. For remote nodes, configure the management network before installation with `--bind` and `--advertise`. See [remote access](connect.md). The standard profile starts with all 13 built-in apps enabled. Add `--profile light` to start with core features only. Completing the wizard applies the apps you selected. The online installer enables release checks. Upgrades require administrator approval. A separate volume for Node packages is enabled by default. Append `--no-node-cache` to disable it.

> For a running controller, see [Upgrades and rollback](maintenance.md). Identify the existing Compose project and persistent volume before reinstalling. Keep only one active controller for each identity.

## Sign in for the first time

1. Note the URL and paths printed by the installer. Verify the CA certificate over a trusted channel. Read the initial password privately on the host.
2. For a remote server, run this on your own computer and keep the session open. Replace `user@server` with your SSH destination.

```sh
ssh -N -L 127.0.0.1:9800:127.0.0.1:9800 user@server
```

3. Sign in at `https://127.0.0.1:9800/admin`. The [setup wizard](../../docs/panel-setup.md) defaults to **English** on a new installation. Select **简体中文** to switch to Simplified Chinese. Change the initial password and review panel and node settings. You can keep SQLite and mTLS. Step 5 defaults to **Personal use**, which includes forwarding, node management, IX relays and monitoring. Entry and exit groups, the port pool and dispatch quotas appear in Favorites. Expand **Customize apps** to adjust the selection.

### Choose an installation and a database

- **Start fresh** with SQLite in the panel volume. With the current Docker supervisor, you can also provision MySQL 8.4 or PostgreSQL 17, each on a dedicated volume. They use local sockets with no published database ports. Allow at least 2 GB of RAM and use Docker with `volume-subpath` support. An empty external database is another option.
- **Reuse local data** after reinstalling a panel with retained volumes. Sign in with your previous administrator credentials. Starting fresh creates a new identity in a separate directory and preserves the existing data.
- **Import a backup** on an empty panel running the same release. Verify the package, stop the original panel and confirm the import. See [backups and migration](maintenance.md).

![Selecting managed MySQL in the installation wizard](../../docs/images/setup-database-en.png)

[View the choice when existing data is found](../../docs/images/setup-reuse-en.png)

Classic offers seven color presets. Windows desktops use the original size by default. Switch to system scaling in the wizard or under **System settings → Language and appearance**. Pair an authenticator with one code or do it later. Review the allowed sources for TCP. Listener changes are applied on **Finish setup**. When publishing Docker ports, wait for the restart and check the active mapping.

After a reinstall you can [import a node recovery file](recovery.md) during panel setup. Open recovery after initialization.

![The welcome screen with Classic selected, seven accent colors and Windows display scaling](../../docs/images/setup-welcome-en.png)

[View the application presets at step 5](../../docs/images/first-setup-en.png)

4. Sign in again at `/admin` and open the node list. Remote Nodes need a reachable management address and matching TLS certificate. The SSH tunnel above only provides access from your computer.

For a customer portal, select **Business** at step 5 or enable the customer app in the app center. Customers can visit `/` or `/portal`. A published homepage takes precedence at `/`. If the customer app is disabled, `/portal` returns 404 and the console remains at `/admin`. Enter just the HTTPS origin when connecting a Node.

## Install offline or from a mirror

Transfer `install-panel-docker.sh`, `SHA256SUMS` and the matching `hopaxis-docker-linux-ARCH.tar.gz` from one release. Verify the script and manifest independently. Set `TRUSTED_SUMS_SHA256` to the digest of the manifest and run the installer from that directory.

```bash
bash ./install-panel-docker.sh install --offline "$PWD" --language en-US \
  --version {{version}} --sha256 "$TRUSTED_SUMS_SHA256"
```

To use an operator-controlled HTTPS mirror, supply `--mirror` with its base URL. Add `--mirror-only` to prevent fallback. See the [mirror guide](../../docs/china-install.md) for the version folder layout.

## Choose a native package

The standard Linux binary runs either role. The [controller-only build](../../docs/lite.md) installs DNS, notification and model connectors on demand. Check the architecture and service manager in the [native installer guide](../../docs/linux.md).

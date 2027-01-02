# Connect your first Node

Each forwarding host runs a Node. Its business address is used by clients and adjacent hops. The controller URL is for registration, configuration and reporting.

In System settings, choose Node connection address to use automatic detection or set a fixed HTTPS origin. Expand the address in the wizard for a one-time override. If an IX cannot reach the panel, an online front node can relay management messages.

## Choose a download source

On a standard online deployment, a new host with GitHub access can run the wizard command directly. It uses the matching controller release, detects the host architecture and verifies the files. Leave the download URL blank and skip the upload.

If only the controller can reach GitHub, open **Node packages → Download from GitHub**, choose the target architecture and installation type, and start the download. Copy a fresh command once the controller has verified the files. Isolated networks can use [a trusted mirror or an offline package](../../docs/node-packages.md).

## Enroll from the console

1. Open node management and choose to add a node. Enter its name, service address and port pool, for example `20000-20999`. Exclude reserved and management ports.
2. Confirm the HTTPS address reachable from this host. Choose a native service or Docker Compose and grant only the maintenance permissions needed.
3. Review and save. Leave **Management channel** on **Automatic** and select **Copy install and join command**. Paste the entire block once in the host's root terminal. You can close the browser after copying.
4. Claim within ten minutes. The claiming host then has 45 minutes to finish. Treat the command as a temporary password. Revoke it immediately if exposed and check which host claimed it. If clipboard access fails, use **Show command** to copy the same one manually.

### Use Caddy

An ordinary HTTPS reverse proxy can serve the site, cached downloads and node management on the same port. Allow WebSocket upgrades at `/api/v2/node/channel`. Use **Automatic** or **HTTPS reverse proxy**. Caddy manages the public certificate. The node verifies the controller again inside the WebSocket and uses its own client certificate.

For a pending native v2.6.3 service that reported a controller key mismatch, upgrade the controller first and select matching node files. Use **Copy recovery command** on the original node record. Paste it on the original host. Keep the existing identity and data. See the [Caddy example and recovery procedure](../../docs/caddy-join.md).

### Manual setup over direct mutual TLS

Choose step-by-step setup to compare the complete controller fingerprint with trusted startup logs. Only issue the token when prompted. Paste it into the hidden prompt within ten minutes.

After creating the node record you can also run this command in an interactive Linux root terminal. Use `docker` instead of `native` for a host with Docker Engine and Compose v2. Review the [script](../../scripts/install-node.sh) before running it. It prompts for the panel URL, node ID and full controller fingerprint.

```sh
curl -fsSL https://raw.githubusercontent.com/Loong1996/HopAxis/main/scripts/install-node.sh | sh -s -- native
```

## Verify the connection

On v2.18.1, native Linux and Docker nodes accept on-demand management by default. Clear any permissions you do not need in the installation wizard. Installing a node does not enable BBR or create forwarding rules. Shutdown and plaintext FXP require separate approval.

Primary administrators can open **Node permissions** in node details. Yellow indicates a dependency to check. Gray indicates a local opt-out. Set unwanted options to `0` before upgrading an existing node. See the [permission list](../../docs/node-permissions.md).

Check the authenticated heartbeat, version, node identity and advertised drivers. You will test the data path separately in the next chapter.

Keep existing keys and data during a temporary outage. For a replacement machine, use the [replacement workflow](../../docs/onboarding.md) and verify the new heartbeat before retiring the original.

## Choose a management transport

The default mTLS connection uses the HTTPS port. For a management network that permits dedicated TCP, open Node channels and enable the listener. The suggested port is one above the local panel port. The initial bind address covers all IPv4 interfaces. Review allowed sources. One-click Docker panels can publish the port on demand. An IX node can also use an approved [management relay](../../docs/management-relay.md). See [node channels](../../docs/secure-channels.md).

### Switch from mTLS to dedicated TCP

1. Under **Edit listeners**, enable TCP. For example, listen on `0.0.0.0:9801` and allow the node's actual egress IP. Select **Publish port on the Docker host**. Older hosts may need a [supervisor upgrade](maintenance.md).
2. A mapping change requires approval for a short interruption. The supervisor backs up the controller and recreates its container with the same data volume. Check the published port and the cloud firewall.
3. Choose **Set address** next to the node. Replace the example hostname in `tcp://manager.example.org:9801`. The node verifies the controller before switching. If the connection times out or is refused, check the mapping, firewall and allowed sources. The node retains the original connection and retries.
4. Restore the original node paths and check their heartbeats before closing the listener. Closing it removes its managed mapping.

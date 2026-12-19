// Inside a new, disposable Docker container only. Stdio is controlled by
// three_nodes.py. No port is published, no host state or credentials mounted.
import { spawn, execFileSync } from "node:child_process";
import fs from "node:fs";
import net from "node:net";
import { createInterface } from "node:readline";
import { setTimeout as delay } from "node:timers/promises";
import { once } from "node:events";
import { randomUUID } from "node:crypto";

if (!fs.existsSync("/.dockerenv") || process.env.RCTL_ISOLATED_DEMO !== "yes" || fs.existsSync("/tmp/ctl")) {
  throw Error("Use three_nodes.py in a new container.");
}
let daemon = spawn("/lab/realmctl", ["--data", "/tmp/ctl", "serve"], { stdio: "ignore" });
const echo = net.createServer((sock) => sock.on("error", () => {}).pipe(sock));
echo.listen(18444, "127.0.0.1");
await once(echo, "listening");
let owner, appID, appKey, sshd;
function check(v, msg) {
  if (!v) throw Error(msg);
}
async function waitFor(fn, msg) {
  for (let i = 0; i < 80; i++) {
    if (await fn()) return;
    await delay(100);
  }
  throw Error(msg);
}
async function api(path, data, method = data ? "POST" : "GET", headers = {}) {
  const res = await fetch("http://127.0.0.1:8687/api" + path, {
    method,
    redirect: "error",
    signal: AbortSignal.timeout(14000),
    headers: { Authorization: "Bearer " + owner, "Content-Type": "application/json", ...headers },
    body: data ? JSON.stringify(data) : undefined,
  });
  check(res.status === 200, "native " + method + " " + path.split("/")[1] + " HTTP " + res.status);
  return res.json();
}
function tcp(port, packet = false) {
  return new Promise((resolve) => {
    const socket = net.connect(port, "127.0.0.1");
    const text = randomUUID();
    let result = "";
    function finish(ok) {
      socket.destroy();
      resolve(ok);
    }
    socket.setTimeout(1300, () => finish(false));
    socket.on("connect", () => (packet ? socket.write(text) : finish(true)));
    socket.on("data", (buf) => {
      result += buf;
      if (result.length >= text.length) finish(result === text);
    });
    socket.on("close", () => finish(false));
    socket.on("error", () => finish(false));
  });
}

async function call(req) {
  if (req.op === "init") {
    await waitFor(async () => fs.existsSync("/tmp/ctl/state.json") && (await tcp(8687)), "daemon startup");
    check(!(await tcp(8686)), "panel must remain closed");
    owner = JSON.parse(fs.readFileSync("/tmp/ctl/state.json", "utf8")).settings.token;
    await api("/settings", { firewall: "off", realm_bin: "/lab/realm", monitor: true }, "PUT");
    await api("/peers/listen", { listen: req.ssh ? "127.0.0.1:8688" : "0.0.0.0:8688" }, "PUT");
    const ids = [];
    for (const listen_port of [18443, 18445]) {
      const row = await api("/rules", {
        name: "入口 " + listen_port,
        listen_addr: "127.0.0.1",
        listen_port,
        remote_host: "127.0.0.1",
        remote_port: 18444,
        enabled: false,
        tcp: true,
        udp: false,
        remark: "hidden-test-marker",
      });
      ids.push(row.id);
    }
    return { rules: ids };
  }
  switch (req.op) {
    case "ssh-key": {
      const base = req.host ? "/tmp/host" : "/home/node/.ssh/id_ed25519";
      execFileSync("ssh-keygen", ["-q", "-t", "ed25519", "-N", "", "-f", base], { stdio: "ignore" });
      return fs.readFileSync(base + ".pub", "utf8").trim();
    }
    case "ssh-start": {
      const dir = "/home/node/.ssh";
      const keys =
        req.pubs.map((pub) => 'restrict,port-forwarding,permitopen="127.0.0.1:8688" ' + pub).join("\n") +
        "\n";
      fs.writeFileSync(dir + "/authorized_keys", keys, { mode: 0o600 });
      fs.writeFileSync(
        "/tmp/sshd.conf",
        [
          "HostKey /tmp/host",
          "PidFile /tmp/sshd.pid",
          "Port 2222",
          "UsePAM no",
          "AllowUsers node",
          "PermitRootLogin no",
          "PasswordAuthentication no",
          "KbdInteractiveAuthentication no",
          "PubkeyAuthentication yes",
          "AuthenticationMethods publickey",
          "AllowTcpForwarding local",
          "PermitOpen 127.0.0.1:8688",
          "PermitTTY no",
          "X11Forwarding no",
          "AllowAgentForwarding no",
          "MaxSessions 0",
          "LogLevel ERROR",
          "",
        ].join("\n"),
      );
      sshd = spawn("/usr/sbin/sshd", ["-D", "-e", "-f", "/tmp/sshd.conf"], {
        stdio: ["ignore", "ignore", "inherit"],
      });
      await waitFor(() => fs.existsSync("/tmp/sshd.pid"), "sshd startup");
      return true;
    }
    case "ssh-allow": {
      check(/^realmctl-it-[a-f0-9]+-b$/.test(req.name), "Docker fixture name");
      fs.writeFileSync("/home/node/.ssh/known_hosts", "[" + req.name + "]:2222 " + req.pub + "\n", {
        mode: 0o600,
      });
      execFileSync("/lab/realmctl", ["--data", "/tmp/ctl", "ssh", "allow", "node@" + req.name + ":2222"], {
        stdio: "ignore",
      });
      return true;
    }
    case "check-direct": {
      const d = await api("/peers");
      const r = await fetch("http://127.0.0.1:8687/api/peers/servers/" + req.id + "/snapshot", {
        headers: { Authorization: "Bearer " + owner },
      });
      const body = await r.json();
      return {
        status: r.status,
        role: body.role,
        kind: d.servers.map((s) => (s.reverse ? "reverse" : s.ssh ? "ssh" : "direct")),
      };
    }
    case "listen": {
      await api("/peers/listen", { listen: req.on ? "0.0.0.0:8688" : "" }, "PUT");
      return await tcp(8688);
    }
    case "receive":
      return (await api("/peers/receive", { address: req.name + ":8688" })).code;
    case "reverse":
      return (await api("/peers/reverse", { role: "manage", name: "B", code: req.code })).controllers.length;
    case "invite":
      return (await api("/peers/invites", { role: "manage", address: req.name + ":8688" })).code;
    case "connect":
      return (await api("/peers/servers", { code: req.code, name: req.name, ssh: req.ssh || "" })).id;
    case "links": {
      const d = await api("/peers");
      return { controls: d.servers.map((s) => s.id), controllers: d.controllers.map((c) => c.id) };
    }
    case "echo": {
      if (req.expect === false) {
        await delay(150);
        return (await tcp(18443)) || (await tcp(18443, true));
      }
      await waitFor(() => tcp(18443, true), "TCP data-plane readiness");
      return true;
    }
    case "runtime":
      await api("/settings", { realm_bin: req.good ? "/lab/realm" : "/tmp/unavailable-realm" }, "PUT");
      return true;
    case "running":
      return (await api("/snapshot")).realm_running;
    case "role":
      await api(
        "/peers/controllers/" + req.id,
        req.role ? { role: req.role } : undefined,
        req.role ? "PUT" : "DELETE",
      );
      return true;
    case "quota": {
      const path = "/peers/servers/" + req.id + "/traffic";
      const { metering, policy, revision } = await api(path);
      policy.quotas = [{ scope: "server", side: "host", direction: "both", bytes: 1073741824,
        reset_day: 15, warn_percent: 80, action: "warn" }];
      const saved = await api(path, { metering, policy, revision }, "PUT");
      return saved.live.quotas?.[0]?.reset_day;
    }
    case "other-writer": {
      const base = "/peers/servers/" + req.id;
      const cfg = await api(base + "/snapshot");
      const result = await api(
        base + "/changes",
        { ids: [req.rule], action: req.enabled ? "enable" : "disable", preview: false },
        "POST",
        { "If-Match": '"' + cfg.revision + '"' },
      );
      return { applied: result.applied, changed: result.changes?.length };
    }
    case "check-history": {
      const data = await api("/history");
      return data.history.some((r) => JSON.stringify(r).includes("lab-operator"));
    }
    case "issue": {
      const scopes = [
        "servers:read",
        "rules:read",
        "rules:toggle",
        "events:read",
        "metrics:read",
        "alerts:read",
      ];
      const grants = [
        { server_id: "local", scopes, write_ids: [req.local] },
        { server_id: req.server, scopes, write_ids: [req.rule] },
      ];
      fs.writeFileSync("/tmp/grants.json", JSON.stringify(grants), { mode: 0o600 });
      const issued = JSON.parse(
        execFileSync("/lab/realmctl", [
          "--data",
          "/tmp/ctl",
          "--json",
          "app",
          "grant",
          "lab-operator",
          "--grants",
          "/tmp/grants.json",
          "--key-out",
          "/tmp/app.key",
        ]),
      );
      appID = issued.id;
      check((fs.statSync("/tmp/app.key").mode & 0o777) === 0o600, "credential permissions");
      appKey = fs.readFileSync("/tmp/app.key", "utf8").trim();
      check(/^rci_[a-zA-Z0-9_-]{43}$/.test(appKey) && !issued.key, "application key");
      return true;
    }
    case "restart": {
      const closed = once(daemon, "close");
      daemon.kill();
      await closed;
      daemon = spawn("/lab/realmctl", ["--data", "/tmp/ctl", "serve"], { stdio: "ignore" });
      await waitFor(() => tcp(8687), "restart");
      return true;
    }
    case "panel":
      return tcp(8686);
    case "verify-internal": {
      const res = await fetch("http://127.0.0.1:8687/api/session", {
        headers: { Authorization: "Bearer " + appKey },
      });
      return res.status;
    }
    case "app": {
      const ctrl = new AbortController();
      const headers = { Authorization: "Bearer " + (req.bad ? "invalid" : appKey) };
      if (req.body) headers["Content-Type"] = "application/json";
      if (req.tag) headers["If-Match"] = req.tag;
      if (req.key) headers["Idempotency-Key"] = req.key;
      const res = await fetch("http://127.0.0.1:8687/api/v1" + req.path, {
        method: req.body ? "PATCH" : "GET",
        headers,
        redirect: "error",
        body: req.body ? JSON.stringify(req.body) : undefined,
        signal: AbortSignal.any([ctrl.signal, AbortSignal.timeout(16000)]),
      });
      const mime = res.headers.get("Content-Type").split(";")[0];
      let raw;
      if (mime === "text/event-stream") {
        const reader = res.body.pipeThrough(new TextDecoderStream()).getReader();
        let partial = "";
        while (!partial.includes("\n\n")) {
          const { value, done } = await reader.read();
          if (done) break;
          partial += value;
        }
        if (req.rotate) {
          await api("/apps/" + appID + "/rotate", {});
          const following = await reader.read();
          check(following.done, "SSE continued after revocation");
        }
        ctrl.abort();
        check(partial.startsWith("event: snapshot\ndata: "), "snapshot frame");
        raw = partial.split("\n")[1].slice(6);
      } else raw = await res.text();
      for (const v of [
        owner,
        appKey,
        "hidden-test-marker",
        "127.0.0.1",
        "remote_host",
        "lab-operator",
        "firewall_error",
        '"session"',
        '"address"',
        '"controllers"',
        '"target"',
        '"allows"',
      ]) {
        check(!raw.includes(v), "forbidden field in app output");
      }
      return {
        body: JSON.parse(raw),
        tag: res.headers.get("ETag"),
        status: res.status,
        mime,
        rid: res.headers.get("X-Request-ID"),
        cache: res.headers.get("Cache-Control"),
        location: res.headers.get("Location"),
        challenge: res.headers.get("WWW-Authenticate"),
      };
    }
    default:
      throw Error("unsupported test");
  }
}

for await (const line of createInterface({ input: process.stdin })) {
  try {
    console.log(JSON.stringify({ ok: await call(JSON.parse(line)) }));
  } catch (e) {
    console.log(JSON.stringify({ error: String(e.message).slice(0, 130) }));
  }
}
sshd?.kill();
daemon.kill();
echo.close();

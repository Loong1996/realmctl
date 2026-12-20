import { address } from "./ports.js";

// The saved listener is the authority. Choosing a tab never changes it.
export function accessMode(config) {
  if (config.disabled) return "local";
  if (!config.listen || config.tls_mode || config.cert || config.key) return "direct";
  return "proxy";
}

export function splitListen(listen) {
  const i = listen.lastIndexOf(":");
  return { ip: listen.slice(0, i).replace(/^\[|\]$/g, ""), port: listen.slice(i + 1) };
}

// The reverse proxy talks HTTP to the loopback listener. Do not offer
// a copyable upstream for a non-loopback IP, even before the server checks it.
export function isLoopback(ip) {
  const raw = ip.trim().replace(/^\[(.+)\]$/, "$1");
  if (!/^[\da-f:.]+$/i.test(raw)) return false;
  try {
    const host = new URL("http://" + address(raw, 80)).hostname;
    return (host === raw && /^127(?:\.\d+){3}$/.test(host)) || host === "[::1]" || /^\[::ffff:7f[\da-f]{2}:/.test(host);
  } catch {
    return false;
  }
}

// Also accept the exact /api/v1 URL copied by this panel. No credentials,
// arbitrary paths, queries or implicit upgrades from http to https.
export function publicAddress(raw) {
  const value = raw.trim();
  const https = /^https:\/\//i.test(value);
  const text = value.replace(/^https:\/\//i, "").replace(/\/(?:api\/v1\/?)?$/, "");
  const invalid = new Error("请填写域名、IP 或 HTTPS 地址，不含账号、路径或查询参数。");
  const parts = /^(\[[0-9a-f:.]+\]|[a-z0-9.-]+)(?::(\d+))?$/i.exec(text);
  if (!parts && (https || !/^[0-9a-f:.]+$/i.test(text) || !text.includes(":"))) throw invalid;
  const host = parts ? parts[1] : "[" + text + "]";
  const port = parts?.[2] || (https ? "443" : "");
  if (port && (+port < 1 || +port > 65535)) throw new Error("对外端口应在 1 到 65535 之间。");
  let parsed;
  try {
    parsed = new URL("https://" + host);
  } catch {
    throw invalid;
  }
  if (
    !host.startsWith("[") &&
    (parsed.hostname !== host.toLowerCase() ||
      !host
        .replace(/\.$/, "")
        .split(".")
        .every((label) => /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/i.test(label)))
  )
    throw invalid;
  if (["0.0.0.0", "[::]"].includes(parsed.hostname)) throw new Error("请填写应用实际访问的域名或 IP。");
  return { host: host.replace(/^\[|\]$/g, ""), port: port && String(+port) };
}

export function accessDefaults(config) {
  let host = "",
    port = "";
  if (config.origin) {
    try {
      ({ host, port } = publicAddress(config.origin));
    } catch {
      // Keep a broken saved origin visible for repair.
      host = config.origin;
    }
  }
  const bind = config.listen && splitListen(config.listen);
  const saved = accessMode({ ...config, disabled: false });
  const direct = saved === "direct" && bind;
  const proxy = saved === "proxy" && bind;
  return {
    host,
    direct: {
      ip: direct ? bind.ip : "0.0.0.0",
      port: direct && port ? port : "9443",
      // An empty override follows edits to the external port.
      listenPort: direct && bind.port !== port ? bind.port : "",
    },
    proxy: {
      ip: proxy ? bind.ip : "127.0.0.1",
      port: proxy && port ? port : "443",
      listenPort: proxy ? bind.port : "9443",
    },
  };
}

export function accessEndpoints({ host, port, ip, listenPort }, savedOrigin) {
  const parsed = publicAddress(host);
  port = parsed.port || port;
  if (!/^\d+$/.test(port) || +port < 1 || +port > 65535) throw new Error("对外端口应在 1 到 65535 之间。");
  const authority = address(parsed.host, Number(port));
  let origin = "https://" + authority.replace(/:443$/, "");
  // Preserve a previously explicit :443, casing and trailing slash. A change
  // of the issuer affects OAuth even when the network endpoints are identical.
  if (savedOrigin) {
    const saved = savedOrigin.replace(/\/$/, "");
    if (saved === origin || saved === "https://" + authority) origin = savedOrigin;
  }
  return { origin, listen: address(ip.trim(), listenPort || port) };
}

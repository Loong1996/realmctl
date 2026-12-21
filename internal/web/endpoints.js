import { request } from "./api.js";
import { protocolName } from "./ports.js";
import { call, check, field, hint, pick, markedLocal } from "./shared.js";
import { button, h } from "./ui.js";

// No directory lookup should open SSH sessions to the entire fleet. Only the
// chosen node is asked for its current rule endpoints and permissions.
export async function machines(ctx, signal) {
  if (ctx.global) return ctx.data.servers || [];
  const current = { id: ctx.server || "local", name: ctx.label };
  if (ctx.user.legacy) return [current];
  try {
    const dir = await request("/api/peers", "GET", undefined, signal);
    const list = ctx.local ? [{ id: "local", name: dir.local_name || "本机" }] : [];
    for (const { id, name, role, group, ssh } of dir.servers) list.push({ id, name, role, group, ssh });
    return list;
  } catch {
    // The open page already verified this node. Do not substitute any other.
    return [current];
  }
}

export function machineName(machine, list) {
  if (machine.id === "local") return markedLocal(machine.name === machine.hostname ? "" : machine.name);
  const suffix =
    machine.name === "本机" || list.some((n) => n.name === machine.name && n.id !== machine.id)
      ? machine.id.slice(0, 8)
      : "";
  return [machine.name, machine.group, suffix].filter(Boolean).join(" · ");
}

export async function profiles(ctx, signal) {
  if (!ctx.admin || ctx.user.legacy) return [];
  try {
    return (await request("/api/work/profiles", "GET", undefined, signal)).items || [];
  } catch {
    // Plain forwarding must also work with older cores or without workflows.
    return [];
  }
}

// These are suggestions only. The operator can still enter a different host.
// Never substitute a wildcard bind, loopback management socket or SSH port.
export function usable(host) {
  return (
    host &&
    !/^(?:0\.0\.0\.0|127\..*|::|::1|::ffff:127\..*|localhost\.?|.*\.localhost\.?)$/i.test(
      host.replace(/^\[|\]$/g, ""),
    )
  );
}

function businessAddresses(profile, entry, targets) {
  const rows = (profile?.addresses || []).filter((a) => a.kind !== "client" && usable(a.host));
  const seen = new Set(rows.map((a) => a.host));
  const add = (host) => {
    if (usable(host) && !profile?.addresses?.some((a) => a.host === host) && !seen.has(host)) {
      rows.push({ host, kind: "entry" });
      seen.add(host);
    }
  };
  add(entry);
  if (!entry && !rows.length) for (const target of targets || []) add(target.entry_host);
  return rows.sort((a, b) => Number(b.host === entry) - Number(a.host === entry));
}

export function mappedPort(endpoint, port) {
  return endpoint?.mappings?.find((m) => m.listen_port === port)?.client_port || port;
}

export function fill(control, value) {
  control.value = value;
  control.dispatchEvent(new Event("input", { bubbles: true }));
}

export function pasteEndpoint(host, number, user) {
  function split(raw, focus) {
    if (!raw) return;
    const login = user && /^([A-Za-z0-9_.-]+)@(.+)$/.exec(raw);
    if (login) raw = login[2];
    const pair = /^(\[[\da-f:.]+\]|[^:@\s/]+):(\d+)$/i.exec(raw);
    if (!pair && !(login && /^(?:\[[\da-f:.]+\]|[^:@\s/]+)$/i.test(raw))) return;
    if (login) fill(user, login[1]);
    fill(host, (pair?.[1] || raw).replace(/^\[|\]$/g, ""));
    if (pair) fill(number, pair[2]);
    if (focus) number.focus();
    return true;
  }
  host.addEventListener("paste", (event) => {
    if (host.selectionEnd - host.selectionStart !== host.value.length) return;
    if (split(event.clipboardData?.getData("text").trim(), true)) event.preventDefault();
  });
  host.addEventListener("change", () => split(host.value.trim(), false));
}

// SSH host reuse is an explicit, owner-only shortcut. The operator must still
// review the business address. No profile, key or password is persisted here.
export function sshHostShortcut(ctx, server, host, signal) {
  if (!ctx.owner || !(server?.ssh || server?.via === "SSH")) return null;
  const message = hint();
  const action = button(
    "带入 SSH 主机地址",
    "terminal",
    async () => {
      action.disabled = true;
      const previous = host.value;
      try {
        const alias =
          server.ssh ||
          (await request("/api/peers", "GET", undefined, signal)).servers.find((n) => n.id === server.id)?.ssh;
        if (!alias || signal.aborted || !action.isConnected || previous !== host.value) return;
        const inventory = await request("/api/ssh", "GET", undefined, signal);
        if (signal.aborted || !action.isConnected || previous !== host.value) return;
        const saved = Object.hasOwn(inventory.profiles || {}, alias) && inventory.profiles[alias];
        if (!usable(saved?.host)) throw new Error("这条 SSH 记录没有可用的主机地址，请手动输入业务域名或 IP。");
        fill(host, saved.host);
        message.textContent = "已带入主机地址，请核对业务网络是否可达。SSH 端口不会用于转发。";
      } catch (e) {
        if (!signal.aborted) message.textContent = e.message;
      } finally {
        action.disabled = false;
      }
    },
    "link",
  );
  return h("div", { class: "host-shortcut" }, action, message);
}

export function nextHopPicker({ ctx, signal, directory, host, port, protocol, refresh, importPorts }) {
  const machine = pick("下一跳服务器", [], "");
  const endpoint = pick("业务地址", [], "");
  const service = pick("已有服务", [], "");
  const more = h("div", { class: "endpoint-suggestions" });
  const state = h("div", { class: "endpoint-status", role: "status" });
  const el = h("div", { class: "endpoint-picker", hidden: true }, field("下一跳服务器", machine), more, state);
  let list = [],
    source = "",
    targets = [],
    lastHost = "",
    autoPort = "",
    changing = false,
    generation = 0;
  let catalog;
  const setHost = (value) => {
    changing = true;
    lastHost = value;
    fill(host, value);
    changing = false;
  };
  const setPort = (value) => {
    if (!port) return;
    changing = true;
    autoPort = String(value);
    fill(port, autoPort);
    changing = false;
  };
  function clear() {
    ++generation;
    more.replaceChildren();
    state.replaceChildren();
    if (lastHost && host.value === lastHost) setHost("");
    if (autoPort && port?.value === autoPort) setPort("");
    lastHost = autoPort = "";
    refresh?.();
  }
  host.addEventListener("input", () => {
    if (changing || !machine.value) return;
    lastHost = "";
    machine.value = "";
    clear();
  });
  port?.addEventListener("input", () => {
    if (changing) return;
    autoPort = "";
    service.value = "";
    refresh?.();
  });
  function rebuild() {
    const selected = machine.value;
    const nodes = list.filter((n) => n.id !== source);
    machine.replaceChildren(h("option", { value: "" }, "手动填写 IP 或域名"));
    if (nodes.length)
      machine.append(
        h(
          "optgroup",
          { label: "已管理服务器" },
          nodes.map((n) =>
            h(
              "option",
              { value: n.id, disabled: n.online === false },
              machineName(n, list) + (n.online === false ? "（离线）" : ""),
            ),
          ),
        ),
      );
    if (targets.length)
      machine.append(
        h(
          "optgroup",
          { label: "已有目标" },
          targets.map((t) => h("option", { value: "host:" + t.host }, t.name ? t.name + " · " + t.host : t.host)),
        ),
      );
    if (selected && [...machine.options].some((o) => o.value === selected && !o.disabled)) machine.value = selected;
    else if (selected) clear();
    el.hidden = machine.options.length < 2;
  }
  directory.then((rows) => {
    if (signal.aborted) return;
    list = rows;
    rebuild();
  });
  machine.onchange = async () => {
    clear();
    const id = machine.value;
    if (!id) return;
    if (id.startsWith("host:")) {
      setHost(id.slice(5));
      return;
    }
    const node = list.find((n) => n.id === id);
    if (!node) return;
    const serial = generation;
    setHost("");
    state.replaceChildren(hint("正在读取业务地址和端口…"));
    try {
      catalog ??= profiles(ctx, signal);
      const [data, rows] = await Promise.all([
        call(id, "/api/rules", "GET", undefined, undefined, signal),
        catalog,
      ]);
      if (signal.aborted || serial !== generation) return;
      const profile = rows.find((n) => n.server_id === id)?.profile;
      const endpoints = businessAddresses(profile, data.entry_host, data.targets);
      if (!endpoints.length) {
        state.replaceChildren(
          hint("未登记可供中转的地址。请填写这台机器的业务 IP 或域名，或在服务器管理里设置对外地址。"),
        );
        const shortcut = sshHostShortcut(ctx, node, host, signal);
        if (shortcut) state.append(shortcut);
        return;
      }
      const kinds = { public: "公网", private: "内网", entry: "对外地址" };
      endpoint.replaceChildren(
        ...endpoints.map((a) => {
          const duplicate = endpoints.some((b) => b !== a && b.host === a.host);
          return h(
            "option",
            { value: duplicate ? a.host + "/" + a.id : a.host },
            a.host + " · " + kinds[a.kind] + (duplicate ? " · " + a.id : ""),
          );
        }),
      );
      const rules = (data.rules || []).filter(
        (r) => r.enabled && (usable(r.listen_addr) || ["0.0.0.0", "::"].includes(r.listen_addr)),
      );
      const draw = () => {
        const selected = endpoints[endpoint.selectedIndex];
        const from = service.value;
        setHost(selected.host);
        state.replaceChildren();
        more.replaceChildren();
        if (endpoints.length > 1) more.append(field("业务地址", endpoint));
        if (!rules.length) return;
        if (importPorts) {
          const lines = rules.map((rule) => {
            const number = mappedPort(selected, rule.listen_port);
            const name = rule.name + " · " + number + " · " + protocolName(rule);
            return { rule, number, box: check(name, rule.id) };
          });
          const options = h(
            "details",
            { class: "endpoint-import port-import" },
            h("summary", {}, "选择已有服务 · " + lines.length + " 个"),
            h(
              "div",
              { class: "import-services" },
              lines.map((v) => v.box),
            ),
          );
          const apply = button(
            "加入端口表",
            "plus",
            () => {
              const selected = lines.filter((v) => v.box.firstChild.checked);
              if (!selected.length) return;
              importPorts(selected);
              for (const line of selected) line.box.firstChild.checked = false;
              options.open = false;
              apply.disabled = true;
            },
            "secondary",
          );
          apply.disabled = true;
          options.onchange = () => (apply.disabled = !lines.some((v) => v.box.firstChild.checked));
          options.append(apply);
          more.append(options);
          return;
        }
        if (!port) return;
        service.replaceChildren(
          h("option", { value: "" }, "手动指定端口"),
          ...rules.map((r) => {
            const mapped = mappedPort(selected, r.listen_port);
            const label = r.listen_port === mapped ? mapped : mapped + "（映射自 " + r.listen_port + "）";
            return h("option", { value: r.id }, [r.name, label, protocolName(r)].join(" · "));
          }),
        );
        more.append(field("已有服务", service));
        service.onchange = () => {
          const rule = rules.find((r) => r.id === service.value);
          if (rule) {
            setPort(mappedPort(selected, rule.listen_port));
            protocol?.(rule);
          } else if (autoPort) setPort("");
          refresh?.();
        };
        if (from && rules.some((r) => r.id === from)) {
          service.value = from;
          service.onchange();
        }
      };
      service.replaceChildren();
      endpoint.onchange = draw;
      draw();
    } catch (e) {
      if (!signal.aborted && serial === generation) {
        state.replaceChildren(hint(e.message + " 可切回手动填写。"));
      }
    }
  };
  return {
    el,
    update(id, data) {
      source = id;
      targets = data?.targets || [];
      rebuild();
    },
  };
}

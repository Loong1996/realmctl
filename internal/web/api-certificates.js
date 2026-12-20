import { request } from "./api.js";
import { badge, field, hint, line, pick } from "./shared.js";
import { button, confirmAction, copyText, h, toast } from "./ui.js";
import { icon } from "./icons.js";

// Keep the file editor as the only choice when the core predates managed
// certificates. Sending an unknown TLS mode to an older core is never safe.
export function certificateEditor(api, files, paths, changed) {
  const { config, managed_tls } = api;
  const mode = pick(
    "API 证书方式",
    [
      ["auto", "自动生成（本地 CA）"],
      ["acme", "Let’s Encrypt（公开信任）"],
      ["files", "自定义证书"],
    ],
    config.tls_mode || (config.cert || config.key || !managed_tls ? "files" : "auto"),
  );
  const agree = h("input", { type: "checkbox", checked: !!config.accept_terms });
  const terms = h(
    "div",
    { class: "certificate-terms" },
    hint("域名或公网 IP 需指向本机。申请和续期时将临时监听 TCP 80，公网必须可达。签发的地址会公开记录。"),
    h(
      "div",
      {},
      h("label", { class: "check" }, agree, "我已阅读并同意"),
      h(
        "a",
        {
          href: "https://letsencrypt.org/repository/",
          target: "_blank",
          rel: "noopener noreferrer",
        },
        "Let’s Encrypt 订户协议",
      ),
    ),
  );
  const editor = h(
    "fieldset",
    { class: "work-form certificate-editor" },
    managed_tls && field("HTTPS 证书", mode),
    terms,
    paths,
  );
  function sync() {
    paths.hidden = paths.disabled = mode.value !== "files";
    terms.hidden = agree.disabled = mode.value !== "acme";
  }
  mode.onchange = () => {
    sync();
    changed();
  };
  sync();
  return {
    el: editor,
    note() {
      return {
        auto: "管理机自动签发和续期。首次接入时，请让调用方信任这里下载的 CA 证书。",
        acme: "申请成功后自动切换并续期。验证失败会保留原入口。",
        files: "填写管理机上的证书和私钥路径。请只放行可信来源。",
      }[mode.value];
    },
    value() {
      if (mode.value === "files") return files.get();
      if (mode.value === "auto") return { tls_mode: "auto" };
      if (!agree.checked) throw new Error("请先阅读并同意 Let’s Encrypt 订户协议。");
      return { tls_mode: "acme", accept_terms: true };
    },
  };
}

function download(label, file, pem) {
  return button(
    label,
    "download",
    () => {
      const url = URL.createObjectURL(new Blob([pem], { type: "application/x-pem-file" }));
      const link = h("a", { href: url, download: file, hidden: true });
      document.body.append(link);
      link.click();
      link.remove();
      setTimeout(() => URL.revokeObjectURL(url), 30000);
    },
    "secondary",
  );
}

const date = (value) => new Date(value).toLocaleDateString("zh-CN", { year: "numeric", month: "long", day: "numeric" });
function fingerprint(title, value) {
  const copy = button("复制", "copy", () => copyText(value, copy), "link");
  copy.setAttribute("aria-label", "复制" + title + "指纹");
  return h("div", { class: "certificate-fingerprint" }, line(hint(title + " · SHA-256"), copy), h("code", {}, value));
}

// Public data only. Keep the stable CA clearly separate from the rotating
// leaf and label it as the currently served certificate, not the draft.
export function certificateDetails({ tls, renewing }) {
  if (!tls) return null;
  const local = !!tls.ca_pem;
  const name = local ? "本地 CA" : tls.mode === "acme" ? "Let’s Encrypt" : "自定义证书";
  const downloadLeaf = download("下载服务证书", "realmctl-api.pem", tls.certificate_pem);
  return h(
    "section",
    { class: "service-block group certificate-active" },
    line(
      h(
        "div",
        {},
        h("strong", {}, icon("shield", 18), "当前证书 · " + name),
        hint(tls.host, " · ", date(tls.expires_at), " 到期"),
      ),
      local ? download("下载 CA 证书", "realmctl-api-ca.pem", tls.ca_pem) : downloadLeaf,
    ),
    h(
      "details",
      { class: "service-more" },
      h(
        "summary",
        {},
        icon("next", 16),
        "证书详情与指纹",
        h("small", {}, renewing ? "正在续期" : tls.renew_at ? "自动续期" : "手动更新"),
      ),
      tls.renew_at && hint("预计 ", date(tls.renew_at), " 开始续期。"),
      local && hint("只让对应客户端信任此 CA。CA 有效至 ", date(tls.ca_expires_at), "，续签服务证书无需重复导入。"),
      local && fingerprint("CA 证书", tls.ca_fingerprint),
      fingerprint("服务证书", tls.fingerprint),
      local && line(downloadLeaf),
    ),
  );
}

export function pendingCertificate(work, host, api, update) {
  const { signal, run, actions } = work;
  const box = h(
    "section",
    { class: "service-block group certificate-active" },
    line(h("strong", {}, icon("clock", 18), "正在申请可信证书"), badge("unknown", "Let’s Encrypt")),
    h("bdi", {}, api.pending.origin),
    hint(
      api.active ? "申请成功后才会切换，当前入口继续服务。" : "验证通过后自动启用 HTTPS。",
      "关闭窗口不会中断申请。",
    ),
  );
  host.append(box);
  let timer;
  const current = () => !signal.aborted && box.isConnected;
  const poll = async () => {
    if (!current()) return;
    try {
      const info = await request("/api/services/api", "GET", undefined, signal);
      if (!current()) return;
      if (work.dlg.getAttribute("aria-busy") !== "true") work.error.textContent = "";
      if (work.dlg.getAttribute("aria-busy") !== "true" && info.revision !== api.revision) {
        update(info);
        return;
      }
    } catch {
      if (!current()) return;
      work.error.textContent = "暂时无法读取申请状态，将自动重试。";
    }
    timer = setTimeout(poll, 2000);
  };
  timer = setTimeout(poll, 1500);
  signal.addEventListener("abort", () => clearTimeout(timer), { once: true });
  const cancel = button(
    "取消申请",
    null,
    () =>
      run(
        async () => {
          if (!(await confirmAction("取消证书申请？", "将停止等待签发并保留当前入口。", "取消申请"))) return;
          const info = await request(
            "/api/services/api/cancel",
            "POST",
            { revision: api.revision, confirm: true },
            signal,
          );
          if (current()) {
            update(info);
            toast("已取消证书申请");
          }
        },
        cancel,
        true,
      ),
    "secondary",
  );
  actions(!api.from_flags && cancel);
}

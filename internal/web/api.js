// Storage can be unavailable in private browsing. In that case stay in memory.
export function preference(key, value) {
  try {
    if (value === undefined) return localStorage.getItem("realmctl." + key);
    localStorage.setItem("realmctl." + key, value);
  } catch {}
}

let token = "";
const key = "realmctl.token";
try {
  localStorage.removeItem(key); // Remove the previous, persistent password.
  token = sessionStorage.getItem(key) || "";
} catch {}

export function authenticated() {
  return !!token;
}

function setToken(value) {
  token = value;
  try {
    if (value) sessionStorage.setItem(key, value);
    else sessionStorage.removeItem(key);
  } catch {}
}

export function logout(expired = false) {
  if (token && !expired) fetch("/api/logout", { method: "POST", keepalive: true,
    headers: { Authorization: "Bearer " + token }, redirect: "error" }).catch(() => {});
  setToken("");
  window.dispatchEvent(new CustomEvent("signed-out", { detail: { expired } }));
}

export async function login(password, otp, username) {
  const result = await request("/api/login", "POST", { token: password, otp, username });
  if (username && !result.session) throw new Error("请更新面板到支持账号登录的版本。");
  setToken(username ? result.session : password);
}

export async function request(path, method = "GET", body, signal, revision, options = {}) {
  const session = token;
  const headers = {};
  if (options.preview) headers["X-Preview-ID"] = options.preview;
  if (options.key) headers["Idempotency-Key"] = options.key;
  if (revision) headers["If-Match"] = '"' + revision + '"';
  if (session && path !== "/api/login") headers.Authorization = "Bearer " + session;
  if (body !== undefined) headers["Content-Type"] = "application/json";
  const controller = new AbortController();
  const cancel = () => controller.abort();
  if (signal?.aborted) cancel();
  signal?.addEventListener("abort", cancel, { once: true });
  const timeout = setTimeout(cancel, method === "GET" ? 15000 : 60000);
  try {
    const response = await fetch(path, {
      method, headers, body: JSON.stringify(body), signal: controller.signal, cache: "no-store",
    });
    if (response.status === 401) {
      if (path === "/api/login" && (await response.json().catch(() => null))?.otp_required) {
        const challenge = new Error("请输入验证器中的 6 位动态验证码。");
        challenge.otp = true;
        throw challenge;
      }
      if (session && session === token) logout(true);
      throw new Error("账号或密码不正确，请核对登录凭据。");
    }
    if (options.file && response.ok) return response.blob();
    const data = await response.json().catch(() => null);
    if (!response.ok) {
      const error = new Error(data?.error || data?.code || "请求失败（HTTP " + response.status + "），请检查转发服务。");
      error.status = response.status;
      throw error;
    }
    if (data === null) throw new Error("未收到有效数据，请确认面板和转发服务仍在运行。");
    return data;
  } catch (error) {
    if (!signal?.aborted && (error instanceof TypeError || controller.signal.aborted)) {
      const issue = controller.signal.aborted ? "等待响应超时" : "无法连接面板";
      const tip = method === "GET" || path === "/api/login"
        ? "请检查网络和面板进程后重试。" : "操作结果未知，请刷新核对后再试。";
      throw new Error(issue + "，" + tip);
    }
    throw error;
  } finally {
    clearTimeout(timeout);
    signal?.removeEventListener("abort", cancel);
  }
}

// A streamed fetch keeps the bearer out of URLs and browser history. Each
// stream is bounded by the server, then renewed while the panel is active.
export async function subscribe(signal, receive, server = "") {
  const url = "/api/live" + (server ? "?server=" + encodeURIComponent(server) : "");
  const session = token;
  let retry = 900;
  while (!signal.aborted && session && session === token) {
    try {
      const res = await fetch(url, { headers: { Authorization: "Bearer " + session },
        cache: "no-store", signal });
      if (res.status === 401) { if (session === token) logout(true); return; }
      if (res.status === 404) return;
      if (!res.ok || !res.body) throw new Error("实时连接不可用");
      const reader = res.body.getReader(), decoder = new TextDecoder();
      let line = "";
      while (!signal.aborted) {
        const frame = await reader.read();
        if (frame.done) break;
        const lines = (line + decoder.decode(frame.value, { stream: true })).split("\n");
        line = lines.pop();
        for (const part of lines) {
          if (part.startsWith("data: ") && session === token && !signal.aborted) {
            receive(JSON.parse(part.slice(6)));
            retry = 900;
          }
        }
      }
    } catch {
      if (signal.aborted) return;
      receive(null);
      retry = Math.min(retry * 2, 16000);
    }
    if (!signal.aborted) await new Promise(resolve => setTimeout(resolve, retry));
  }
}

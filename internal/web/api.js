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
  setToken("");
  window.dispatchEvent(new CustomEvent("signed-out", { detail: { expired } }));
}

export async function login(password) {
  await request("/api/login", "POST", { token: password });
  setToken(password);
}

export async function request(path, method = "GET", body, signal, revision) {
  const session = token;
  const headers = {};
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
      if (session && session === token) logout(true);
      throw new Error("密码不正确，请使用启动面板的终端中显示的密码。");
    }
    const data = await response.json().catch(() => null);
    if (!response.ok) {
      const error = new Error(data?.error || "请求失败（HTTP " + response.status + "），请检查转发服务。");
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

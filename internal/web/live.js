import { preference, subscribe } from "./api.js";
import { toast } from "./ui.js";

let task, timer, recent = null, selected = "";
const notificationsOn = () => preference("notifications") === "on";
export function stopFeed(reset = false) {
  clearTimeout(timer);
  task?.abort();
  task = null;
  if (reset) { recent = null; selected = ""; }
}

export function startFeed(consume, server = "") {
  if (selected !== server) stopFeed();
  selected = server;
  if (task || document.hidden && !notificationsOn()) return;
  task = new AbortController();
  const { signal } = task;
  timer = setTimeout(() => subscribe(signal, frame => {
    if (frame) {
      const next = new Set(frame.alerts.map(a => a.id));
      const fresh = frame.alerts.filter(a => recent && !recent.has(a.id) && !a.read);
      recent = next;
      if (fresh.length) {
        const a = fresh[0];
        if (!document.hidden && !document.querySelector("dialog[open]")) toast(a.name + " · " + a.message, a.level === "info" ? "success" : "warning");
        if (notificationsOn() && "Notification" in window && Notification.permission === "granted") {
          try { new Notification("realmctl · " + a.name, { body: a.message, tag: "realmctl-" + a.server }); } catch {}
        }
      }
    }
    consume(frame);
  }, selected), 850);
}

export async function notificationControl(control) {
  if (!("Notification" in window) || !window.isSecureContext) {
    toast("系统通知需要 HTTPS 或本机访问，当前仍有面板内告警。", "warning");
    return;
  }
  if (notificationsOn()) preference("notifications", "off");
  else {
    let allowed = false;
    try { allowed = await Notification.requestPermission() === "granted"; } catch {}
    if (!allowed) return toast("浏览器未允许通知，仍可在告警页查看。", "warning");
    preference("notifications", "on");
  }
  control.textContent = notificationLabel();
}

export function notificationLabel() { return notificationsOn() ? "关闭系统通知" : "开启系统通知"; }
export function visibility(consume) {
  if (!document.hidden) startFeed(consume, selected);
  else if (!notificationsOn()) stopFeed();
}

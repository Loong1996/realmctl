// Read only. Run with Node 24+ on a trusted backend.
import { readFile } from "node:fs/promises";
import { Realmctl } from "./realmctl.ts";
if (!process.argv[2]) throw Error("Usage: node example.ts KEY_FILE [ORIGIN]");
const api = new Realmctl((await readFile(process.argv[2], "utf8")).trim(), process.argv[3]);
const cap = await api.capabilities();
if (cap.version !== "v1") throw Error("Unexpected version");
for (const node of await api.servers()) {
  console.log(node.name, node.online ? "在线" : "离线");
  if (!node.online || !node.rules_revision) continue;
  const { data } = await api.rules(node.id);
  console.table(
    data.items.map((r) => ({
      名称: r.name,
      端口: r.listen_port,
      协议: r.protocols.join("/"),
      状态: r.enabled ? "启用" : "停用",
      权限: r.can_edit ? "可编辑" : r.can_toggle ? "可启停" : "只读",
    })),
  );
}

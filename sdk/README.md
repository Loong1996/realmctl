# 服务端 SDK

从[接入指南](../docs/open-api.md)创建一份最小权限的服务应用密钥。Python 和 TypeScript 客户端均使用系统证书库验证 HTTPS，只允许回环 HTTP 作为同机入口。`origin` 填源地址，例如 `https://api.example.org:9443`，不带 `/api/v1`。默认值为 `http://127.0.0.1:8687`。应用密钥只交给可信后端，浏览器通过自己的用户会话调用后端。

API 修订版 `1.3.0` 支持[永久密钥](../docs/open-api.md#应用有效期)。读取 `capabilities()` 返回的 `expires_at` 前请先判断是否为 `null`。永久服务密钥和连接器同时带有 `permanent: true`。OAuth 访问令牌仍有具体的过期时间。

| 用途 | Python 3.9+ | TypeScript，Node.js 24+ |
|---|---|---|
| 客户端 | [realmctl.py](python/realmctl.py) | [realmctl.ts](typescript/realmctl.ts) 和 [schema.d.ts](typescript/schema.d.ts) |
| 只读示例 | [example.py](python/example.py) | [example.ts](typescript/example.ts) |
| 完整调用与 OAuth 参考 | [集成测试](../internal/api/testdata/integrations/sdk.py) | [集成测试](../internal/api/testdata/integrations/sdk.mts) |
| 读取 | `capabilities()`、`servers()`、`alerts()`、`metrics(server)` | 同左，均返回 Promise |
| 读取版本 | `listing, etag = client.rules(server)`、`rule, etag = client.rule(server, id)` | `const {data, etag} = await client.rule(server, id)` |
| 规则修改 | `create(server, definition, etag, key)`、`update(server, id, definition, etag, key)`、`delete(server, id, etag, key)` | 同左 |
| 启停 | `toggle(server, id, enabled, etag, key)` | 同左 |
| 批量修改 | `preview(server, changes, etag)`、`commit(server, changes, etag, key, preview_id)` | 同左 |
| 查单与状态 | `operation(id)`、`snapshots()` 生成器 | `operation(id)`、`snapshots(signal?)` 异步生成器 |

两个示例都无需安装第三方运行库。在项目根目录执行，按实际授权替换密钥路径与源地址。

```sh
python3 sdk/python/example.py --key-file /run/secrets/realmctl --origin https://api.example.org --server local
node sdk/typescript/example.ts /run/secrets/realmctl https://api.example.org
```

### 使用 realmctl 自动生成的 CA

在管理机「第三方 API」中下载公开 CA 证书，或执行 `sudo ./realmctl api ca > realmctl-api-ca.pem`。通过独立可信渠道核对 CA 指纹，再把它交给**调用方**。只为需要访问该管理机的进程配置 CA。不要把 `data/api-tls` 目录或其中的文件复制给调用方。不要关闭 HTTPS 验证。

```sh
python3 sdk/python/example.py --key-file /run/secrets/realmctl \
  --origin https://api.example.org:9443 --ca-file ./realmctl-api-ca.pem --server local
NODE_EXTRA_CA_CERTS="$PWD/realmctl-api-ca.pem" node sdk/typescript/example.ts \
  /run/secrets/realmctl https://api.example.org:9443
```

Python 的 `Client` 和 `OAuth` 支持 `ca_file`。PHP 的 `Client` 第三个参数是 CA 文件路径，Laravel 配置项为 `REALMCTL_CA_FILE`。Node.js 在进程启动时读取 `NODE_EXTRA_CA_CERTS`。服务证书自动续期时无需重新导入 CA。使用系统已经信任的证书时可省略这些设置。

## 启停单条规则

以下函数接收业务层已确认的期望值。把 API 返回的 `status` 呈现给用户，配置同步成功后再按需检查业务健康。`key` 在创建业务意图时只生成一次，建议由后端生成随机 UUID 并保留。出现冲突或连接中断时不要自动更换键或版本。

```python
from realmctl import Client, Problem

def set_enabled(client: Client, server: str, rule_id: str, enabled: bool, key: str):
    rule, etag = client.rule(server, rule_id)
    if not rule["can_toggle"]:
        raise PermissionError(rule_id)
    try:
        receipt = client.toggle(server, rule_id, enabled, etag, key)
    except Problem as exc:
        if exc.status == 412:
            raise RuntimeError("规则已变化，请核对后重新操作") from exc
        if exc.operation_id:
            return client.operation(exc.operation_id)
        raise
    return client.operation(receipt["operation_id"])
```

```ts
import { Realmctl, Problem } from "./realmctl.ts";

async function setEnabled(api: Realmctl, server: string, id: string, on: boolean, key: string) {
  const { data, etag } = await api.rule(server, id);
  if (!data.can_toggle) throw new Error("此规则只读");
  try {
    const receipt = await api.toggle(server, id, on, etag, key);
    return await api.operation(receipt.operation_id);
  } catch (error) {
    if (error instanceof Problem && error.status === 412) throw new Error("请重新核对配置");
    throw error;
  }
}
```

## 用户授权与通知

两个 SDK 都提供 `OAuth`。构造时依次传入应用 ID、客户端密钥、登记的回调地址、实例源地址。`authorize(scopes)` 返回授权页 URL、state 和 verifier，Python 返回元组，TypeScript 返回同名字段的对象。把后两项保存在一次性用户会话里，仅把 URL 交给浏览器。收到回调后先恢复对应用户会话，再调用 `exchange(callbackUrl, state, verifier)`。使用 `refresh(refreshToken)` 串行轮换，`revoke(token)` 撤销。`device(scopes)` 和 `poll(deviceCode)` 支持设备流程。

Webhook 和出站轮询的接收端可以复用 `verify_delivery(secret, headers, raw)` 或 `verifyDelivery(secret, headers, raw)`。TypeScript 接收 Web 标准 `Headers` 和 `Uint8Array`。请先验证签名与租户，再对同一投递 ID 去重。下例仅准备一条读取节点列表的任务，接收端负责保存上一次回复、任务 ID 及超时状态。

```python
from datetime import datetime, timedelta, timezone
from realmctl import verify_delivery, connector_response

def next_action(secret, headers, raw, expected_app, expected_tenant, task_id):
    poll = verify_delivery(secret, headers, raw)
    if poll["app_id"] != expected_app or poll["tenant"] != expected_tenant:
        raise PermissionError("应用与租户不匹配")
    if "reply" in poll:
        # 先由业务层持久化 reply 并按任务 ID 去重，再回复 HTTP 204。
        return poll["reply"]
    expires = datetime.now(timezone.utc) + timedelta(seconds=60)
    job = {"id": task_id, "action": "servers", "expires_at": expires.isoformat()}
    # 返回值为原始 HTTP 响应体和 X-Realmctl-Signature，HTTP 状态 200。
    return connector_response(secret, poll["nonce"], job)
```

两个 SDK 的 `metrics(server)` 都支持读取双侧流量、累计字节和 `quota_paused`。字段随授权和节点版本变化。请用 `available` 区分真实零速率与缺少采样，具体可见范围见[流量和配额](../docs/integration-protocol.md#流量和配额)。

具体签名、事件、重试、回执与授权边界见[协议说明](../docs/integration-protocol.md)。

PHP 8.2+ 和 Laravel 参见[线路、申请和检测](#线路申请和检测)及 [NodeInject 4.0 调用示例](../docs/xboard-integration.md#php-与-laravel-示例)。

## 更新类型

`sdk/typescript/schema.d.ts` 由程序内嵌的 [OpenAPI](../internal/web/openapi.yaml) 生成。从 `sdk/typescript` 目录执行 `npm install --ignore-scripts`、`npm run generate` 和 `npm run check`。修改协议后请同步运行[真实响应校验](../internal/api/testdata/integrations/README.md)。

## 线路、申请和检测

从[接入样例](examples/README.md)获取混合授权、只读授权和双入口共用 IX 的 JSON。用真实设备 ID、业务地址和已批准的端口替换示例值，再进行预览。

服务端 `capabilities.features` 包含 `paths` 后再启用以下调用。原有 `servers()`、`rules()` 保持完整列表行为。分页显式传 `limit` 和 `offset`。新的意图预览调用无需提前提供 ETag，客户端会在提交时使用对应预览的原始强 ETag。请将意图、计划、提交方式和键一起保存，重试不更换它们。

| 目的 | Python | TypeScript |
|---|---|---|
| 分页发现 | `server_page`、`rule_page`、`server`、`permissions`、`ports`、`check_ports` | `serverPage`、`rulePage`、`server`、`permissions`、`ports`、`checkPorts` |
| 线路 | `paths`、`path`、`preview_paths`、`submit_paths`、`update_path`、`delete_path` | `paths`、`path`、`previewPaths`、`submitPaths`、`updatePath`、`deletePath` |
| 统一意图 | `preview_intent`、`submit_intent` | `previewIntent`、`submitIntent` |
| 申请 | `preview_proposal`、`submit_proposal`、`proposals`、`proposal`、`cancel_proposal` | `previewProposal`、`submitProposal`、`proposals`、`proposal`、`cancelProposal` |
| 检测 | `health`、`path_health`、`check_path`、`check_paths`、`test_points` | `health`、`pathHealth`、`checkPath`、`checkPaths`、`testPoints` |
| 事件、配额、回执 | `events`、`usage`、`operation` | 同左。`"server_ids" in receipt` 区分异步任务和单机回执 |

```python
# 业务系统已保存并确认 intent 与独立的 key。preview 为 (plan, etag)。
preview = client.preview_intent(intent)
if preview[0]["requires_approval"]:
    task = client.submit_proposal(intent, preview, key)
elif preview[0]["can_execute"]:
    task = client.submit_intent(intent, preview, key)
else:
    raise PermissionError("No permitted submission mode")
status = client.operation(task["operation_id"])
```

```ts
const preview = await api.previewIntent(intent);
if (!preview.data.can_execute && !preview.data.requires_approval) throw Error("Permission denied");
const task = preview.data.requires_approval
  ? await api.submitProposal(intent, preview, key)
  : await api.submitIntent(intent, preview, key);
const status = await api.operation(task.operation_id);
```

所有调用都应捕获 `Problem`。Python 的 `retry_after` 和 TypeScript 的 `retryAfter` 提供服务器返回的退避秒数。没有自行重试写入或自动批准。Python 的 `path`、`proposal` 返回 `(data, etag)`，对应的 TypeScript 调用返回 `{ data, etag }`。查单状态未结束时使用带退避的短轮询。

PHP 8.2+ 可使用 [Client.php](php/Client.php)、[PathService.php](php/PathService.php) 和可选的 [Laravel 服务提供者](php/LaravelServiceProvider.php)。完整示例见 [PHP 与 Laravel 调用](../docs/xboard-integration.md#php-与-laravel-示例)。PHP、Python、TypeScript 都有[隔离测试](../internal/api/testdata/integrations/README.md)，包含原始字节验签、申请取消、真实回读和共享规则处理。

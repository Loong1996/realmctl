# realmctl Open API v1 开发指南

先由本机所有者[注册应用](open-api.md)。所有接口都由 `realmctl serve` 提供，第三方后端自行维护用户界面和登录态。公网部署使用已配置的 HTTPS 源，下文把这个源称为 `ORIGIN`。同机默认源为 `http://127.0.0.1:8687`。

[完整 OpenAPI 3.1.1](../internal/web/openapi.yaml) · [Python、TypeScript 与 PHP 客户端](../sdk/README.md) · [验证步骤](../internal/api/testdata/integrations/README.md)

## 资源与发现

自修订版 `1.3.0` 起，`GET /api/v1/capabilities` 的 `expires_at` 可为 `null`。请按当前调用凭据判断到期状态。

| 当前凭据 | `permanent` | `expires_at` |
|---|---|---|
| 有期限的服务密钥或连接器 | 省略 | RFC 3339 时间 |
| 永久服务密钥或连接器 | `true` | `null` |
| OAuth 访问令牌 | 省略 | 当前访问令牌到期时间，客户端注册永久时也一样 |

旧客户端若严格要求 `expires_at` 为字符串，启用永久密钥前请更新类型。永久只取消到期时间，暂停、轮换和撤销仍会影响认证。密钥注册由管理端所有者通过面板或 `realmctl app` 完成，外部接口不能为自己延长授权。

接口定义也可从 `GET /api/v1/openapi.yaml` 获取。导入 [OpenAPI](https://spec.openapis.org/oas/v3.1.1.html) 工具后，将默认源替换为本实例的地址。以下业务路径均相对于 `/api/v1`。

每次请求使用 `Authorization: Bearer <应用密钥或访问令牌>`。服务端只接收一个 Authorization 请求头，不接收 URL 令牌、Cookie、Origin 或通用代理路径。只有列出的 GET 列表可带分页和增量参数，其他查询串会被拒绝。服务凭据和 OAuth 访问令牌不能登录面板。已有 `rctl_` 个人访问码和 owner 控制令牌也不能直接调用 v1。请勿把服务凭据写入网页或浏览器存储。参见 [RFC 6750](https://www.rfc-editor.org/rfc/rfc6750.html#section-2.1)。

| 方法与路径 | 用途 |
|---|---|
| `GET /capabilities` | 协议版本、应用与租户、权限上限、令牌有效期、批量和回执限制 |
| `GET /servers` | 当前应用可见的节点列表，在线状态和操作能力 |
| `GET /servers/{id}/rules` | 列出授权规则，返回集合 ETag 与 `can_create` |
| `GET /servers/{id}/rules/{rule}` | 单条规则及 ETag |
| `POST /servers/{id}/rules` | 新增，使用集合 ETag |
| `PUT /servers/{id}/rules/{rule}` | 替换转发定义，保留原策略和备注 |
| `PATCH /servers/{id}/rules/{rule}` | 启停，只有 `{"enabled":true}` 或 `{"enabled":false}` |
| `DELETE /servers/{id}/rules/{rule}` | 删除，使用单条 ETag，无请求体 |
| `POST /servers/{id}/changes/preview` | 用集合 ETag 在目标机预览变更 |
| `POST /servers/{id}/changes` | 提交与预览内容一致的一组变更 |
| `GET /operations/{operation_id}` | 按应用查询 24 小时内的操作结果 |
| `GET /servers/{id}/metrics` | 整机与获准规则的流量、速率、监听、会话和配额状态 |
| `GET /alerts` | 当前告警摘要，按节点返回优先级最高的异常 |
| `GET /stream` | SSE 全量状态快照，按权限携带规则版本、告警与流量 |

服务器、应用、规则和操作的 ID 都应作不透明字符串保存。`local` 总是当前管理端，远程节点使用完整 ID。不能用目标主机地址或展示名称替代 ID。节点的 `online` 表示管理链路可用，`realm_running` 表示观察到进程运行。`enabled` 表示规则配置，应用若要判断业务可用性还应使用本业务的健康检查。`available=false` 表示当前没有有效的流量样本。

### 线路、审批与增量读取

通过 `capabilities.features` 发现 `business_profiles`、`granular_grants`、`port_pools`、`pagination`、`paths`、`proposals`、`receipts`、`usage`、`health`、`test-points` 和 `events`。详细路径、请求样例、权限字段、状态机与错误处理见[完整接入流程](xboard-integration.md#接口索引)，不要求安装其他平台。

- `GET /servers/{id}` 返回单个授权设备，`/permissions` 查看权限上限，`GET/POST /servers/{id}/ports` 查询或检查端口。POST 只做检查，不锁定端口。
- `POST /changes/preview` 发送 `rules` 或 `paths` 意图，无需初始 ETag。保留返回的强 ETag 和 `preview_id`，提交 `POST /changes` 或 `POST /proposals` 时分别放在 `If-Match` 和 `X-Preview-ID`，另带幂等键。只有整批都允许直接管理才能直接执行。预览的 `can_submit` 表示全部涉及设备都允许申请，`requires_approval` 表示整批必须先审批。服务器或规则权限中的 `actions` 则分别列出 `create/update/delete/toggle` 的处理方式。
- `202` 仅表示受理。`GET /operations/{id}` 返回原单机回执或包含 `server_ids` 和步骤的异步任务。审批、人工核对和归档只在管理端执行。
- 新列表默认 25，最大 100。旧 `/servers`、`/servers/{id}/rules` 显式传 `offset` 或 `limit` 才分页。`/paths`、`/proposals`、`/paths/health` 和 `/events` 支持 `since`。事件窗口会轮转，后台应周期性全量核对。
- 无 Webhook 时，查询 `/events` 或连接 `/stream` 会启用约 90 秒的授权设备变化观测，继续查询可续期。可每 30–60 秒带抖动轮询。超过观测窗口后重新建立基线，不能补发期间的所有设备变化。线路事件只发给来源应用和同租户、每跳都明确授权该线路的接收方。申请和执行结果只通知原应用，OAuth 还会核对会话。

## 流量和配额

`GET /servers/{id}/metrics` 与 SSE 的 `metrics` 使用相同结构。Open API v1 新增的字段均为可选项，接入旧节点时请先检查字段是否存在。接收和发送始终从被统计服务器的角度计算。

| 权限条件 | 返回内容 |
|---|---|
| `metrics:read` | 允许整机指标时，顶层 `rx_bytes`、`tx_bytes` 为所选网卡的累计字节，`rx_bytes_per_second`、`tx_bytes_per_second` 为当前速率。限规则、归属、匹配条件、线路或部分规则不可见时省略整机计量值，顶层 `available=false` |
| 再有 `rules:read` | `rules[]` 仅包含仍获准的规则。每行顶层流量为客户端侧，`upstream` 是下一跳侧，`combined` 为双侧合计。`upstream_shared` 表示共用下一跳。`quota_paused` 和 `listen=paused` 表示因配额暂停 |
| 规则授权覆盖全机，无规则 ID、归属、匹配条件或线路限制 | `forwarding.client`、`forwarding.upstream`、`forwarding.combined` 是服务器汇总。共享下一跳只计一次 |
| 具备上述全机读取条件及 `alerts:read` | `quotas[]` 返回服务器和现有端口配额。读取当前目标主机配额还需要 `targets:read` |

配额包含 `scope`、`ref`、`side`、`direction`、`bytes`、`used`、`reset_day`、`warn_percent`、`action`、`period_start`、`next_reset`、`status` 和 `paused`。整机范围省略 `ref`。`incomplete=true` 表示本周期存在已知缺口。`available=false` 时不应将缺失速率显示为零，已有累计值仍可展示。第三方接口不下发网卡名称、原始计量错误或系统安装权限。

节点告警摘要增加 `quota_warning` 和 `quota_exceeded`，分别使用 `warning` 和 `error` 级别。受限应用需要具有相应规则读取权，才能知道自己可见的规则因配额暂停。`enabled=true` 表示用户希望启用该规则，与是否被配额暂停相互独立。配额的编辑入口与[统计误差说明](traffic.md)见管理端文档。

## 旧单设备写入和并发

按 [HTTP 条件写入](https://www.rfc-editor.org/rfc/rfc9110.html#section-13.1.1) 执行以下流程。所有带请求体的写入使用 `Content-Type: application/json`，字段名为小写，拒绝重复、未知、意外的 null 字段和多余 JSON。单条启停最多 2 KiB，新增或替换最多 8 KiB，批量最多 256 KiB 和 128 个动作。

1. GET 列表或单条，保留响应头 `ETag` 的双引号。单条和集合的标签不可混用。
2. 提交时将原值完整放入 `If-Match`。预览也需要。应用生成 `Idempotency-Key`，建议用随机 UUID，允许 16 到 100 个字母、数字和 `._-`。预览本身无需幂等键。
3. 解析 `status`，并保存 `operation_id`。可从 `Location` 取得回执路径。`202` 表示同一意图已在处理中。重新提交完全相同的请求可取得原回执。给同一幂等键换参数会返回 409。
4. 需要再次编辑时重新 GET。校验值与节点的可编辑配置、应用授权和资源绑定。C 修改 B 上另一条规则也可能导致 A 的旧请求返回 412。这个策略能保护端口组和来源策略的一致性。

### 同一目的地新增两个端口

对 `/servers/{id}/changes/preview` 提交以下主体。读取 `items` 和 `changed`，向用户展示差异。用户确认后，对 `/servers/{id}/changes` 发送相同的 JSON、同一份集合 `If-Match`、新的 `Idempotency-Key`，并设置 `X-Preview-ID` 为预览返回的 `preview_id`。不要在预览后静默替换版本。

```json
{
  "changes": [
    {"action":"create","rule":{"name":"网站","listen_addr":"127.0.0.1","listen_port":18443,"remote_host":"192.0.2.8","remote_port":443,"tcp":true,"udp":false,"enabled":false}},
    {"action":"create","rule":{"name":"文件","listen_addr":"127.0.0.1","listen_port":18445,"remote_host":"192.0.2.8","remote_port":445,"tcp":true,"udp":false,"enabled":false}}
  ]
}
```

也可以提交 `{"action":"enable","id":"…"}`、`disable`、`delete` 或带 `id` 和完整 `rule` 的 `update`。同一批次不得重复指定规则。启停按 `rules:toggle` 或自建规则权限核验，其他动作支持 `rules:write` 或对应的细分权限。完整替换规则时若变动 `enabled`，还要满足启停权限，原值与新值分别检查。同节点先校验整组再一次保存，可交换已有端口，任何一项不合法都不会部分写入。

跨机中转需要每一跳分别获得授权。建议使用 `/paths/preview` 生成下游优先的完整方案。多机操作逐台持久化和回读，不能保证跨机原子事务。

### 回执与故障处理

| 结果 | 客户端处理 |
| --- | --- |
| `applied` | 配置已保存，运行时同步没有报告错误。端口可能仍在启动 |
| `unchanged` | 目标状态已一致，本次未触发同步 |
| `saved_with_errors` | 配置保存成功，同步报错。展示真实配置并提醒管理员检查运行状态 |
| `pending` | 让用户看到正在处理，限频查单 |
| `rejected` | 变更未被接受，重新检查权限、参数与版本 |
| `outcome_unknown` | 目标端可能已提交。查询操作回执并回读配置，不要自动生成新键重试 |

错误响应为 [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457.html) `application/problem+json`，包含 `status`、`code`、`request_id`，操作已有记录时还会带 `operation_id`。成功响应也有 `X-Request-ID`。按机器可读码分支，保留对新错误和可选字段的兼容处理。

- `401` 需要更新凭据。`403` 授权不足。`404` 资源不在可见范围或已消失。清除相应缓存。
- `409 key_reused` 表示键绑定了其他意图。`409 upgrade_required` 表示目标节点不支持安全提交。`428` 缺少版本。`412` 版本已变化。读取最新内容并让用户核对。
- `429` 表示并发、频率或操作容量达到上限。每应用同时最多 12 个请求、每分钟 360 次，所有应用共 96 个在途请求。参见[单机回执、任务账本与恢复名额](paths.md#存储和容量)。提交、手动检测等写操作另有每分钟权重和并发限制，429 时遵守 `Retry-After`。
- `502` 或断线时先查单。A 在调用 B 前保存意图，B 在提交事务内记录操作 ID。A 重启后会把中断的意图标为结果未知，查单时尝试取回 B 已保存的回执。B 未留下记录或无法重新验证授权时，仍需人工核对。应用撤销、授权范围收窄或超过保留期后不能依赖原回执。
- `503` 表示暂时无法核验节点或持久化数据。反向连接被撤销和对端离线都可能出现此状态。不要自动改为操作本机。

### SSE

事件名为 `snapshot`，`data` 是单行 JSON。每一帧替换上一次视图。`rules_revision` 仅标识应用可见规则内容是否变化，变化时重新请求规则列表。它不能用作 `If-Match`。已授予 `metrics:read` 的节点包含 `metrics`。主机速率单位为 B/s，端口计量需先由管理员启用。

```text
event: snapshot
data: {"at":"2026-12-19T12:00:00Z","items":[{"id":"local","name":"A","online":true,"realm_running":true,"can_create":false}]}

```

服务正常约每 4 秒推送一帧，连接最长约 42 秒。断开后按退避策略重连，首帧重新建立基线。此接口不提供事件历史、离线补发或 `Last-Event-ID` 游标。[SSE 规范](https://html.spec.whatwg.org/multipage/server-sent-events.html)中的浏览器原生 [EventSource](https://developer.mozilla.org/en-US/docs/Web/API/EventSource/EventSource) 构造器不接受自定义 Authorization 请求头，建议由第三方后端接收并转发过滤后的状态。

## OAuth 代用户授权

每个注册项绑定一个应用、租户、用户和实例。独立注册不同租户或用户，凭据不得跨用户复用。使用后端保管客户端密钥的机密客户端。回调地址精确匹配，不含查询串、片段和用户信息。生产使用 HTTPS，本地开发允许回环 IP 的 HTTP 回调。

```sh
./realmctl app grant partner --kind oauth --tenant tenant-a \
  --redirect https://console.example.org/realmctl/callback \
  --server local --scope servers:read,rules:read \
  --key-out ./partner.key
```

返回的 `id` 是 client ID，文件中的 `rco_…` 是 client secret。默认由本机所有者确认。指定个人账号时，在面板选择确认用户或加 `--subject 个人账号ID`。应用不能超过该用户的服务器及角色权限，账号被撤销、访问码轮换或权限改变后，旧访问令牌失效。

1. `GET /.well-known/oauth-authorization-server` 获取端点。客户端为每个用户会话单独生成随机 `state`、PKCE `code_verifier`，计算 `S256` 挑战。不要把 verifier 交给浏览器。参见 [RFC 7636](https://www.rfc-editor.org/rfc/rfc7636.html) 和 [OAuth 安全最佳实践](https://www.rfc-editor.org/rfc/rfc9700.html#section-2.1.1)。
2. 在浏览器打开 `/oauth/authorize`，参数为 `response_type=code`、`client_id`、`redirect_uri`、`state`、`code_challenge_method=S256`、`code_challenge`。`scope` 用空格分隔，省略时使用应用已获授权的权限。可指定 `resource`，必须等于本实例的 `ORIGIN/api/v1`，参见 [RFC 8707](https://www.rfc-editor.org/rfc/rfc8707.html#section-3)。
3. 指定用户在可信管理端的「应用接入 → 我的授权」确认申请，输入另一端显示的完整授权码。所有者可用 `realmctl app pending` 查看当前申请，核对名称、回调、权限和授权码末四位后执行 `realmctl app approve XXXXX-XXXXX` 或 `realmctl app deny XXXXX-XXXXX`。用户返回授权页点击「已确认，返回应用」。批准前不颁发令牌。授权页等待期 10 分钟。
4. 回调收到 `code`、`state` 和 `iss`，拒绝时为 `error=access_denied`。验证会话绑定、state 与发行者后，仅由后端在 90 秒内一次性换取令牌。使用 `POST /oauth/token`，以 HTTP Basic 提交客户端 ID 和密钥，表单 `application/x-www-form-urlencoded` 含 `grant_type=authorization_code`、`code`、`redirect_uri`、`code_verifier`。
5. 访问令牌最长有效 10 分钟。使用 `grant_type=refresh_token` 和 `refresh_token` 刷新，原访问令牌立即失效。请串行刷新并原子保存新的一对令牌。刷新令牌最长 30 天，受应用到期时间限制。复用已消费的刷新令牌会撤销该会话。刷新可收窄 scope。
6. [撤销会话](https://www.rfc-editor.org/rfc/rfc7009.html#section-2)使用 `POST /oauth/revoke`，相同 Basic 认证，表单传 `token`。用户可在「我的授权」断开单个会话。管理员可用 `realmctl app disconnect 应用ID` 清理此应用的全部会话和待确认授权。

### 无浏览器设备

由第三方可信后端以 Basic 认证调用 `POST /oauth/device_authorization`，提交表单 `scope`。将返回的 `verification_uri` 和 `user_code` 展示给用户。用户在可信管理端核对后批准。后端在 `/oauth/token` 以相同的 Basic 认证提交 `grant_type=urn:ietf:params:oauth:grant-type:device_code` 与 `device_code`。按 `interval` 轮询，收到 `authorization_pending` 继续等候，`slow_down` 增加至少 5 秒间隔，`expired_token` 或 `access_denied` 时停止。不要将机密客户端密钥分发到终端设备。[RFC 8628](https://www.rfc-editor.org/rfc/rfc8628.html)

## Webhook

先给服务应用授予 `events:read`。`rules.changed` 还需同节点的 `rules:read`，告警事件还需 `alerts:read`。

```sh
./realmctl app webhook "$APP_ID" --url https://events.example.org/realmctl \
  --events server.online,server.offline,server.status,rules.changed,alert.raised,alert.resolved \
  --key-out ./notify.key
./realmctl app test "$APP_ID"
./realmctl app audit "$APP_ID"
```

调用 `app test` 会排队发送 `test` 事件。传统设备事件来自约 8 秒一次的状态比较。线路、申请和执行事件由管理服务生成，无需面板打开。节点第一次正常采样时建立基线，第一次已离线或已有故障时也会告警。`server.status` 是进程状态变化，`rules.changed` 只含可见规则的版本摘要。短于采样间隔的变化可能合并，审计和配置历史适用于追查具体操作。

投递为 HTTPS POST，消息是 JSON。接收端先限制请求大小，再对原始字节验签。使用 `--key-out` 中去掉换行后的整段签名密钥（含前缀）作为 HMAC 密钥。请求头和签名输入如下。

```text
X-Realmctl-Timestamp   Unix 秒
X-Realmctl-Delivery    32 位小写十六进制投递 ID
X-Realmctl-Signature   sha256=<64 位小写十六进制 HMAC>
message = timestamp + "." + delivery_id + "." + raw_body
```

用 HMAC-SHA256 对 message 签名，以恒定时间比较。校验时间戳有效窗口（SDK 默认 5 分钟）和正文 ID，并持久化去重 ID。接收端将事件可靠入库后返回 2xx。SDK 提供 `verify_delivery` 和 `verifyDelivery`。同一事件的重试沿用投递 ID，签名时间会更新。示例主体如下。

```json
{"id":"0123456789abcdef0123456789abcdef","type":"server.offline","at":"2026-12-19T12:00:00Z","app_id":"fedcba9876543210fedcba9876543210","server_id":"local","online":false}
```

单次投递最长 10 秒，失败后从 5 秒起指数退避，含首次共尝试 8 次。`realmctl app retry 应用ID` 可重试尚在保留期内的失败事件。单应用最多排队 128 条，单实例最多 1024 条，事件保留 24 小时。`realmctl app unhook 应用ID` 移除订阅并清空待发事件。不要依赖严格顺序或恰好一次投递，收到变化通知后以最新 API 结果为准。

## 出站连接器

当受管节点 B 无法开放端口时，使用[反向配对](fleet.md)。当第三方无法连入管理端 A 时，再使用此处的连接器。这两种方式可以组合。连接器只开放当前应用的 API 动作。它不会创建网络代理或运行外部命令。

```sh
./realmctl app grant hosted --kind connector --tenant tenant-a \
  --connector-url https://console.example.org/realmctl/poll \
  --scope servers:read,rules:read --key-out ./connector.key
```

Webhook 与连接器的接收地址都须为固定公网 HTTPS 地址。禁止查询串、片段、URL 凭据和重定向。建立连接时检查 DNS 结果，拒绝回环、私网和特殊用途地址。出站连接器密钥 `rcc_…` 仅用于签名，不可用作 API Bearer。

1. A 主动 POST 到登记地址，请求按上述 Webhook 算法签名。`nonce` 与 `X-Realmctl-Delivery` 相同。首次仅有 `version`、`app_id`、`tenant` 和 `nonce`。后续可带 `reply`，包含上次任务的 `id`、`status`、`request_id`、`body` 和可选 `etag`。
2. 接收端核对签名、时间、租户、应用和 nonce，按任务 ID 去重并保存回复。无任务时返回 204，此时已确认之前的回复。可以短时间等待新任务，整个 HTTP 请求超时为 35 秒。
3. 有任务时返回 200 与一条 JSON 动作。`id` 用随机 UUID，同一次意图保持不变。`expires_at` 采用 UTC 时间，必须晚于当前时间且不超过 120 秒。先校准两端时钟。
4. 任务响应必须携带 `X-Realmctl-Signature`。使用连接器密钥对 `"reply." + nonce + "." + 原始响应体` 做 HMAC-SHA256，仍采用 `sha256=<hex>`。SDK 的 `connector_response` 和 `connectorResponse` 会同时返回原始字节与签名，签名后不可再次序列化。
5. A 按 v1 的同一套权限、参数和版本校验执行，下一次 POST 送回结果。网络失败会退避，最多约 60 秒。尚未确认的回复仅在进程内保存。重启后先查回执或重新读取，禁止用新意图重放不确定的写入。

例如以下动作读取一台机器的规则，发送前将时间替换成实时生成的短期有效时间。

```json
{"id":"880bc3a3-82c4-4a45-ad1c-3788adb39fe5","action":"rules","server_id":"local","expires_at":"2026-12-19T12:01:00Z"}
```

| 动作 | 额外字段 |
| --- | --- |
| `capabilities`、`servers`、`alerts` | 无 |
| `rules`、`metrics` | `server_id` |
| `rule` | `server_id`、`rule_id` |
| `create`、`preview`、`commit` | `server_id`、`if_match`、`body`。提交批量变更还需 `preview_id` |
| `update`、`toggle`、`delete` | `server_id`、`rule_id`、`if_match`。除删除外还需 `body` |
| `operation` | `operation_id` |
| `server`、`permissions`、`ports`、`ports.check` | `server_id`。检查端口还需 `body` |
| `paths`、`paths.health`、`proposals`、`test-points`、`events`、`usage` | 仅分页资源传 `offset/limit`，支持增量时可传 `since` |
| `path`、`path.health`、`path.check` | `path_id` |
| `paths.check` | `body.path_ids` |
| `paths.preview`、`changes.preview`、`proposals.preview` | `body` |
| `paths.commit`、`changes.commit`、`proposals.submit` | `body`、`if_match`、`preview_id` |
| `path.update`、`path.delete` | `path_id`、`if_match`、`preview_id`。仅更新需 `body` |
| `proposal`、`proposal.cancel` | `proposal_id`。取消需申请本身的 `if_match` |

`if_match` 是之前的 `etag` 原值，包含双引号。写入自动使用任务 ID 作为幂等键。连接器单条回复上限为 2 MiB。持续订阅场景请使用 Webhook，或按需请求最新状态。

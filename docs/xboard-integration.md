# NodeInject 4.0 接入 realmctl

本文面向 Xboard 后端开发者。接口使用 Open API v1，本文对应的接口修订号为 `1.3.0`。请先做[能力发现](#认证和能力发现)，再决定是否开放编排按钮。线路编排从 realmctl v0.4.0 开始提供，以下面板操作对应 v0.11.1。可下载[完整 SDK 与示例](https://github.com/Loong1996/realmctl/releases/download/v0.11.1/realmctl-sdk.zip)。

[接口契约](../internal/web/openapi.yaml) · [PHP 客户端](../sdk/php/Client.php) · [双跳编排示例](../sdk/php/PathService.php) · [可执行测试](../internal/api/testdata/integrations/work.php) · [其他 SDK](../sdk/README.md)

## 谁保存什么

```text
Xboard 后端 ── 独立应用令牌 + HTTPS ── 管理端 realmctl serve
  NodeInject                               ├─ 前置 A、B
  NetworkCheck                             └─ IX 甲、乙
  RealmctlLink ── 仅打开独立管理面板，由管理人员登录

用户浏览器 ── 测试站点 HTTPS
代理客户端 ── 前置入口 ── IX ── 落地代理
```

- realmctl 维护设备、SSH 授权清单、配对、端口、规则、引用计数、申请和检测。管理端与业务路径可以完全不同，IX 可以经前置 A 管理，却为前置 B 转发。普通转发机无需安装 Xboard-node。
- NodeInject 维护订阅、用户权限、运营商匹配、优先级策略、主备选择和节点上下架。realmctl 不自动切换主备。一个业务组可以有多条路径，`priority` 是供接入方解释的排序数据。
- NetworkCheck 从 Xboard 后端获取经过筛选的测试点，浏览器只访问测试站点。RealmctlLink 只保存面板地址，禁止在链接、跳转参数或页面注入凭据。
- Xboard 仅持有限定租户的应用令牌或 OAuth 会话。不要保存 SSH 凭据、realmctl 所有者令牌、面板密码或服务器间配对材料。密钥和 Webhook 密钥分别保管，生产与测试各自注册。
- 仅管理端、面板或 Xboard 暂时不可达时，各转发机继续使用本机已生效的配置。转发机自身重启、守护进程重启、端口重配或网络中断仍可能影响已有连接。

## 部署地址

| 用途 | 同机 | 跨机 |
|---|---|---|
| Xboard 服务端调用 | `http://127.0.0.1:8687/api/v1` | `https://api.example.org:9443/api/v1` |
| 管理人员操作 | 临时或常驻面板地址，例如 `https://127.0.0.1:8686` | 独立、访问受限的管理域名或隧道 |
| 设备管理 | realmctl 自行管理 | 已配对的 mTLS、SSH 隧道或反向连接 |

同一物理机上的两个容器也可能位于不同网络命名空间。只有共享回环地址时才可用第一个 URL。跨机由运维按[独立 HTTPS 入口](open-api.md#独立-https-入口)配置，推荐限制来源网段并校验 TLS 主机名与证书链。SDK 的 `origin` 不含 `/api/v1`。**不要将整个 8687 端口反代到公网**，它还提供本机控制功能。

从 v0.5.0 起，管理员可在[服务与登录](console.md#第三方-api)中启停独立入口并管理证书，SSH 密码和私钥也由 realmctl 管理端保存。第三方应用不需要这些管理权限。独立监听器只提供 `/api/v1/`、`/oauth/` 和 OAuth 元数据。禁止将登录、审批或本机 SSH 接口代理给 Xboard。管理端不能接受入站连接时，可选[出站连接器](integration-protocol.md#出站连接器)，其签名密钥不能用作 Bearer。

## 接入准备

1. 管理员按[多机指南](fleet.md)配对所有前置和 IX，授予规划所需的管理权限。先确认每台设备的身份和实际控制角色。只读配对不能被应用授权提升。
2. 默认可直接使用每台服务器的对外地址，所有下一跳和落地目标均直接允许。只有在需要区分多线路地址（如公网入口与内网中转）、配置 NAT 端口映射、设置自动分配端口池或按分组授权时，才需在「服务器管理 → 地球图标 → 高级线路设置」按需设置。地址标识由面板自动生成，有 `business:read` 等相应权限的后端应从 `GET /api/v1/servers/{id}` 的 `business.addresses` 读取实际 ID（未单独登记时为 `@server`），替换以下示例值。本文示例中两台前置机的服务器分组均为 `fronts`，客户端地址标识均为 `main`，地址分别为 `a.example.org`、`b.example.org`，监听池为 20000–29999；IX 的内网地址标识为 `inside`，地址为 `10.22.0.10`，监听池为 30000–30999。以上均为示意，替换为实际值。
3. 在这些服务器上勾选允许第三方使用。若需要 TCP 判断，单独开启授权的入口和逐跳检测。将已有 SSH、管理和固定业务端口加入保留范围。
4. 所有者打开「应用接入 → 新增应用」，选服务密钥，设定有效期并批量选择服务器。只需自助创建和管理本应用的转发时，选[「自主管理」](open-api.md#在面板里分配权限)。需要线路编排时，选「自定义」并勾选「编排线路」，相关读取权限会自动选中。需要限制规则数量、线路数量或按条件审批时，展开「范围与额度」。在「高级设置 · 租户」中区分租户。给审批人员另建账号，选择其管理设备并明确允许审批。或者仅在可信管理端使用下面的命令行授权文件。
5. 将一次性密钥交给 Xboard 后端的密钥管理设施。回调地址、代理日志、异常日志、数据库调试输出、任务序列化和前端响应均不得包含此密钥。

### 三种模式与最小权限

下面是可供 `--grants` 使用的完整混合授权示例。把 `cccc…` 替换为真实 IX 设备 ID。服务器分组在签发时展开，新增成员需显式重新授权。设备离开分组后原分组授权失效。

```json
[
  {
    "server_group": "fronts",
    "mode": "direct", "own_only": true, "max_rules": 500, "max_paths": 500,
    "scopes": ["servers:read","business:read","ports:read","rules:read","targets:read","rules:create","rules:manage_own","paths:read","paths:write","proposals:read","proposals:submit","proposals:cancel","health:read","health:check","events:read"],
    "policies": [{
      "mode": "direct",
      "listen_addresses": ["0.0.0.0"],
      "listen_ports": [{"start":20000,"end":29999}],
      "next_servers": ["cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"],
      "target_ports": [{"start":30000,"end":30999}],
      "protocols": ["tcp","udp"]
    }]
  },
  {
    "server_id": "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
    "mode": "request", "own_only": true, "max_rules": 100, "max_paths": 500,
    "scopes": ["servers:read","business:read","ports:read","rules:read","targets:read","rules:create","rules:manage_own","paths:read","paths:write","proposals:read","proposals:submit","proposals:cancel","health:read","health:check","events:read"],
    "policies": [{
      "mode": "request",
      "listen_addresses": ["0.0.0.0"],
      "listen_ports": [{"start":30000,"end":30999}],
      "target_addresses": ["192.0.2.6"], "target_ports": [{"start":443}],
      "protocols": ["tcp","udp"]
    }]
  }
]
```

```sh
umask 077
./realmctl app grant node-inject --tenant tenant-a --grants ./grants.json \
  --ttl 720h --key-out ./node-inject.key
```

- **申请模式**用上例。任何一跳需要审批，整份申请等待确认。每一跳都要有 `proposals:read` 和 `proposals:submit`。不能先写前置机。
- **直接模式**把 IX 的服务器模式和匹配条件都设为 `direct`。全部获准才可以直接提交。若不允许主动申请，可移除三项 `proposals:*`。可以在同一台服务器按不重叠的端口区间配置多条 direct/request 条件。
- **只读模式**用单独应用，在每个相关服务器上授予 `mode=read` 和最少的读取权限。跨应用只可读取同租户内明确授予的线路，须在每一跳授权相同的 `path_ids`。下例是其中一行，适合 NetworkCheck。没有 `targets:read`、`rules:read` 或 `business:read` 时无须获取真实落地、规则和客户端地址。

```json
{"server_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","mode":"read","path_ids":["0123456789abcdef0123456789abcdef"],"scopes":["servers:read","paths:read","health:read","test-points:read"]}
```

只需流量时附加 `metrics:read`，要规则级明细再给 `rules:read`，配额告警需 `alerts:read`。已有规则 ID 用 `rule_ids` 约束可见范围，`write_ids` 约束可操作的已有规则。单独的 `rules:create` 允许在限定 ID 之外创建，`rules:manage_own` 允许管理本应用创建的规则。`own_only` 进一步约束归属。手工规则即使被复用也不转移所有权。若要复用手工规则，应显式授予其稳定 ID 并允许 `reuse`。无需批量增删改时不要给旧的 `rules:write`。

每行条件各字段同时匹配，多个列表元素为候选项。`actions` 可含 `create/update/delete/toggle/reuse`。有条件但没有任何行匹配时拒绝。禁止、只读优先于申请，申请优先于直接管理。改目标同时校验原值和新值。策略行不能把应用或用户原本没有的权限变出来。仅允许指定中转时使用完整路径意图，避免用裸规则绕过下游监听检查。

## 认证和能力发现

若集成使用永久密钥，请将 `expires_at` 按可空日期处理。`permanent: true` 和 `expires_at: null` 表示凭据没有自动到期时间。仍需处理被暂停或撤销后的认证失败。

每次仅用一个 `Authorization: Bearer <服务应用密钥>`。也可以从[授权码加 PKCE 或设备授权](integration-protocol.md#oauth-代用户授权)获取访问令牌，按返回的授权范围调用。OAuth 同时受注册项、被委托用户和会话范围限制。应用授权确认与审批配置变更是两次独立决定，不能混用。OAuth 客户端部署参阅 [RFC 9700](https://www.rfc-editor.org/rfc/rfc9700.html)。原审批账号、应用或会话失效时，尚未下发的变更需要重新核验。

```sh
# 在持有应用密钥的后端执行。请求头从标准输入交给 curl。
printf 'Authorization: Bearer %s\n' "$(cat ./node-inject.key)" |
  curl -q -fsS --header @- https://api.example.org:9443/api/v1/capabilities
```

1. `GET /capabilities` 读取 `version`、`api_revision`、`features`、`scopes`、`app_id`、`tenant`、`expires_at`。先核对目标实例和租户。按功能名判断支持情况，不要只比较版本字符串。
2. 调用 `GET /servers`，再查所选机器的 `/permissions`、详情和端口。`scopes` 是应用范围的并集，每台机器还要分别校验。
3. `can_read`、`can_create`、`can_update`、`can_delete`、`can_toggle` 表示对应资源的能力。`can_preview`、`can_submit`、`requires_approval`、`denied_reason` 用于渲染按钮和提示。`permissions.actions` 分别给出 `create/update/delete/toggle` 的 `direct`、`request`、`mixed` 或 `deny`。服务器上可能同时存在直接和申请区间。服务器级 `requires_approval` 表示有操作需要审批，以完整预览的 `can_execute`、`can_submit` 和 `requires_approval` 判断本次变更。**收到 403 不等于可以提交申请**。
4. 查询 `/usage` 读取当前应用的实际配额。版本缺少 `paths`、`proposals` 或 `health` 时禁用相应功能，保留旧版只读和原单节点流程。不要自行拼接跨机写入或申请特权。

## 接口索引

下表使用相对于 `/api/v1` 的路径。除所列查询参数外不要追加自定义参数。`GET /api/v1/openapi.yaml` 可下载当前实例的契约。

| 接口 | 用法 |
|---|---|
| `GET /capabilities`、`GET /usage` | 能力、范围、调用和资源余量 |
| `GET /servers`、`GET /servers/{id}`、`GET /servers/{id}/permissions` | 设备目录、业务信息、实际授权 |
| `GET /servers/{id}/ports`、`POST /servers/{id}/ports` | 查看已用端口、检查指定端口或推荐连续端口 |
| `GET /servers/{id}/rules`、`GET /servers/{id}/rules/{rule}` | 查询规则、归属、可见引用与 ETag |
| `POST /servers/{id}/rules`，`PUT/PATCH/DELETE /servers/{id}/rules/{rule}` | 原单规则直接管理 |
| `POST /servers/{id}/changes/preview`、`POST /servers/{id}/changes` | 单设备原批量变更，使用规则集合的 ETag |
| `GET /servers/{id}/metrics`、`GET /alerts` | 授权流量、配额和告警 |
| `GET /paths`、`GET /paths/{id}` | 线路列表和详情 |
| `POST /paths/preview`、`POST /paths`，`PUT/DELETE /paths/{id}` | 线路计划、直接提交、替换或删除 |
| `POST /changes/preview`、`POST /changes` | 统一意图，适用于多机规则或线路 |
| `POST /proposals/preview`、`POST /proposals` | 专门预览申请、强制进入人工审批 |
| `GET /proposals`、`GET /proposals/{id}`、`POST /proposals/{id}/cancel` | 当前授权的申请、详情和取消 |
| `GET /operations/{id}` | 查询异步任务或旧单设备回执 |
| `GET /paths/health`、`GET /paths/{id}/health` | 最近健康样本 |
| `POST /paths/check`、`POST /paths/{id}/check` | 批量或单条调度，仅接受已登记 ID |
| `GET /test-points` | 授权测试点目录 |
| `GET /events`、`GET /stream` | 有限的近期事件、SSE 实时快照 |

分页接口为服务器列表、规则列表、线路、申请、检测结果、测试点和事件。显式传 `?offset=0&limit=25`，按 `has_more` 翻页，每页最多 100。旧服务器和规则列表不传分页参数时维持原行为。线路、申请、检测和事件可附加 URL 编码的 `since`（RFC 3339 时间，严格晚于）。做小幅时间重叠和 ID 去重，全部分页成功后才推进水位。跨页期间集合可能变化，定期分页全量核对删除和授权变化。

## 从设备数据到客户端节点

以下是 `GET /servers/{id}` 的业务字段节选。管理地址不会作为客户端入口自动返回。`client` 仅供客户端使用，`private` 供中转，`public` 可用于两者。`mappings` 表示实际监听端口对外映射的端口。未映射的端口按原值使用。

```json
{
  "id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "name":"前置 A","online":true,"realm_running":true,
  "business":{
    "roles":["前置机"],"group":"fronts","region":"华南","city":"广州","isp":"示例网络",
    "allow_apps":true,
    "addresses":[{"id":"main","kind":"client","host":"a.example.org","mappings":[{"listen_port":20001,"client_port":41001}]}],
    "listen_addresses":["0.0.0.0"],"ports":[{"start":20000,"end":29999}],
    "next_servers":["cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"]
  }
}
```

查询 `POST /servers/{id}/ports` 可发送 `{"listen_addr":"0.0.0.0","tcp":true,"udp":true,"start":20001,"count":3,"step":2}`。改用 `ports:[20001,20002]` 时请去掉 `start/count/step`。返回的 `items` 含 `port`、`available` 和冲突时的 `reason`。`reserved=false` 表示本次检查没有锁定端口。`used` 仅包含有权查看的规则，不能以列表中没出现推断绝对可用。

同一端口可以用在不同机器。单台机器会检查 IP、通配地址和协议覆盖，真实重叠为 `listener_conflict`。即使协议或 IP 互不覆盖，旧版进程管理、防火墙和计量仍以机器内端口号为单位，返回 `exclusive_port` 时也要换端口。

## 批量建立两条共用 IX 的双跳线路

把下列正文保存为后端的 **原始意图**。所有 ID 来自上述接口，`aaaaaaaa…`、`bbbbbbbb…` 分别代表前置 A、B，`cccccccc…` 代表 IX。落地机只需是允许的最终目标。`hops` 只列实际运行转发规则的服务器，按入口到落地的方向排列。

```json
{
  "paths":[
    {
      "action":"create",
      "path":{
        "name":"广州 A → 香港","external_id":"hk01-gz-a","group":"hk01","priority":10,
        "client_address_id":"main","tcp":true,"udp":true,"enabled":true,
        "hops":[
          {"server_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","listen_addr":"0.0.0.0","listen_port":20001},
          {"server_id":"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc","address_id":"inside","listen_addr":"0.0.0.0","listen_port":30001}
        ],
        "target_host":"192.0.2.6","target_port":443
      }
    },
    {
      "action":"create",
      "path":{
        "name":"广州 B → 香港","external_id":"hk01-gz-b","group":"hk01","priority":20,
        "client_address_id":"main","tcp":true,"udp":true,"enabled":true,
        "hops":[
          {"server_id":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","listen_addr":"0.0.0.0","listen_port":20001},
          {"server_id":"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc","address_id":"inside","listen_addr":"0.0.0.0","listen_port":30001}
        ],
        "target_host":"192.0.2.6","target_port":443
      }
    }
  ]
}
```

同一入口批量创建时分别提供稳定的 `external_id`，监听端口从起点按步长递增，或填 `listen_port: 0` 并可选 `start`、`step` 让服务端选空闲端口。固定共用的 IX 建议提供同一个明确端口。单条支持 1–8 跳。校验同时受整批设备数、规则动作数和体积限制。

向 `POST /changes/preview` 发送意图，`Content-Type: application/json`。新意图预览不要求原集合的 ETag。返回 `200` 和强 ETag。按上面的混合授权，在三台设备均无冲突且 IX 尚无对应规则时，响应关键字段如下。

```json
{
  "preview_id":"dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd",
  "requires_approval":true,"can_execute":false,"can_submit":true,"path_count":2,"actions":3,"reused":1,
  "path_ids":["0123456789abcdef0123456789abcdef","fedcba9876543210fedcba9876543210"]
}
```

实际响应还包含 `server_ids`、`steps`、`bindings` 和 `affected_paths`。先显示所有变更前后、共享影响和动作数量。预览只计算计划，不写配置。新建时可能只有 `planned=true`，实际规则 ID 要等回读。不能从预览直接发布订阅。

### 直接执行

1. 已确认 `can_execute=true` 且 `requires_approval=false`。把原始意图、HTTP 方法、提交路径、预览响应、ETag、应用 ID、业务操作 ID 和随机幂等键一起落库。密钥单独取用。
2. 发送 `POST /changes`，正文与预览一致，带以下请求头。`If-Match` 包括原始双引号，`X-Preview-ID` 没有引号。幂等键为 16–100 个 `[A-Za-z0-9._-]` 字符，每次新意图生成独立值。

```http
Authorization: Bearer <后端读取的应用令牌>
Content-Type: application/json
If-Match: "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
X-Preview-ID: dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd
Idempotency-Key: 79af275a-232a-4b1b-8efe-94335086dd9a
```

3. `202 Accepted` 表示已持久化受理。保存 `operation_id`、`status` 和 `Location`。重复提交的响应带 `duplicate=true`。按同一可信源的 `GET /operations/{operation_id}` 查单，第一次可等待 1 秒，之后退避到 5–30 秒。不要把凭据带到任意 Location 地址。
4. 只有 `status=success` 才更新线路绑定。查 `GET /paths/{id}`，检查实际入口、每跳规则 ID、目标与版本。另查健康样本，再按业务策略决定何时下发。转发写入成功不保证代理鉴权、用户网络或 UDP 会话可用。

### 申请审批

1. 仅当全部设备有申请权限且预览返回 `can_submit=true`，才用同一组条件头和正文发送 `POST /proposals`。也可先调 `/proposals/preview` 主动要求人工审阅。即使原计划允许直接执行，提交到申请接口也会等待审批。
2. 保存申请 `id` 和 `operation_id`，两者相同。示例响应节选为 `{"id":"11111111111111111111111111111111","operation_id":"11111111111111111111111111111111","status":"pending","requires_approval":true,"actions":3,"path_count":2,"duplicate":false}`。
3. 展示 `expires_at`、可选 `reserved_until` 和影响范围。轮询 `GET /proposals/{id}` 或接收事件。取消前重新读取申请，用该次 ETag 作为 `If-Match`，向 `POST /proposals/{id}/cancel` 发送空请求或 `{}`。仅限本应用尚待审批的申请。
4. 管理人员在 realmctl 独立面板的「变更审批」核对。第三方没有批准或拒绝接口。OAuth 发起人不得审批自己的委托。批准与执行前重新检查授权、范围、端口、版本及期限。修改内容须按新意图重新预览。
5. `approved` 等待执行，`executing` 正在执行，`success` 按直接流程回读。`rejected/cancelled/expired/conflict/failed` 停止下发，显示 `code` 和可用的 `review_note`。`partial/outcome_unknown/rollback_failed` 需要运维核对，冻结本地自动重试。`rolling_back` 等待补偿，`rolled_back` 回读实际资源，`archived` 表示已人工处理，不代表已恢复旧配置。

### 绑定、迁移和删除

建议唯一键为 `(实例, tenant, app_id, external_id)`，存 `path_id`、`revision`、`client_host`、`client_port`、每跳 `(server_id, rule_id)` 和最后确认的 `operation_id`。机器、分组、规则改名后按 ID 对齐。`external_id` 更新时必须保持原值。下例为 A 线路读回节选。

```json
{
  "id":"0123456789abcdef0123456789abcdef","name":"广州 A → 香港","group":"hk01","priority":10,
  "external_id":"hk01-gz-a","client_host":"a.example.org","client_port":41001,
  "tcp":true,"udp":true,"enabled":true,"status":"enabled",
  "hops":[
    {"server_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","rule_id":"1a2b3c4d","listen_addr":"0.0.0.0","listen_port":20001,"remote_host":"10.22.0.10","remote_port":30001},
    {"server_id":"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc","rule_id":"5e6f7a8b","listen_addr":"0.0.0.0","listen_port":30001,"remote_host":"192.0.2.6","remote_port":443}
  ]
}
```

给客户端下发 `a.example.org:41001`。不要下发 `0.0.0.0`、管理 IP、IX 地址或落地地址。`revision` 是只读资源版本，不能替代提交计划的强 ETag。

- 复用需协议、监听、目标和启用状态一致。希望精确绑定已有规则时在相应 hop 传 `rule_id`。规则详情可返回已授权的 `path_count` 和最多 25 个 `path_ids`，完整引用从分页线路集合重建。
- 更新或迁移用 `{"paths":[{"action":"update","id":"…","path":{…完整新定义…}}]}`。修改共享中转时同时预览所有受影响线路，或分配独立的中转端口。不能按引用数自行删除服务器上的规则。
- 删除一条用 `{"paths":[{"action":"delete","id":"…"}]}`。有其他引用的中转继续运行，只有无引用的线路托管规则可以被清理。`detach` 仅解除绑定，保留转发。独立受管规则和手工规则不会因此转移所有权。
- 以上优先使用统一意图接口。若使用 `PUT /paths/{id}`，先用 `POST /paths/preview` 预览只含一条 update 的意图，实际 PUT 只发送其中的 `path`。DELETE 同理，实际请求无正文。不要在网络超时后换提交路径。
- 非线路规则组可用 `{"rules":[{"server_id":"local","changes":[{"action":"disable","id":"1a2b3c4d"}]}]}` 走同一预览和提交流程。规则与线路不能混装在一个意图中。

## 健康、主备和网络体检

先对照当前线路 `revision`，再看 `sample_id`、`checked_at` 和 `valid_until`。未采样时 ID 为空，时间可能为零值。不同入口测得的结果不能互相替代。`latency_ms` 是本次相关探测耗时，不能当作用户端到落地代理的真实延迟。

| `status` | 解释与建议 |
|---|---|
| `up` | 本次授权的 TCP 链路检测通过。检查协议字段后再决定下发 |
| `degraded` | 失败或恢复尚未达到阈值、探测较慢、防火墙或 HTTPS 检测异常。显示原因，避免一次失败就切换 |
| `down` | 有明确故障证据且达到连续失败阈值。业务侧再结合健康样本、备线和冷却时间决策 |
| `unknown` | 管理链路中断、监听采样缺失或过期。保留上次业务决策并查询新样本 |
| `drift` | 规则、目标、入口映射或绑定变化。停止自动改写，交运维核对 |
| `paused` | 线路或规则停用、流量配额暂停等。不要通过自动重建绕过暂停 |
| `unverified` | 缺少业务探测证据。未具备 UDP 回包验证条件时 `udp=unverified`，TCP 正常也不能证明 UDP 正常 |

通过 `code`、`failed_hop`（第一跳为 1）、`hops`、`entry_tcp`、`end_to_end`、`tcp`、`udp`、`last_success`、`consecutive_failures`、`consecutive_successes` 展示诊断。自动检测默认关闭，默认间隔 300 秒、超时 3000 ms、并发 4，连续 3 次失败和 2 次恢复作为阈值。单次批量触发请求为 `{"path_ids":["0123456789abcdef0123456789abcdef"]}`，最多 50 条。`202` 表示已排队。等待样本 ID 更新，不能用上一次结果充当新检测。服务端只探测管理员许可的已登记目标，接口不能临时指定 URL。共用中转的不同线路可共享短期探测证据。同一条线路累计连续故障或恢复时使用新的探测结果。

NetworkCheck 只选择 `allow_apps=true` 且 `public=true` 的测试点，再按用户有权使用的业务节点过滤。仅输出不透明测试点 ID、展示名称、HTTPS 地址、必要地区信息和流量上限。不要把应用 API 原样代理给浏览器。测试站点部署独立域名，限制 CORS 到已授权页面、禁用凭据、使用 `Cache-Control: no-store`、禁止跳转、限制请求频率和流量。建议默认每个文件 64 KiB，目录声明上限 1 MiB，客户端还要按流式累计字节主动中断。限制每个用户并发和每日预算，移动网络先提示流量消耗。避免将所有点同时测速。已知 SSH 清单地址、管理地址、内网跳点和落地目标不会通过此目录公开。外部 DNS 别名和实际返回内容无法单靠配置确定，公开 URL、DNS 和响应头需由运维检查，目录不代管测试文件。可选的服务端 HTTPS HEAD 探测只允许匹配真实客户端入口主机和端口。

## Webhook、SSE 和补偿同步

使用独立 Webhook 签名密钥。服务密钥、OAuth 密钥、连接器密钥均不能代替。接收端限制请求大小并保留原始字节，验签前不解码、不改换行、不重排字段。消息为 `时间戳 + "." + 投递ID + "." + 原始请求体`，对其计算 HMAC-SHA256，用恒定时间比较 `sha256=` 加小写十六进制值。核对时钟差不超过 300 秒、`id` 与投递 ID 一致、`app_id` 与实例绑定一致，存在 `tenant` 时还要核对租户。

```php
use Realmctl\Client;

$event = Client::verifyDelivery(
    config('realmctl.webhook'),
    (string) $request->header('X-Realmctl-Delivery'),
    (string) $request->header('X-Realmctl-Timestamp'),
    (string) $request->header('X-Realmctl-Signature'),
    $request->getContent()
);
```

签名错误拒绝，成功后按 `(实例, app_id, id)` 唯一约束写入有限期收件表，可靠持久化后返回 2xx。重复投递也返回 2xx。收到 `path.*`、`proposal.*`、`execution.*`、`quota.*`、`grant.expiring` 或 `capacity.warning` 时触发受限刷新。版本是不可排序的摘要，事件旧于已确认状态时以 API 回读为准。

同租户的只读观察应用须在所有跳显式绑定线路 ID 和事件所需范围。它看不到原应用的申请和执行回执。同类同资源事件通常冷却 10 秒，容量告警 10 分钟，授权到期提醒 6 小时。每应用每分钟最多 60 条，近期事件窗口每应用最多 256 条、全局 4096 条，进程重启会变化。Webhook 有独立的有限队列及退避，[签名与重试说明](integration-protocol.md#webhook)列出具体参数。不要依赖严格顺序或完整投递。

- 常态可每 30–60 秒带抖动轮询 `/events` 和 `/paths/health`，有变化再查详情。无 Webhook 的设备变化观测由 `/events` 或 `/stream` 续期约 90 秒，超时后重新同步设备基线。按 `stream_id` 检测服务重启，发生重启或长时间离线后全量同步。
- 可选 `/stream` 发送 `snapshot`，可能包含最近事件。连接断开后有限退避重连，故障期间改用低频轮询。用 `/operations/{id}` 跟踪自己提交的任务，即使没有任何通知。
- 对每个业务组只允许一个主备策略执行者。建议在 Xboard 侧记录最后采用的样本、切换原因和冷却截止时间。终端真实体检只影响对应用户的节点偏好。

## 队列、幂等和异常恢复

以下是默认值。实际以 `/usage` 和管理端配置为准。服务密钥、OAuth 和连接器共享对应应用的限制。

| 资源 | 默认值 |
|---|---|
| 未完成 | 每应用 32、每租户 128、全局 256，合计 32 MiB，按预计回执计入容量，待审 24 小时 |
| 单份 | 50 条线路、128 个规则动作、12 台设备、请求 256 KiB |
| 提交 | 每应用每分钟 10 个权重，突发 5，并发 2，每小时新增 100 份。每 32 个动作或计划跳数折算权重，最低为 1 |
| 预留 | 默认关闭。启用时单应用 64、每台 256、全局 1024，取消、拒绝或过期释放 |
| 历史 | 单应用 1000、全局 5000，30 天或 64 MiB，先达到的限制生效 |
| 恢复 | 结果未知和部分成功受保护。普通历史清理不移除未完成记录和仍有效的幂等保护 |

- `Idempotency-Key` 在应用内绑定操作、资源、标准化内容、预览版本和授权边界。网络超时后优先查单，没有取得操作 ID 时，在有效窗口内以原键、原路径和原内容重试。不能只用落地 IP 作为幂等键。24 小时后先比对实际线路和规则。业务表应长期保留 `external_id` 对应关系。
- 相同的待审批意图可合并，重复请求也要检查返回的任务 ID。未获授权的资源不会因重复提交自动转成申请。换密钥不会恢复已消耗的配额。撤销、收窄授权或换 OAuth 会话后，旧申请和回执可能变为不可见。
- 多机变更从下游开始，逐台回读确认。迁移时先准备新下游，再切换入口，最后移除无引用旧监听。同一设备可能出现两个独立步骤，不能只按 `server_id` 覆盖前一步回执。它不提供跨机器原子事务。遇到断线或管理员并发修改时停止后续步骤。管理端核对原设备回执后才能继续，补偿只能撤销仍保持原结果的变更。已删除规则等不可无损恢复时交由人工处置。

| HTTP / `code` | 接入方行为 |
|---|---|
| 400、413、415、428 | 修正字段、体积、媒体类型和条件头。超限拆批后重新预览，保持共享影响完整 |
| 401 `invalid_token` | 停止使用旧密钥，核对过期、暂停、轮换或授权撤销。OAuth 串行刷新 |
| 403 `approval_required` | 重新核对计划与申请权限，经用户确认才可走申请 |
| 403 其他、404 | 不重试越权操作，检查授权、角色、目标白名单、资源绑定和实例 |
| 409 `routing_loop`、`dependency_cycle` | 检查跨线路的入口、端口映射、中转与落地，调整循环或互相依赖的计划后重新预览 |
| 409 `key_reused` | 键绑定不同意图，查原操作并核对本地请求记录 |
| 409 `listener_conflict`、`exclusive_port`、`port_held`、`shared_rule_in_use`、`configuration_drift` | 重读相关设备与线路，调整计划并重新确认 |
| 412 `stale_preview` 或 `stale_revision` | 丢弃旧预览，显示变化。已提交结果未知时先查单 |
| 429 | 遵守 `Retry-After`，加抖动和重试上限。`pending_limit`、`queue_storage_limit`、`hourly_limit` 等需等待资源释放或取消不需要的待审批申请 |
| 502、503、507 或网络超时 | 保留原幂等键。先查回执及真实配置，资源不足、存储异常或节点失联时告警，禁止盲目重放 |

记录 `X-Request-ID`、`operation_id`、HTTP 状态和 `code` 便于对账。不要记录完整请求头、授权码、应用令牌和未经脱敏的业务内容。

## PHP 与 Laravel 示例

PHP 8.2+ 需要 ext-curl。取用 [Client.php](../sdk/php/Client.php) 和 [PathService.php](../sdk/php/PathService.php)，无需改动 realmctl 服务端。以下示例从服务端配置读入真实设备 ID，按两台入口共享一个 IX 规则编排。

```php
require_once __DIR__ . '/Client.php';
require_once __DIR__ . '/PathService.php';

$api = new \Realmctl\Client(getenv('REALMCTL_APP_KEY'), getenv('REALMCTL_ORIGIN'));
$service = new \Realmctl\PathService($api);
$intent = \Realmctl\PathService::twoHop([
    ['name'=>'广州 A → 香港', 'external_id'=>'hk01-gz-a', 'priority'=>10,
     'server_id'=>getenv('FRONT_A'), 'address_id'=>'main', 'port'=>20001],
    ['name'=>'广州 B → 香港', 'external_id'=>'hk01-gz-b', 'priority'=>20,
     'server_id'=>getenv('FRONT_B'), 'address_id'=>'main', 'port'=>20001],
], getenv('RELAY_ID'), 'inside', 30001, '192.0.2.6', 443, 'hk01');
$bundle = $service->prepare($intent);
// 展示完整预览，用户确认后将 bundle 持久化。提交和重试均从可信数据库取出同一份。
$job = $service->submit($bundle);
$latest = $service->status($job['operation_id']);
```

Laravel 可将 `Realmctl\` 命名空间映射至放置上述 PHP 文件的目录，并注册 [LaravelServiceProvider](../sdk/php/LaravelServiceProvider.php)。复制[配置样例](../sdk/php/realmctl.php)到应用的 `config/realmctl.php`，在部署环境提供 `REALMCTL_ORIGIN`、`REALMCTL_APP_KEY` 和独立的 `REALMCTL_WEBHOOK_SECRET`。私有 CA 可配置 `REALMCTL_CA_FILE`。遵循 [Laravel 配置缓存说明](https://laravel.com/docs/12.x/configuration)把 `env()` 限于配置文件，服务使用[按请求或作业作用域的容器绑定](https://laravel.com/docs/12.x/container)。轮换后更新配置缓存，并让长期运行的工作进程加载新配置。

```php
// 作业仅携带数据库记录 ID。handle 由服务容器注入客户端。
public function handle(\Realmctl\PathService $service): void
{
    $row = $this->repository()->loadConfirmedIntent($this->intentId);
    $job = $service->submit($row->bundle);
    $this->repository()->saveOperation($row->id, $job['operation_id'], $job['status']);
}
```

`repository()` 为业务侧示意，请实现租户复核、并发抢占和持久化。将提交作业放到本地事务提交之后。重试读取原 bundle，禁止把密钥或整个 Client 序列化进任务。`Realmctl\Problem` 可取 `status`、`reason`、`requestId`、`operationId`、`retryAfter`。先在隔离实例运行[完整接入测试](../internal/api/testdata/integrations/README.md)，再评估切换旧管理服务。旧应用仍可用原有 v1 接口，升级前建立的手工规则不会被自动认领。

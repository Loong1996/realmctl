# 第三方接入指南

运维平台、机器人和脚本可以直接管理 realmctl。**只需在管理端 A 上运行 `serve`**，不需要常开 realmctl 面板。客户端或浏览器通过自己的后端访问 A。A 沿用已有的直连、SSH 隧道或反向连接与 B 通信。

[OpenAPI 3.1.1](../internal/web/openapi.yaml) · [Python、TypeScript 与 PHP 客户端](../sdk/README.md) · [OAuth、Webhook 和出站连接器协议](integration-protocol.md) · [多机管理](fleet.md)

![应用管理](images/apps-overview.webp)

[线路管理与变更审批](paths.md) · [完整双跳集成示例](xboard-integration.md) · [v0.4.0 升级与恢复](releases/v0.4.0-upgrade.md)

## 先选接入方式

「第三方 API」配置外部程序用什么网络入口访问管理端。「应用接入」配置每个程序的凭据、授权范围和期限。只使用自带面板或 SSH 管理时，无需设置这两项。本机后端可通过回环地址调用 API，无需新增对外监听。

| 场景 | 在 A 创建什么 | 第三方需要持有什么 |
| --- | --- | --- |
| 本机脚本或自托管面板 | 服务密钥 | 独立密钥 `rci_…` |
| SaaS 代用户操作，可访问 A | OAuth 客户端 | 仅后端保存客户端密钥。用户确认后取得短期 `rca_…` 令牌 |
| A 在内网，第三方无法主动访问 A | 出站连接器 | 固定的 HTTPS 接收地址和独立签名密钥 |
| 节点离线、恢复、告警或规则变动时接收通知 | 为服务密钥订阅 Webhook | 单独的 Webhook 验签密钥 |

A 可同时接入多个应用。B 仍独立决定是否授权 A。C 也管理 B 时，B 撤销 A 不影响 C。授权不会沿管理关系继续传递。业务流量依照转发规则到下一跳，既无需经过第三方，也不会因为接入应用自动开放端口。

本机用 `./realmctl app help` 检查功能是否已安装。使用配对节点时建议两端都更新。旧被控端若支持读取快照仍可查看，缺少条件写入事务时显示为只读，写入返回 `409 upgrade_required`。SSH 重配不会自动替换旧程序。

## 三分钟接入一个只读应用

进入包含新版可执行文件的目录，使用可以访问该实例数据目录的系统用户。已启动服务时，无需再启动第二个 `serve`。

```sh
./realmctl app grant dashboard \
  --server local \
  --scope servers:read,rules:read,events:read,metrics:read,alerts:read \
  --ttl 720h --key-out ./dashboard.key
./realmctl app list
```

`--key-out` 只创建新文件，权限为 `0600`，已有同名文件会停止操作。省略它时密钥只在终端输出一次。不要把密钥放进仓库、网页、请求地址或日志。请把文件安全交给对应的服务进程。若用 `--data` 或 `REALMCTL_DATA`，确保 CLI 指向运行中的同一实例。

在同一台机器上验证。下方用标准输入传递请求头，避免令牌出现在 curl 参数中。

```sh
printf 'Authorization: Bearer %s\n' "$(cat ./dashboard.key)" |
  curl -q --noproxy '*' -fsS --header @- http://127.0.0.1:8687/api/v1/servers
```

在源码目录也可执行以下任一示例。将文件名换成刚才保存密钥的路径。

```sh
python3 sdk/python/example.py --key-file ./dashboard.key --server local --snapshot
node sdk/typescript/example.ts ./dashboard.key
```

## 在面板里分配权限

从侧栏或设置进入「应用接入」。只有本机所有者可以注册应用。普通账号可在「我的授权」核对和断开本人的 OAuth 会话。SSH 安装、配对、账号、授权管理、完整配置、白名单和任意命令均不向应用开放。

要**用同一套权限管理多台服务器**，在「新增应用」里填名称，选择接入方式、有效期和权限预设。在「服务器与规则」勾选机器，也可以按分组或名称筛选后点「全选匹配」。只读节点不会被选进可写的预设。分组用于选择当前列表，日后加入该组的机器不会自动获得授权。

| 权限预设 | 应用可以做什么 |
|---|---|
| 仅监控（默认） | 看在线状态、流量、实时状态和告警。看不到规则和转发目标 |
| 只读管理 | 在监控基础上查看规则，隐藏转发目标 |
| 启停管理 | 查看、启用和停用规则。隐藏转发目标，不能增删或改目标 |
| 自主管理 | 创建规则，只查看和管理本应用创建的规则，能看到这些规则的目标 |
| 完整管理 | 所选服务器上的全部 22 项第三方 API 权限，包括规则、业务资料、端口、线路、申请、健康检测和测试点 |
| 自定义 | 直接勾选平铺的权限清单，也可以点「全选」后取消不需要的项。「清空」只保留必选的服务器状态 |

**完整管理和自定义全选**从当前核心读取同一份权限清单，都会授予全部第三方 API 权限。它们仍受所选服务器、配对权限、业务资料、租户、归属、指定规则和 OAuth 授权范围约束。SSH 登录、安装、账号、应用授权及审批决定只在管理端操作。

勾选「编排线路」会自动勾选「查看线路」「查看目标地址」和「查看规则」。取消上游权限时，依赖它的操作也会取消。比如取消「删除规则」，面板会一并取消仍允许删除的「增删改规则」和「管理自建规则」。自定义的额度、归属和匹配条件放在「范围与额度」里。

需要审批时，打开 **操作需要审批**。完整管理下，开关只改变规则和线路变更的执行方式，仍保留 22 项权限。应用需通过[申请流程](integration-protocol.md)提交变更，直接调用写接口会返回 `approval_required`。开启此选项不会授予应用审批权。

### 升级已有应用

v0.9.0 的「完整管理」只有规则管理和监控等权限，升级后按原权限显示为「自定义」，原密钥继续生效。要给其中一台增加全部 API 权限，进入「应用接入 → 应用详情 → 编辑权限」，点该服务器右侧「调整」，选「完整管理」并应用到此服务器。核对目标、规则范围与审批要求后再保存。需要统一替换多台服务器的单独配置时，按下文的批量替换步骤操作。

[完整管理](images/apps-full.webp) · [自定义清单](images/apps-custom.webp) · [手机自定义清单](images/apps-custom-mobile.webp)

### 批量指定规则

比如让值班机器人查看所选机器的规则，只能启停监听 443 和 22001–22099 的规则，同时隐藏目标地址。

1. 选「服务密钥」和「启停管理」，勾选所需服务器。
2. 展开「批量指定规则」，输入 `443,22001-22099`。选择「全部可见，仅操作匹配规则」。如需隐藏其他规则，选「仅显示匹配规则」。也可输入规则名称或目标主机搜索。
3. 某台机器有例外时，点它右侧的「调整」。将可见范围或可操作范围设为「指定规则」，筛选后点「全部匹配可见」或「全部匹配可操作」。可以重复筛选和追加，清除匹配项会保留其他选择。
4. 点「创建应用」，在确认页展开「权限明细」和「核对指定规则」。核对每台的规则、目标限制和审批方式，再确认并保存密钥。

**范围如何生效**。留空时范围包含将来新增的符合条件的规则。填写筛选条件后按服务器分别保存当前匹配的规则 ID，后续新增的同端口规则不会自动加入指定列表。任一待匹配的节点不可读、零匹配或匹配超过 256 条时，整批不会提交。每个应用最多 128 台服务器。面板新建或调整这类指定范围时，会限制新增和越界操作。即使选择全部权限，应用以前创建的规则也须遵守该范围。未修改的旧授权保持原有行为。

**可以转发到哪里**。已登记的业务资料仍限制允许的监听端口、协议、目标和下一跳。未登记时，可写预设默认按现有规则的目标地址、目标端口和协议组合授权。要给空机器开通自助转发或指定新目标，可展开「限定转发目标」，一次粘贴 `app.example.org:443, 192.0.2.8:8080, [2001:db8::5]:8443`。显式填写的每个目标均允许 TCP 和 UDP，需要单一协议请在业务资料或自定义匹配条件中限制。全选权限后，空机器可以先保存授权，未配置可用目标时不能写入规则。

**编辑已有应用**。升级保留原密钥和权限。单独设置的机器保留各自的范围，新增授权或修改上方预设不会覆盖它们。确实需要批量替换时展开「统一设置权限或新增授权」，选好预设后点「同步统一预设」，核对替换提示并保存。保存权限会清空旧的待发事件，并使原 OAuth 会话失效。

[权限预设与多机选择](images/apps-grant.webp) · [批量指定监听端口](images/apps-bulk.webp) · [手机上调整单台规则](images/apps-ports-mobile.webp)

### 命令行授权

`local` 代表当前管理端，其他节点用 `./realmctl --json peer list` 中的完整 ID。规则 ID 由规则列表返回。将下例变量换成实际值。

```sh
./realmctl app grant oncall --server "$B_ID" \
  --scope servers:read,rules:read,rules:toggle \
  --write "$RULE_ID" --ttl 168h --key-out ./oncall.key
```

`--rules` 限制看到的规则，`--write` 限制可修改的规则，多个 ID 用逗号隔开。省略范围表示全部可见或全部可操作，包含未来新增的规则。仅指定规则时不会授予新建权限。在命令行授权文件中另授 `rules:create` 可在指定现有规则的同时创建符合条件的新规则。要让指定范围对创建和管理自建规则也生效，在该授权对象里同时设置 `"listed_only": true` 和非空的 `rule_ids` 或 `write_ids`。旧版核心无法识别此限制，回退前请恢复对应版本的数据备份。对只允许查看或启停的指定规则，授权还会关联规则内容。更换下一跳、监听端口、来源策略或其他关键定义后，需在应用详情中重新核对授权。

不同节点可使用完全不同的权限。下例在 A 仅看状态，在 B 查看全部规则并只启停一条。将 ID 替换为实际值，在授权文件中删除用不到的字段。不要传空的规则数组。

```json
[
  {"server_id":"local","scopes":["servers:read"]},
  {
    "server_id":"<B 的完整节点 ID>",
    "scopes":["servers:read","rules:read","rules:toggle"],
    "write_ids":["<B 的规则 ID>"]
  }
]
```

```sh
./realmctl app grant oncall --grants ./grants.json --key-out ./bot.key
./realmctl app update "$APP_ID" --grants ./grants.json --ttl 720h
./realmctl app audit "$APP_ID"
./realmctl app pause "$APP_ID"
./realmctl app resume "$APP_ID"
./realmctl app rotate "$APP_ID" --key-out ./bot-next.key
./realmctl app revoke "$APP_ID"
```

以上为独立操作示例。更新授权会替换整组节点权限或调整有效期，清理旧待发事件与 OAuth 授权。轮换后旧应用密钥立即失效。Webhook 和应用使用不同密钥，修改订阅会签发新 Webhook 密钥。撤销应用不删除已有转发。

## 应用有效期

- 新建应用时，在「应用接入 → 新增应用 → 有效期」选择「永久有效」。默认值仍为 30 天。
- 已有应用在「应用详情 → 编辑权限」里调整。未到期的限时应用默认保留原到期时间，永久应用默认保持永久。也可以改回 7 天等限时选项。
- 只有明确选择永久才取消到期时间。应用仍可暂停、恢复、轮换或撤销。永久 OAuth 客户端签发的访问令牌最长 10 分钟，刷新令牌最长 30 天。出站连接器的单条任务和审批申请仍有自己的截止时间。

命令行示例中的 `APP_ID` 来自 `./realmctl app list`。新建时 `--ttl permanent` 与 `--permanent` 等效。限时时长使用 Go 时长格式，支持 `h` 和 `m`，必须大于零且不超过 366 天。

```sh
./realmctl app grant monitor --scope servers:read --permanent --key-out ./monitor.key
./realmctl app update "$APP_ID" --permanent
./realmctl app update "$APP_ID" --ttl 168h
```

更新权限或有效期后，已有 OAuth 会话需要重新授权。永久密钥请按最小权限签发并妥善保管。接入程序读取 [`GET /capabilities`](integration-protocol.md#资源与发现) 时应支持 `expires_at` 为 `null`。仅本机所有者能管理这些凭据。

## 授权范围

| 能力 | 允许操作 | 依赖 |
| --- | --- | --- |
| `servers:read` | 查看授权节点名称、在线和进程状态 | 所有授权都需要 |
| `rules:read` | 读取名称、端口、协议、启用状态和可用按钮 | 节点状态 |
| `targets:read` | 查看监听地址和下一跳 | 读取规则 |
| `rules:toggle` | 单条或批量启停 | 读取规则 |
| `rules:write` | 新增、替换、删除和批量编辑 | 读取规则、目标和启停 |
| `metrics:read` | 读取整机收发量和速率。另有规则读取权时包含获准的双侧计量和暂停状态 | 节点状态 |
| `alerts:read` | 读取告警摘要。满足[完整规则授权](integration-protocol.md#流量和配额)时可结合计量权限读取配额 | 节点状态 |
| `events:read` | 订阅实时快照或配置事件通知 | 节点状态 |
| `rules:create`、`rules:update` | 在资源范围内分别授予创建或修改 | 规则与目标读取 |
| `rules:delete` | 删除获准规则 | 读取规则 |
| `rules:manage_own` | 启停、修改和删除本应用自建规则 | 规则与目标读取 |
| `business:read`、`ports:read` | 分别允许业务资料与端口池查询 | 节点状态 |
| `paths:read`、`paths:write` | 读取与编排线路 | 编排另需线路、规则、目标读取及每个动作的权限 |
| `proposals:read`、`proposals:submit`、`proposals:cancel` | 查申请、提交和取消 | 提交、取消都需申请读取，提交还需相应操作权限 |
| `health:read`、`health:check` | 查样本、触发已授权检测 | 线路读取，检测另需健康读取 |
| `test-points:read` | 读取已允许应用访问的测试点 | 线路读取 |

系统按节点分别核验应用授权、用户权限和被控端授予 A 的权限。`can_create`、`can_toggle`、`can_edit` 可用于控制按钮。服务器和规则的 `permissions.actions` 分别列出创建、更新、删除、启停的判断结果。`direct` 允许直接执行，`request` 需要审批，`deny` 表示拒绝。同时有直接和申请的范围显示 `mixed`，必须以具体预览为准。整条线路或整批规则预览会给出 `can_execute`、`can_submit` 和 `requires_approval`。修改目标和启停状态要同时满足两项授权。审批和实际写入前会再次核验。

原来未设置模式的 `rules:write` 和指定规则的启停权限继续有效。需要让第三方编排线路时，请在「服务器管理 → 地球图标 → 高级线路设置」登记业务资料，启用应用访问并指定下一跳与落地端点。本机所有者的快捷建线不会扩大第三方授权。对新模式仅勾选操作权限、又未登记业务资料或明确匹配目标时，服务端会拒绝该写入。不要为规避配置检查而放宽旧授权。

### 应用范围与暂停

`grant --grants` 和 `update --grants` 接受[按整行匹配的条件和分组示例](xboard-integration.md#三种模式与最小权限)。省略 `mode` 的旧授权沿用原权限，绝不会因升级自动得到新 scope。新的应用请显式选择 `read`、`request` 或 `direct`。旧的无限制 `rules:write` 权限很大，先核对现有应用，再启用第三方写入。仅限定已有 ID 时，另行授予 `rules:create` 可在获准条件下新建。

暂停、修改授权及轮换会终止旧 OAuth 会话、清除旧待发事件并使原授权版本失效。怀疑泄露时先暂停，再核对队列和已生效配置，轮换后确认接入方安全再恢复。`app approve` 和 `app deny` 只处理 **OAuth 授权码**，变更申请由独立面板审批。

## 跨机接入

默认不会新增监听。`127.0.0.1:8687` 还为本机 CLI 和面板提供管理接口，**不要将 8687 整体转发到公网**。跨机有以下做法。

### 独立 HTTPS 入口

在管理机打开「设置 → 第三方 API」，选择「直接对外访问」。v0.8.0 起只填域名或 IP 和端口即可自动生成证书。**启用后客户端要先信任本地 CA**。需要系统直接信任时选择 Let’s Encrypt，或在「自定义证书」中指定现有文件。详见[直连证书](console.md#直连证书)。

![自动生成 API 证书与调用地址预览，隔离环境](images/console-api.webp)

### 使用本地 CA

在管理机执行以下命令，`--origin` 填调用方实际访问的地址。若需限制绑定范围，把 `0.0.0.0` 换成本机具体 IP，并在防火墙中限制来源。

```sh
sudo ./realmctl api enable --listen 0.0.0.0:9443 --origin https://api.example.org:9443 --tls auto
sudo ./realmctl api status
sudo ./realmctl api ca > realmctl-api-ca.pem
```

`api ca` 只导出公开 CA。`api cert` 导出当前服务证书。服务证书会轮换，长期信任请使用 CA。可从面板的「证书详情与指纹」或可信终端核对 CA 的 SHA-256 指纹。**不要分发管理机 `data/api-tls/` 里的私钥文件。**

将公开 CA 传给可信调用方，在其主机验证连接。这里读取公开的接口定义，无需发送应用密钥。

```sh
openssl x509 -in realmctl-api-ca.pem -noout -fingerprint -sha256
curl --cacert realmctl-api-ca.pem -fsS https://api.example.org:9443/api/v1/openapi.yaml -o realmctl-v1.yaml
```

调用方应保留证书链和域名校验。[SDK 配置](../sdk/README.md#使用-realmctl-自动生成的-ca)与 [curl 校验说明](https://curl.se/docs/sslcerts.html)提供了按调用方配置 CA 的方法。

### 申请公开可信证书

使用 Let’s Encrypt 前，请阅读[订户协议](https://letsencrypt.org/repository/)。同意协议并确认域名或公网 IP 可通过 [HTTP-01](https://letsencrypt.org/docs/challenge-types/) 到达管理机的 TCP 80 后，再运行下面的命令。TCP 80 需在每次续期时可用，不能同时作为 API 监听端口。

```sh
sudo ./realmctl api enable --listen 0.0.0.0:9443 --origin https://api.example.org:9443 --tls acme --accept-terms
sudo ./realmctl api status
```

首次申请在后台完成，`api status` 显示进度、结果和重试提示。提交申请后请等待确认签发。可用 `sudo ./realmctl api cancel` 取消正在等待的申请。核心服务未运行时，命令只保存配置，签发在服务启动后开始。前台启动参数为 `--api-tls auto` 或 `--api-tls acme --api-accept-terms`，与 `--api-cert` 及 `--api-key` 互斥。

### 使用自定义证书或同机反向代理

若面板已配置证书文件，且证书覆盖 API 域名，可在自定义模式点「使用面板证书路径」。使用同机 HTTPS 代理时选择「反向代理」，复制显示的 HTTP 上游地址给代理。选择「仅本机」并确认可停用独立入口。自定义监听 IP 和端口映射收在「高级设置」。详见[三种访问方式](console.md#第三方-api)。

```sh
sudo ./realmctl api enable --listen 10.0.0.5:9443 --origin https://api.example.org:9443 \
  --cert /etc/realmctl/fullchain.pem --key /etc/realmctl/privkey.pem
sudo ./realmctl api status
```

使用 `sudo ./realmctl api disable` 关闭独立入口，`sudo ./realmctl api enable` 沿用上次配置。配置变更会中断独立 API 连接。客户端应重新连接，并在对外源改变后核对 OAuth 授权。详见[管理面板说明](console.md#第三方-api)。

以下例子适用于前台启动。对外地址必须使用 HTTPS，使用客户端信任的证书。绑定地址和防火墙规则由运维人员自行选择。请只允许确有需要的来源访问。

```sh
./realmctl serve --api-listen 10.0.0.5:9443 \
  --api-origin https://api.example.org:9443 \
  --api-cert /etc/realmctl/fullchain.pem \
  --api-key /etc/realmctl/privkey.pem
```

systemd 服务可在数据目录新建 `api-listener.json`，由服务用户所有并限制写权限。手动编辑文件后请在维护窗口重启 `realmctl.service`。面板或 CLI 停用接口后，文件转存至 `api-listener.disabled.json`。已指定接口启动参数时，使用命令行中完整的一组配置，此时禁止在线改写。更新证书后，使用持久化配置的实例可在面板重新应用，也可执行 `api enable` 重新加载。

```json
{
  "listen": "10.0.0.5:9443",
  "origin": "https://api.example.org:9443",
  "cert": "/etc/realmctl/fullchain.pem",
  "key": "/etc/realmctl/privkey.pem"
}
```

独立入口只提供 `/api/v1/`、`/oauth/` 和 `/.well-known/oauth-authorization-server`。它和 Web 面板、服务器间的 mTLS 分开运行。若已有 HTTPS 反向代理，可将独立入口监听于 `127.0.0.1:9443`，省略证书和私钥，在代理处终止 TLS，`origin` 填外部 HTTPS 源。代理应关闭 SSE 缓冲，避免记录查询中的授权信息，并保留条件头和身份头。

非回环监听必须使用 HTTPS。手写配置时，自动生成请指定 `"tls_mode": "auto"`，申请可信证书请在同意协议后指定 `"tls_mode": "acme"` 和 `"accept_terms": true`，两种方式都应省略文件路径。端口冲突或文件无效时，面板会拒绝新配置。启动时若持久化配置无效，核心服务会暂停该独立入口并报告异常。显式传入无效的 `serve --api-*` 参数时启动失败。取消命令行参数和配置文件后重启即可恢复默认模式。管理端也不能被主动访问时，可用[出站连接器](integration-protocol.md#出站连接器)。

## 安全与运行

服务应用仅使用独立应用密钥。授权按服务器、操作和规则逐项检查。`v1` 拒绝重复 Authorization 和混用本机控制凭据。每个直接来源每分钟超过 60 次凭据错误后，后续无效请求会收到 429。合法应用的限额仍按应用计算。详见[部署边界与日志保留](operations.md#api-与面板)。

## 数据与审计

- `data/integrations.json` 存应用、令牌摘要、授权流程、回执和队列。Webhook 与出站连接器需要共享签名密钥，该文件包含可用的签名秘密，按私钥保护。服务令牌、OAuth 客户端密钥、访问令牌、刷新令牌不以明文持久化。
- `data/app-audit.jsonl` 保留可追踪到应用的请求与管理动作，包含请求 ID、身份、目标、结果和耗时。约 2 MiB 时轮换，另保留一份 `.1`。接口不会向应用返回审计全文。需要长期留存时由运维侧收集和保护这些文件。
- 目标机在 `state.json` 中与配置一起保存短期写入回执。应用授权、签名密钥及回执不进入可迁移配置、历史备份和配置版本计算。第三方编辑沿用原有变更历史。回退不支持这些字段的旧程序前先完整备份数据目录。

开发者的请求路径、并发写入、错误处理及签名算法见[协议说明](integration-protocol.md)。

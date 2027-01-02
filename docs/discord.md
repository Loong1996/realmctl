# Discord 私聊查询与管理员草稿

新版站外订阅、签名公告、接收切换和多端登录见[消息与私聊授权](message-delivery.md)。

HopAxis 接受 Discord 签名的 HTTP Interaction，同步返回结果。基础查询无需 Bot Token。控制器不连接 Discord 网关，不执行用户输入的脚本。此绑定独立于第三方登录、Telegram 和告警通知。登录、主动推送和规则办理须另行授权。

## 启用

1. 在 Discord Developer Portal 的应用常规信息中复制 Application ID 和 Public Key。打开「系统运维 → 私聊与助手权限 → Discord → 接入凭据」，填写应用 ID、64 位十六进制公钥和可选的管理员账号 ID。勾选「允许接收 Discord 交互」并用主管理员身份复核保存。这里需要公钥，不能填写 Client Secret。
2. 将应用的 **Interactions Endpoint URL** 设为 `https://你的域名/api/v2/bots/discord`，使用受信任的 HTTPS 证书。反向代理只需对外开放这个 POST 路径，保持请求体字节及签名头原样，禁用请求体日志和缓存。校准系统时钟。
3. 用应用运维方的命令注册流程逐项创建以下全局斜杠命令。全局命令创建接口是 `POST /applications/{application.id}/commands`。每个 JSON 对象单独提交，启用支持机器人私聊的安装方式并让使用者能与应用机器人私聊。控制器不会自动注册命令。

需要私聊发送、客户提醒或网页登录时，在同一配置中填写 Bot Token 并勾选「允许使用机器人令牌」。登录链接另需在「设置门户地址」指定公开的 HTTPS 根地址。只保存凭据不会联系 Discord。用户服务、管理员动作、登录和投递还需要在对应业务页授权。新增和修改网页配置即时生效，无须改环境变量或重启。

更换应用 ID、公钥或管理员身份时重新输入密钥，不能把已保留的密钥转交到另一身份。更换应用后原授权可能暂停，原账号绑定与应用 ID 关联，请在新应用重新绑定。网页设置会整体替代本通道的环境配置，清除网页设置后恢复原部署的配置。原来通过系统环境接入的站点仍可使用以下变量。

| 控制器环境变量 | 要求 |
| --- | --- |
| `HOPAXIS_DISCORD_APPLICATION_ID` | 必填，十进制应用 ID |
| `HOPAXIS_DISCORD_PUBLIC_KEY` | 必填，64 位十六进制 Ed25519 公钥 |
| `HOPAXIS_DISCORD_ADMIN_ID` | 可选，单个十进制 Discord 用户 ID。仅此 ID 的 `/status` 可查看节点总数、在线、离线及异常数量等汇总 |

```json
{"name":"bind","description":"绑定本人 HopAxis 账户","type":1,"contexts":[1],"options":[{"name":"code","description":"用户中心一次性绑定码","type":3,"required":true}]}
```

```json
{"name":"status","description":"查看机器人和绑定状态","type":1,"contexts":[1]}
```

```json
{"name":"traffic","description":"查看本人本月入口用量","type":1,"contexts":[1]}
```

```json
{"name":"plan","description":"查看本人套餐和到期时间","type":1,"contexts":[1]}
```

```json
{"name":"tickets","description":"查看本人最近的工单进度","type":1,"contexts":[1]}
```

必填配置缺失时 Interaction 路由不注册。移除管理员 ID 并重启即可撤销汇总和草稿访问。群角色、用户名、服务器管理员标记和门户绑定均不能授予此权限。管理员查询个人信息时也必须绑定自己的账户。

## 管理员私聊草稿

此功能默认关闭。先启用「个人机器人」及其依赖的「用户与套餐」，另行启用「运维助手」。保留前述签名校验，配置单个 `HOPAXIS_DISCORD_ADMIN_ID` 并重启控制器，在「私聊与助手权限 → Discord」允许该管理员生成线路草稿。`HOPAXIS_DISCORD_ADMIN_ALLOW_DRAFTS=0` 仍可在本机禁止。按上文命令注册流程增加下面的独立命令。`/plan` 仍用于查询本人套餐。

```json
{"name":"draft","description":"拟定一条普通线路的变更，需网页管理员审核","type":1,"contexts":[1],"options":[{"name":"change","description":"用中文描述一项变更，请勿输入地址或密钥","type":3,"required":true,"max_length":320}]}
```

指定管理员与机器人一对一私聊选择 `/draft`，将 `线路 #s1 限速改为 50 Mbps` 填入 `change`，按实际线路替换 ID。仅接受[一条普通线路的中文变更](assistant.md)。消息平台能看到原文，禁止在聊天中填写密码或凭据。门户绑定和 Discord 角色不授予草稿权限。

控制器只回复草稿短编号和审核提示。登录控制台，在「AI 运维助手 → 最近计划」核对 Discord 来源和编号，选择「恢复并预览」，再审核提交或放弃。机器人不能确认或执行计划。草稿与查询共用签名时限、去重和限流。若没有收到回复，请先在网页核对最近计划。移除开关并重启可停止接收新草稿，已有草稿仍可在网页放弃。

## 绑定与解除

在用户中心打开 **Discord**，核对应用 ID，点击 **生成绑定码**。输入当前登录密码，若已启用两步验证，再输入新的动态码或未用过的恢复码。在与该机器人一对一私聊中选择 `/bind`，将绑定码填入 `code`，随后回到门户刷新状态并核对用户 ID 尾号。

绑定码仅显示一次，5 分钟有效。持码人可以访问查询结果。不要在服务器、群聊或工单中粘贴，也不要把门户密码或动态码交给机器人。重新生成会使旧码失效。每个账户只能绑定一个 Discord 用户，换绑前先在原账户解除。撤销或解除后立即停止相关访问，停用机器人后仍可在门户解除。更换应用 ID 后请解除原绑定并重新绑定。

- `/traffic` 按 UTC 自然月显示仍有效且服务归属匹配的订阅入口上传、下载已报量。未上报部分未计入。
- `/plan` 返回套餐简称、有效状态和 UTC 到期时间。`/tickets` 遵守工单开关，只给出工单号前缀、状态和更新时间，省略主题和正文。每次最多展示 8 项，完整记录请在门户查看。
- 不接受指定账户、工单 ID、节点或其他查询参数。已禁用账户无法查询。所有命令限 `BOT_DM`，群聊或服务器调用只收到私聊提示。回复设置 `flags=64`，禁用提及解析。

## 接口和验证

门户 `GET /api/v2/portal/discord` 返回当前会话账户、是否启用、应用 ID、绑定状态、尾号及待用码到期时间。`POST` 同一路径要求 JSON 字段 `account`、`action`（`issue` 或 `unlink`）、`password`、`code`（两步验证证明，未启用时可省略）。账户字段用于防止标签页切换造成误操作。只有成功签发时响应才包含明文绑定码 `code`。绑定记录与短期回执保存在独立 KV 中，用户 ID 和绑定码以摘要匹配，另存用户 ID 尾号。轮换、绑定及解除写入审计。

按照 [Discord Interaction 验证说明](https://docs.discord.com/developers/interactions/overview) 使用 `X-Signature-Ed25519` 校验 `X-Signature-Timestamp` 与原始请求体的拼接。签名错误返回 401，合法 PING 返回 JSON `{"type":1}`。本机仅接受过去 120 秒至未来 10 秒内的签名，按交互 ID 去重 150 秒，每名用户每分钟最多 15 次，回执上限 1024 项，满额拒绝新请求。应在 [Discord 初次响应时限](https://docs.discord.com/developers/interactions/receiving-and-responding) 3 秒内完成，控制器为交互处理预留约 2.2 秒。命令配置见 [Application Commands](https://docs.discord.com/developers/interactions/application-commands)。

本机测试使用临时 SQLite、临时 Ed25519 密钥和本地 TLS 测试服务，无需 Discord 账户或网络投递。

```sh
GOPROXY=off go test -mod=readonly ./internal/control -run '^(TestDiscord|TestAssistantBot)' -count=1
node --check internal/dashboard/assets/discord-portal.js
```

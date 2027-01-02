# 私聊业务、分步操作、首页与线路地图

使用本地集成开发包，先在「应用中心」启用依赖。缺少本机凭据时相关授权不可选。以下控制器接口均以 `/api/v2` 为前缀。

## D01　两个私聊入口

管理员在「系统运维 → 私聊与助手权限」分别查看 Telegram 和 Discord。启用用户与套餐以及机器人应用。原来的只读配置与私聊草稿仍保留，个人绑定不可跨平台沿用。通道开关、本人写入、一次性登录、管理员操作、更新确认、异常通知与助手分别授权。网页修改授权需核对密码与已启用的动态码。`GET/POST /bots/control` 返回能力和策略，不提供令牌。

| 所需功能 | 控制器本机配置 |
|---|---|
| [Telegram](telegram.md) | 个人通道使用 `HOPAXIS_TELEGRAM_USER_WEBHOOK_SECRET_FILE`，与原管理员通道密钥分开。接收地址 `POST /api/v2/bots/telegram`。 |
| [Discord](discord.md) | `HOPAXIS_DISCORD_APPLICATION_ID`、`HOPAXIS_DISCORD_PUBLIC_KEY`。用应用公钥核验签名，接收地址 `POST /api/v2/bots/discord`。私聊斜杠命令 `hx`、`ops`、`ai` 由应用所有者登记，余下内容放在 `command` 中。 |
| 个人写入 | 在「私聊与助手权限」明确勾选个人服务及本人规则变更。已有 `HOPAXIS_TELEGRAM_USER_ALLOW_WRITES=0` 或 `HOPAXIS_DISCORD_USER_ALLOW_WRITES=0` 仍会拒绝。服务器会按账户、平台绑定代次和本次授权重新检查。 |
| 主动发送 | 分别指定 `HOPAXIS_TELEGRAM_BOT_TOKEN_FILE`、`HOPAXIS_DISCORD_BOT_TOKEN_FILE`。凭据置于私有文件，原来未保存回送目的地的用户需重新确认绑定。`HOPAXIS_PORTAL_URL` 可指定独立的受信 HTTPS 源，缺省使用服务器公布的 HTTPS 地址。 |
| 管理员私聊 | 仅本机设置 `HOPAXIS_TELEGRAM_ADMIN_ID` 或 `HOPAXIS_DISCORD_ADMIN_ID` 绑定对应平台数字 ID，再从面板授权相应操作。本机显式关闭仍然有效，例如 `HOPAXIS_DISCORD_ADMIN_ALLOW_ACTIONS=0`。管理员私聊与客户权限独立。 |

### 客户办理

在「用户中心 → Telegram / Discord」签发短期绑定码，按原绑定流程在一对一私聊确认。代码和登录链接不得转发到群组。私聊 `/hx help` 返回当前可用指令，下面的尖括号为占位符。

```text
/hx usage
/hx grants 1
/hx rules 2
/hx create <名称> <授权编号> <模板编号> auto <目标主机:端口> tcp inherit
/hx start <规则编号>
/hx redeem <本人兑换码>
/hx result
/hx login
/hx unlink
```

- 手填 IPv6 使用方括号。固定落地写 `#别名编号`。修改或复制用 `update` 或 `copy`，先填原规则编号再按创建命令填参数。`stop`、`restart`、`delete` 需明确指向本人可写规则。写入按按钮或 90 秒有效的单次确认命令办理，重复点击不会多提交一份作业。用 `result` 核对结果和后续回执。
- 兑换使用原余额码或套餐码。申请一次性网页登录前，客户需在门户单独同意本平台登录。链接有效期两分钟，受绑定撤销、动态码和单设备策略约束。控制器从受信配置生成链接，日志中不应保存链接内容。
- 主动推送、工单状态和回复还需用户和管理员各自的通知许可。[工单与交易](next-commerce.md)说明哪些信息会发送以及哪些内容只供后台查看。

### 管理员办理

`/ops users 1` 分页查询，`/ops user <账户>` 查看额度和订阅，`/ops renew <账户> <套餐>` 按赠送一期处理。`/ops reset <账户> display` 只重置展示统计。`/ops reset <账户> grant <授权编号>` 或 `rule <规则编号>` 请求重置相应共享额度，需单独预览和确认。展示重置不清除原始流水、计费用量或其他账户的额度。

更新需先在网页选择通道、控制器或指定 Node 和目标版本。由已认证管理员在 `POST /bots/update` 复核目录、版本、主机、可信来源及更新中心许可，生成临时 `/ops update` 确认命令。只在指定平台的管理员私聊使用。通过 `/ops receipts` 或网页查看回执。未核准前可撤销，退出登录、验证器变化、超时、版本变化或控制器重启后须重新授权。无受管更新宿主时不能执行。发送确认和目标服务恢复是不同阶段。

两平台均用临时本机 webhook 和模拟消息服务。真实 mTLS Node 上每个平台新建的规则实测 TCP、UDP 各 1,024 B，并验证解除绑定、越权、群聊限制、过期和重复操作。更新交接使用测试适配器。没有向真实聊天对象发送任何消息或执行在线升级。

## D02　分步助手

1. 启用助手应用。主管理员在「私聊与助手权限」选择允许的业务范围。账户写入、调账、设置与线路变更分别选择。个人助手独立开关，客户只可维护自己的普通规则。代登录和只读托管规则不能借助手扩权。
2. 打开「运维助手 → 分步助手」，或客户在「用户中心 → 规则助手」输入需求。私聊可用 `/ops ai` 或 `/ai`。一次最多 12 项，每行一项，缺少的信息从当前可用选项中补齐。比如输入「为测试账号调账 100 分，原因 演练 并续期」，依次核对账户、变动方向和金额、原因、套餐与期限。客户输入「创建自己的规则」，选择授权和模板，填写或选择落地并预览端口。
3. 每一步均有独立预览和确认，确认时间不超过 180 秒。等待作业回执后再继续。切换账户、授权、金额或版本后原确认失效。同身份 24 小时内可恢复流程，重启后重新核对结果。取消只停止未执行的操作。结果不明时先看账本、作业或回执再决定。
4. 管理范围包括普通线路，账户启停，套餐授权与撤销，节点名称与限速，隧道名称与计量，分组成员，固定中转链，套餐上下架，续期，账务查询及调账，公告，注册与工单开关。`POST /assistant/steps` 与 `POST /portal/assistant/steps` 分离。可用操作清单由 `internal/assistant/intents.go` 定义。
5. 本地识别只接受定义的操作。可选的模型建议需主动确认，不能下发脚本、执行 SQL、读取密钥或直接办理支付、升级、关机、换址。[MCP](assistant.md)保持只读。私聊助手可按通道配置 30–1,200 秒后尝试撤回机器人回复，0 表示关闭。受平台删除权限、机器人凭据、消息标识、队列和网络影响，不会消除收件人截图、转发或输入的原文。

实测连续六个写步骤，每步四个并发确认只提交一次。真实控制器和浏览器中调账增加 100 分、续期 30 天，客户自助规则 TCP、UDP 各回显 2,048 B。跨账户会话拒绝，门户调账拒绝。外部模型和消息 API 使用回环替身。

## D04　首页与按角色导航

「系统运维 → 首页与导航」使用 `GET/POST /site`。选择版式、标题、文案和受限 HTML，先预览再发布。保留可恢复的历史。启用后 `/` 提供公开内容，`/admin` 始终保留管理登录，`/portal` 和状态页仍受各自应用开关控制。关闭首页后，根地址恢复为用户中心。未启用用户与套餐时提示暂未开放。公开快照来自 `/api/v2/public/home`。

- 最多 24 个导航页。配置名称、图标、顺序、展示方式和可见角色。可分别授予访客、客户、主管理员、观察员、审计员、运维员和自定义员工。`/pages/角色/编号` 在每次访问时重验会话与角色。授权公开后访客即可阅读，请勿填写私密地址或令牌。
- 外链仅允许受限的 HTTPS 目标。嵌入使用隔离框架，对方拒绝嵌入时仍可从指定链接新窗口打开。外部页面仍可看到访客对该站的直接请求。实测发布、停发、还原、匿名访问、不同员工和账户、恶意内容拒绝及 345 像素英文深色界面。外站使用浏览器本地响应替身。

## D08　地图内操作

在「线路与策略 → 线路地图」选择地球、平面或列表。先在资源或目的地填写经纬度，缺少位置时仍可按文字选择。打开一条线路核对入口、必经中继、出口分支和落地。多人共享同一出口时先看影响范围，再进入编辑、预览、确认与作业回执。地图和列表使用同一控制器校验，角色无权写入时只显示有权查看的信息。

真实 6 个 Node、4 条分支测试覆盖修改端口、共享出口、双协议、版本冲突、故意占用端口后的回退和其他规则持续可用。单独的千节点万线路浏览器试验只验证界面渲染与搜索，未创建万条实际业务线路。

## 其他入口与复测

- D03 [非空面板增量合并](next-merge.md)提供预演、冲突裁决、备份和失败恢复。
- D05、D06、D07 [受控插件、区域白名单与客服组件](next-plugins.md)说明安装来源、权限、本机许可和撤权。安装不代表获准执行。
- D09 [随主题切换客户端图标](next-mobile-icons.md)列出可选图标、模拟器和实机限制。

```sh
go build -o bin/next-release/hopaxis ./cmd/hopaxis
go test -p 2 -race -count=1 ./internal/assistant ./internal/control -run '^Test(Chat|CrossChannel|Assistant|Guide|Site)'
python3 -B scripts/test_chat_channels.py --binary bin/next-release/hopaxis --out bin/next-release/bots
python3 -B scripts/test_step_assistant.py --binary bin/next-release/hopaxis --out bin/next-release/guide-ui
python3 -B scripts/test_site_pages.py --binary bin/next-release/hopaxis --out bin/next-release/site
python3 -B scripts/test_route_earth.py --binary bin/next-release/hopaxis --out bin/next-release/earth
```

证据在 `bin/next-release/{bots,guide-ui,site,earth}` 及 `checks/{d01-race,d02-race,d04-go,cross-channel-race}.log`。生产环境仍须核对 [Telegram Bot API](https://core.telegram.org/bots/api) 和 [Discord 应用交互要求](https://docs.discord.com/developers/interactions/receiving-and-responding)及自己的应用权限。

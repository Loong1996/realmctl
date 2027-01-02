# HopAxis v2.18.0 功能与验证范围

本版参阅[发布说明](releases/v2.18.0.md)和[177 项逐项对照](comparison-v24.md)。新机安装与内核管理见[隔离环境验收](node-installation-validation.md)，其他运维与客户功能见[管理功能验收](next-validation.md)。请使用独立目录和测试端口，控制器与参与转发的 Node 一起升级。控制器只负责管理，管理机参与转发时也运行一个独立 Node。主备部署须按[单写接管](ha.md)配置，禁止多个单机实例同时管理同一套数据。

## v2.18.0 控制台与转发

[安装向导](panel-setup.md)仅提供个人自用和商业运营两种用途，支持独立选择应用。[控制台](console.md)将 IX 入口加入个人常用项，提供可排序的常用菜单、同一滚动区内的折叠分类和手机快捷入口。转发端优化小流量 TCP 连接的读缓冲区以及 UDP 满队列处理，并检查 UDP 帧和 IX 回执是否完整写出。

## 统一配置与 React

管理端、门户、支付、公开站点和 LuCI 使用 React。日常设置从[功能开关](console-settings.md)进入，支持应用与业务开关、模型与 MCP、凭据管理、更新来源、[节点在线配置](node-settings.md)及[主机部署配置](host-settings.md)。未发布自定义主题时，默认使用经典主题。

## v2.11.0 门户、权限和维护

- [用户门户](portal.md)默认位于 `/`，`/admin` 打开管理台，已发布的公开首页仍可使用。新增[青岚渡](themes.md)山水主题与功能菜单。
- 「应用中心 → 功能开关」按全局和单机控制[22 项权限](node-permissions.md)。服务器端复核并记录授权，公开、注册、采集与外发分别启用。
- [节点升级预检](node-update-recovery.md)区分不可执行、架构、空间与版本错误。[更新和卸载命令](manage.md)可先选择 `--check`，受管安装支持保留数据或明确清空。
- [测速和 MTR](observe.md)支持核实相邻节点的域名、地址族与内外映射，单次核验不会改手工白名单。

## v2.10.0 双协议诊断和逐跳白名单

- [一键诊断](route-health.md)按协议检查生效主路径，相邻自管节点可测 UDP 往返时间、分方向丢包与抖动。对照实际业务回传判断问题，支持按协议订阅异常与恢复。
- 主管理员可在线路图显示各跳白名单，也可从 IX 节点详情按端口和来源查入站规则。常规后台同步保留拓扑和操作焦点。
- 原生与 Docker 节点默认允许[临时诊断端口和按次授权的路由追踪](observe.md)。保留本机显式限制。

## v2.9.1 线路诊断与节点升级

- 线路详情和监控页面提供[逐段诊断、临时拒绝来源、异常与恢复提醒、脱敏报告](route-health.md)。[中转来源](ix-sources.md)支持指定核验端口、纯 IP 和双协议独立复核。
- [原生和 Docker 节点升级](node-mirrors.md)复用本机及面板缓存，按授权补包，提供来源进度、加速选项及原机 SSH 指令。

## v2.8.0 域名中转来源

- 线路模板按相邻路径[自动维护中转来源](ix-sources.md)，支持多条 A 与 AAAA 记录、同族精确放行、上次有效结果和固定 IP 覆盖。
- 原生和 Docker 节点可核验实际 NAT 出口。控制器在变更确认前保留旧配置，失败时按原下发流程回退。

## v2.7.1 更新与交接

控制器停写时允许后台任务完成最后的读取，避免更新与交接相互等待。建立备份前再次验证宿主请求，超时或取消时恢复服务。参阅[旧版升级异常处理](update-center.md#旧版准备备份时面板停止响应)。

## v2.7.0 同端口接入

- [普通 HTTPS 反代](caddy-join.md)支持自动、直连和 WSS 内双向 TLS 三种选择。单机向导一次复制即可安装，支持原生 systemd 和两种 Docker 部署，旧版保留分步模式。
- [安装包](node-packages.md)可跟随面板或固定版本，支持 GitHub、缓存、镜像与离线导入。普通在线 Docker 新库默认启用所有内置应用和版本检查。支持[保留数据卸载和重装](install-panel.md#卸载和重装)。

## v2.6.3 节点一键接入

- 普通在线安装支持[从向导复制命令](onboarding.md)或直接运行交互脚本。节点自动检测 Linux 架构，支持原生、Docker Compose 和独立容器。登记凭据在终端单独输入。
- [节点安装包](node-packages.md)可以按控制器版本从 GitHub 获取并核验原生和 Docker 文件。严格镜像、离线导入和现有禁回源设置继续生效。

## v2.6.1 接入与部署

- [节点接入地址](onboarding.md#让向导自动填写节点接入地址)支持自动识别、全局固定和本次修改。向导解释了[管理中继](management-relay.md)与回环地址的适用条件。
- [控制器新装](install-panel.md)默认使用 9800，默认开启[安装包缓存](node-packages.md)。离线导入支持新版工具和管理脚本。升级前请先确认已有的监听、映射和节点使用的地址。

## v2.6.0 新增与扩展

- [面板主备](ha.md)支持在同一外部主库上接管，任一时刻只允许一个控制器写入。
- [节点失联保护和用量补报](continuity.md)可在断控后继续、限速或暂停入口，展示未确认用量和最近回执。
- [按量离线预留](metered.md#离线预留)支持预留余额和跨入口分配字节额度，旧授权保持原计费方式。
- [控制台](console.md)精简了导航、DNS 开通、节点维护和手机门户。另见[内置转发上线评估](native-readiness.md)。

## v2.5.1 新增与扩展

[节点默认权限](node-permissions.md)覆盖原生、独立 Docker 和 Compose 部署，支持逐项关闭。新增[宿主机 BBR](bbr.md)、受限网络操作、原生与容器运行组件和更新接入。面板统一应用中心和分类导航。转发对照与测试条件见[内置转发和 Realm 实测](bench-realm.md)。

## v2.4.0 新增与扩展

- 管理员一次发布[自助套餐](selfservice.md)，客户购买后可自选目标和随机换端口。新增[账户资料](customer-accounts.md)、[订阅合同](subscription-contracts.md)、[客户网络测试](customer-network.md)及[Xboard 风格](themes.md)。
- [统一访问控制](access-control.md)支持域名、双栈、地域、运营商和 ASN。[转发链与主备组](forward-groups.md)复用已核准路径。[主机清单](host-inventory.md)与[监控记录](monitoring-v24.md)提供分组、趋势和可用性日历。
- [首次设置](panel-setup.md)、[主库切换](databases.md)、[历史版本](update-center.md)和[受控交接](handoff.md)均有审批与恢复流程。另提供[精简发行包](lite.md)、签名市场及离线手册。

## 延续 v2.3.0 的主要功能

- [管理通信](next-traffic.md)支持轻量心跳、SSE 通知、仅轮询和按需采集。旧节点继续使用原协议。
- [客户自助](next-selfservice.md)可明确授予自选落地 IP 与端口、域名或多个目标，支持权益与按量产品、批量编辑和端口预留。
- [线路与额度](next-network.md)支持逻辑规则跨入口共享限额、单机账户连接限制、入口组停用、FXP 多跳、Nginx Stream 隧道和托管 WireGuard。
- [主机运维](next-operations.md)、[诊断台](next-diagnostics.md)及[来源地域](next-geography.md)补充账期、主机账单、探测、诊断包和单独授权的主机动作。
- [账户与交易](next-commerce.md)、[私聊、助手与地图](next-guides.md)、[增量合并](next-merge.md)、[应用扩展](next-plugins.md)和[客户端图标](next-mobile-icons.md)均附使用入口和验证条件。

## 多入口、多 IX、统一落地

假设广州与深圳都监听 `10001`，共用 `hk.example.com:443`。广州走 IX 甲，端口范围为 `21000–21099`。深圳走 IX 乙，端口范围为 `31000–31099`。

1. 在「节点管理」保存业务地址和各自的端口池。某个入口只能通过内网访问 IX 时，只为该入口覆盖下一跳地址。无 VPS 的 IX 在「商家映射」登记运营商已开通的端点。
2. 在「线路模板」给广州、深圳分别指定实际可达的 IX 和允许来源。在「落地资源」保存一次香港地址与端口。
3. 新建线路时选择模板、入口端口 `10001` 和香港落地。预览中两台入口使用相同端口，两个 IX 各自在自己的池内分配。确认后到「变更作业」查看各节点的执行结果。

**默认保持固定 IX。** 自动分配端口不会更换中转。需要动态选择出口时再开启多出口策略。既有连接不会随策略迁移。详见[控制台](console.md)、[线路与端口池](routing.md)及[无公网 IX](ix.md)。

## 功能清单

标准版新控制器默认[完整模式](apps.md)。下表涵盖核心与内置应用。国内机器可选择[多源下载](china-install.md)、[自建镜像](distribution.md)或[完全离线部署](china-install.md)。

| 适用场景 | 当前实现与范围 |
| --- | --- |
| [入口与出口组](groups.md)、[单成员扩容](member-rollout.md) | 跨模板复用，默认路径和单成员路径可分别配置。离线或端口冲突的候选单独重试。常规变更保留整体补偿回退。 |
| [新机接入](onboarding.md)与[分发缓存](node-packages.md) | 核验固定版本与清单，支持受信 HTTPS 镜像、离线导入、原生 systemd 和 Docker。以认证心跳确认上线。 |
| [SSH 自动部署](ssh-install.md)与[管理中继](management-relay.md) | 有本机授权后可经直连或单级跳板接入。IX 支持内网前置或受限反向 SSH，管理主备不改变业务路径。 |
| [内核管理](kernels.md)与[更新中心](update-center.md) | 线路预览可按需补装 Realm 和 GOST。原生和 Compose 的程序升级与回滚由宿主机按角色单独授权。 |
| [批量管理](batch.md)与[大目录](large-lists.md) | 搜索、筛选、分组、复制、切换落地、重启、启停、导入导出。ny 支持多目标和 TCP PROXY 配置匹配，导入保持停用。每批最多 5,000 条，目录最多 12,000 条，另有请求体大小上限。受管线路由相应业务模块操作。 |
| [多落地](targets.md) | 一条线路配置 2–11 个目标，支持主备、轮询、随机和来源 IP 哈希。支持内置直连和经过自管出口的正向 GOST，含多跳和多出口。普通 TCP 主备组可选探测、恢复窗口和替换落地时保留已建立的连接。 |
| [多出口和反向连接](policies.md) | GOST 正向可为每个入口配置 0–8 级固定中转和 2–8 个候选出口，支持主备、轮询、低延迟、随机和来源 IP 哈希。反向连接支持多个入口和一个能主动回连的出口。反向模式限单个经授权的目标。正向支持固定多级中转和显式备用组合，详见 [GOST 承载](gost-carriers.md)。 |
| [转发驱动](drivers.md)与[传输](transports.md) | 内置、Realm、GOST、Nginx Stream、socat、nftables、iptables。按驱动选用 PROXY v1/v2、目标 TLS/WSS、Fast Open 或[用户态 WireGuard](wireguard.md)。[FXP](fxp.md) 需另装外置程序。 |
| [固定限速](shaping.md)与[动态限速](limits.md) | 节点和线路上限叠加，分别限制上传与下载。可按持续负载降速和恢复，支持指定网卡反馈、突发控制及分级调整。UDP 超额丢包，不能保证运营商不会触发 QoS。 |
| [来源分析](source-stats.md)与[禁止转发目标](target-policy.md) | 来源 IP 默认不采集，授权后在内存中限时汇总。全局禁止项精确匹配目标与端口，已运行线路须单独预览并确认停用。 |
| [计量与配额](limits.md) | 网卡、业务入口、中转分别累计。入口支持额度、周期、倍率、有效期、连接数与来源限制。[nftables](nat-meter.md) 与 [iptables](iptables-meter.md) 按 IP 字节计量，普通 NAT 不执行限速和配额。另选[计费转发](drivers.md)时，入口由用户态执行限速与配额。 |
| [调度额度](dispatch-quota.md)与[动态 DNS](automation.md#动态-dns) | 按已上报网卡用量将节点移出动态出口和多节点 DDNS，换期后重新判断。默认关闭。固定 IX、已有连接和未绑定线路的单节点记录保持原样。[双栈多值](dns-groups.md)支持 Cloudflare、阿里云、腾讯云 DNSPod、华为云和记录集 Webhook。 |
| [诊断与测速](observe.md)、[状态看板](status.md) | 主机趋势、Ping、TCPing、延迟历史、成功率、双向测速和匿名看板。相邻节点诊断和独立客户测试台分别授权，Traceroute 与 MTR 需 Linux 本机许可。 |
| [节点维护](automation.md)和[服务管理](manage.md) | 批量接入、管理代理、升级和回退。[控制器交接](handoff.md)保留身份。默认 SQLite，可选 [MySQL 或 PostgreSQL 主库](databases.md)，均为单写。支持主库加密快照和空目标恢复。 |
| [管理员权限](staff.md)与[两步验证](admin-factor.md) | 超级管理员分配只读模块、审计和有效期。线路运维员按指定线路和动作启停或重启，最多授权 128 条，影响共享中转的操作会被拒绝。 |
| [客户登录](federation.md)与[自助转发](selfservice.md) | 门户独立会话，可绑定 Google、Telegram。按账户授权模板、落地别名或客户自填范围、端口和规则数。停用授权后需显式暂停或回收已有规则。 |
| [账户共享额度](account-limits.md)与[客户公告](bulletins.md) | 按账户汇总计量入口和动态限速，按上报批次生效。离线节点沿用上次策略，可能存在超额。可定时全员或定向发布公告。 |
| [套餐](commerce.md)、[续费与加量](renewals.md) | 余额、券码、邀请、提现、订阅、赠送、工单。双方开启后，到期前 6 小时内可自动续费。[多周期与多份购买](plan-periods.md)、多档流量包与每日签到。加量绑定当期有效期。购买、赠送和停用校验确认时的订阅版本。 |
| [经营概览](commerce.md#经营概览与历史账目)与[工单](tickets.md) | 按日查看充值、扣款、退款和用量排行。订单与流水按账户翻页核对。工单可关联订阅、指派、筛选、加内部备注和关闭评价。支持多附件、内部备注附件、批量解决与关闭、重开后再评价、快捷回复和服务端分页。 |
| [按流量收费](metered.md)与[支付](payments.md) | 授权独立线路，按 UTC 日累计差额结算，缺报暂停计费，支持欠费停服和充值恢复。收银台支持 Stripe、PayPal、支付宝、微信、易支付和七种网络的 USDT。提现由运营方付款。 |
| [通知与日报](notifications.md)和[客户站内消息](customer-notices.md) | 邮件、HTTPS Webhook、Telegram、Discord 独立重试。客户可开启站内提醒，在门户刷新时查看最近 100 条和未读数。 |
| [Telegram](telegram.md)和[Discord](discord.md) | 私聊绑定与本人查询。Telegram 可单独授权二次确认后启停自助线路。Discord 支持用量、套餐和工单查询。管理员命令另行授权。 |
| [功能插件](plugins.md)与[运维助手](assistant.md) | 离线清单、最多 16 个签名来源、侧栏页面、表单记录及受控 BBR 检查和恢复。助手支持周期追问、指标对比和告警分类。普通线路变更须由管理员预览并确认，MCP 保持只读。 |
| [界面](languages.md)与[移动端](mobile.md) | 常用界面中英文、明暗主题、本地品牌和 16 套本机主题方案，支持 JSON 导入导出。Android 和 iOS 使用同源 HTTPS 面板，支持命名收藏、切换会话隔离、离线重试。两端可选设备锁。[主题外观](themes.md)支持全局品牌和导航布局。[OpenWrt](openwrt.md) 提供 Node 和 LuCI 包。 |
| [API 与 SDK](api.md) | OpenAPI 3.1、Python、PHP、TypeScript。密钥可访问 7 个公开接口，读写范围覆盖整个控制器。管理、门户和支付另行鉴权。 |

## 从 ForwardX 迁移前

- 双方的 Agent、数据库、证书、用户凭据和 API 不能直接替换。先用独立测试端口验证，再分批切换。ny 导入仅迁移可映射的规则，需重新确认授权和模板。
- [FXP 独立程序](fxp.md) 的 V1、V3 已验证 TCP、UDP 和双协议，V2 UDP 在两端通过运行时匹配后可承载 TCP 与双协议。另用上游 v2.3.314 在 Linux ARM64 和跨架构 AMD64 容器验收固定路径、多跳、专网和回连。程序需自行合法取得并校验，发布包不附带。出口需自行限制出站范围，仅授权互信节点。
- 支持标准 WireGuard，以及[独立授权的 ForwardxWG 和 Mimic 适配](next-network.md)。ForwardxWG 另有[独立发布归档与源码](optional-transports.md)，本机授权后启用。Mimic 仅验证了组件识别和环境不满足时的阻断。已有的独立固定端口服务可以按[外部服务接入说明](managed-transport.md)登记。本机白名单核对目标与协议，外部程序的真实身份和最终去向仍由管理员核实。
- 客户自助只能使用授权的模板和目标。工单指派不会额外授予管理员权限，附件按照类型和大小校验。独立赠量需对应节点支持，按授权周期和失效批次执行。主题可用本机方案、受限主题包或签名市场内容，插件限声明式清单和已授权动作。
- 测试使用回环、临时数据库、模拟外部服务和隔离容器。真实支付到账、第三方消息投递、云 DNS、跨公网质量、商家 IX、内核差异、手机和路由器实机需在授权环境核对。Android 和 iOS 正式下载项均为未签名包，不能直接安装到真机。未做应用商店发布。

## 验收与性能记录

- [分组端到端](group-paths-test.md)、[故障与长稳测试](soak.md)、[Linux 容器隔离](linux-isolated.md)以及[镜像安装检查](mirror-checks.md)均提供可重复执行的脚本。
- [多落地与调度额度联调](target-verification.md)使用临时控制器和三个独立 Node，核对 TCP、UDP、出口退出与恢复，以及固定 IX 保持原路径。
- [千节点万线路测试](scale.md)使用进程内模拟节点和临时 SQLite。[转发基准](bench-forward.md)比较六种回环路径，结果只反映测试机和测试负载。
- [SDK 验收](../sdk/README.md)核对类型、接口和权限。浏览器验收需要 Python Playwright、Chromium、WebKit 与 Node.js。数据库与镜像测试需要 Docker。不要向开发测试提供生产凭据。

```sh
make verify
make -j3 VERSION=dev linux build
python3 -B scripts/smoke.py bin/hopaxis
python3 -B scripts/test_cli.py
python3 -B scripts/test_handoff.py bin/hopaxis
sh scripts/test_console.sh bin/hopaxis
sh scripts/test_database_runtime.sh
sh scripts/test_database.sh
docker build --build-arg VERSION=dev -t hopaxis:dev .
python3 -B scripts/test_docker.py --image hopaxis:dev
```

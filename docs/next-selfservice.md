# 自助转发与受管规则

在「客户与计费 → 自助转发」选择账户，打开「配置授权」。默认只允许固定落地。仅出售自填权益时，选择「仅自定义落地」，设置目标 IP 白名单或明确允许符合安全策略的公网 IP，另填目标端口。不要创建占位落地。客户在「用户中心 → 自助转发」选择已获授权的来源和模板。部署完成且 Node 确认后，客户才能看到已生效的入口地址。确认只代表入口已下发，业务是否可用应结合回显与客户自测判断。

## 分项记录

以下测试均在本机临时数据库、回环 HTTPS 或 Docker 内部网桥运行。证据根目录为 `bin/next-release/self/`。界面录入的邮箱、账户、回显 IP、域名和计价数据均为临时测试数据。下文证据路径中的 `{chromium,webkit}` 表示两份独立结果。例如 `browser-{chromium,webkit}/grant.png` 对应根目录下的 `browser-chromium/grant.png` 和 `browser-webkit/grant.png`。测试代码路径 `scripts/` 从仓库根目录起算。

控制器、规划器和驱动专项测试按名称见 `self-control.log`，兼容界面和目标安全策略的 WebKit 用例独立执行，见 `current-old-webkit.log`、`target-ui.log`。入站来源信任及资源能力矩阵见 `admission-matrix.log`。七包专项竞态测试见 `final-combined-race.log`。双语静态检查和门户测试见 `localized-portal.log`、`portal-assets.log`。截图、逐步用量和已执行测试日志的相对路径及摘要另存于 `u-evidence.json`。

| 编号 | 原有能力与本次改动 | 入口与接口 | 已验证与证据 |
|---|---|---|---|
| U01 | 固定选项扩展为自填主机与独立目标端口，沿用规则 ID | 自助转发与门户，`/api/v2/selfservice`、`/api/v2/portal/selfservice` | 控制器和 Node 双向认证。TCP、UDP 同一入口访问 A:8443 → A:443 → B:443，累计入账不清零。见 `browser-{chromium,webkit}/results-v2.json` 与 `paid-live-{chromium,webkit}/results.json` |
| U02 | 旧手动授权扩展为三模式和逐模板收窄，增加单条与批量管理员停用 | 配置授权、规则列表、`grant`、`disable`、`revoke`、`stop_all`、`delete_all` | 固定旧页面、拒绝越权和撤权回执。见 `current-old-webkit.log`、`browser-{chromium,webkit}/withdraw-approval.png` |
| U03 | 新增来源、复制、批量、端点复制、状态与多入口展示 | 用户中心 → 自助转发，`create/update/copy/start/stop/restart/delete` | Chromium、WebKit 桌面和手机宽度，拒绝非法目标、状态、实际复制、双语和撤权。见 `browser-{chromium,webkit}/mobile.png`、`browser-{chromium,webkit}/withdrawn-mobile.png` |
| U04 | 原固定订阅外新增自助权益，分别维护手动、订阅和按量授权 | 套餐与订单、自助按量产品。商城套餐字段 `selfservice` | 新购不生成监听，重复下单、续费保留入口、独立停服、在售库存竞争。见 `TestSelfProductPurchaseRenewAndStop`、`TestSelfProductLastSeat`。受控商户联调另见 `scripts/test_commerce_self_journey.py` |
| U05 | 手填端口扩展为自动交集、协议、NAT、预占与多入口 | 规则编辑器与 `availability=1` 查询 | 排除 20000 后选中 20001。真实内置、两跳受管 GOST、独立 Realm/GOST、IPv6 见 `selfservice-egress.json`。能力边界见下表 |
| U06 | 新增授权范围、管理地址保护、最终出口复核和策略回收 | 控制器、规划器与 Node 最终连接，`self-target-v1` | 私网、域名混入回环、别名、管理地址变化、新增禁止名单复核、共享出口授权回收。见 `current-egress.log`、`protection.log`、`self-relay.log` |
| U07 | 保留双 API、KV 和原作业回退，增加独立引用、来源和幂等 | 原两组 API，Telegram 与外部授权走相同规则检查 | 旧固定路径、跨账户操作、字段混填、入口重放、SSE 切到轮询。见 `current-next-{chromium,webkit}.log` |
| U08 | 新增个人分组、跨页选择、列设置、批量预演、分片与失败重试 | 列表与批量窗口，`group/layout/batch` | 同属两个组、删组不删规则、两行一冲突、只重试失败项。见 `browser-{chromium,webkit}/import-review.png`、`TestSelfServiceBatchGroupsAndRetry`、`transfer.log` |
| U09 | 新增每授权目标上限、四种选择策略、管理员代建只读与独立限额 | 规则表单、`targets`、`managed` | 真实回显验证主备、轮询、随机和 IP 哈希。只读及重置见 `TestSelfServiceManagedRuleIsolation`、`TestSelfServiceSharedQuotaReset` |
| U10 | 新增按量自助席位、独立保留段、展示和额度重置 | 自助产品与使用量，`meter_offer/meter_claim/meter_return/reset` | 最后一席并发竞争、迟到补报、余额停复服、旧价保护。测试钱包扣款、英文移动端及明细均见 `browser-{chromium,webkit}/` 下的 `metered-paid.png`、`metered-mobile-en.png` 和 `results-v2.json` |
| A14 | 原模板发送策略增加获授权规则的独立覆盖 | 模板授权及规则高级设置，`proxy` | 同模板原始 TCP、v1、v2 客户端来源在接收端逐字节核对。撤权恢复模板 v1。UDP、双协议拒绝和入站信任检查见 `current-next-{chromium,webkit}.log`、`browser-{chromium,webkit}/results-v2.json`、`admission-matrix.log` |

### 兼容性与真实数据面对照

以下补验覆盖旧版实库、签名支付、实时用量和多入口的交叉影响。浏览器分别使用 Chromium 和 WebKit，移动端使用 375 或 390 像素宽度。Controller 与 Node 运行于隔离的 Linux ARM64 容器，临时内部网桥无默认路由。旧版 `aba2308` 通过原有 HTTP 接口建库、注册证书、创建规则和购买套餐。新进程直接读取原数据库和节点私有目录。临时支付平台用一次性 RSA2 签名，所有购买仅操作临时账户。第一组 NAT 和商家转接使用专用固定端口桥验证。下文另列 Debian 客机内的实际内核 NAT、独立双入口和转发驱动。所有主机级操作均限制在临时客机内部的独立网络命名空间。

| 核对项目 | 结果与证据 |
|---|---|
| 旧账户仅固定落地 | 旧 Node 在新控制器下继续转发。旧请求改名成功。手填地址及提前开通自填均被拒。升级 Node 后别名、模板选项、旧监听编号不变。见 `upgrade/{chromium,webkit}/legacy-aliases.png`、`upgrade/{chromium,webkit}/legacy-editor.png` 和同目录 `results.json` |
| 老固定套餐与新权益共存 | 固定套餐旧订单一次扣 150 分，余额 850 分，入口 20002 在变更、失败回退、重启和自助端口换主后仍可用。见 `current-upgrade-{chromium,webkit}.log` |
| 无固定落地的新购 | 下单占用 20001–20002，另一客户的提交和预览均返回 409。两次同一签名回执仅创建一份权益，钱包没有扣款，创建规则前没有服务监听。见 `paid-live-{chromium,webkit}/01-confirm.png` 和同目录 `results.json` |
| 同主机改端口、同端口改主机 | 入口 20001 保留。A:8443 → A:443 → B:443 各完成 TCP 与 UDP 校验。新权益三个阶段总量 32,879 → 65,756 → 98,633 B，与严格共享池已扣量一致。旧库相同阶段读数 164,182 → 197,059 → 229,936 B。见 `paid-live-{chromium,webkit}/results.json` 和 `upgrade/{chromium,webkit}/results.json` |
| 自动端口、多入口和 NAT | 两个 Node 排除不同端口，跳过对外端口越界的 20002 和商家已用的 20004，选择共同本地端口 20003，经 20018、20019 分别访问同一目标。四次回显共 65,754 B。见 `multiple-entries.json` |
| 协议与地址族 | 内置 IPv4 与 IPv6、受控域名、受管 GOST 共享出口、直接 Realm/GOST 实际回显。模板、协议、域名或多目标不兼容时拒绝。见 `selfservice-egress.json`、`current-next-{chromium,webkit}.log` 和下方矩阵 |
| 固定、自填、商家与共享出口 | 旧别名切换自填后可恢复。恢复固定模式不向客户返回自填主机。商家固定别名不能重定向，也不能开放自填。另两条规则共用出口时，修改和删除只收回相应目标。见 `upgrade/`、`current-multi.log` 与 `current-egress.log` |
| 两账户竞争 | 同一目录版本预览端口 20005 后并行提交，只有一次成功，另一请求 409。跨户删除和实时用量请求 404。旧端口 20001 释放后换主，新监听从 0 增至 32,879 B，原用户历史 394,112 B 不动。见 `multiple-entries.json` 和 `upgrade/` |
| 旧页面和越权字段 | 旧版本 409，混填目标 400，未授权覆盖 403，受保护目标 422，失败不创建监听。见 `browser-{chromium,webkit}/protection.png`、`browser-{chromium,webkit}/protection-en.png`、`TestSelfExternalBoundPreview` 与 `TestSelfServiceManagedRuleIsolation` |
| 续期、赠送、余额不足、到期、退款 | 零余额拒绝续期。充值 500 分后重复提交续期只扣 150 分。重复赠送只延长一次，并保留客户主动暂停。停止后立即撤回实时访问。另用受控 Node 拒绝回执核对补偿后原订阅、钱包、预约和监听。见 `paid-live-{chromium,webkit}/results.json` 与 `managed-limits.log` |
| 用量及迟到批次 | 变更、启停、跨日补报、重放和换主均保留原计量身份。按量迟到数据沿用旧价。受控时间和计量批次见 `TestSelfServiceDisplayResetAndLateUsage` 与 `TestSelfServiceMeteredSettlement` |
| SSE 灰度、管理中断及恢复 | 存量库默认沿用旧通信模式，管理员按节点开启自适应后才有实时读数。关闭 SSE 后轮询仍可用。第二入口拒绝时第一入口回退并关闭新增端口。仅一个入口在线时只发布健康地址，修改被拒。重启后双入口恢复。见 `current-multi.log`、`upgrade/`、`paid-live-{chromium,webkit}/04-live.png` 和同目录 `requests.json` |
| 单协议与双协议原子性 | 两个入口都先开 20006/UDP，确认 TCP 未监听。另一账户同端口开 TCP，两个协议分别收到各自授权的 A:443、B:443。原账户预览及尝试扩展为双协议均返回 409，不改变两侧监听。见 `multiple-entries.json` |
| 跨页批量与撤权重放 | 23 条客户规则跨两页同时加入两个组，批量换目标、回显、导出均排除第 24 条只读规则。删组后仍有 24 条，移动端只读筛选、撤权后重放原复制预览均通过。见 `batch-{chromium,webkit}/results.json`、`batch-{chromium,webkit}/page-two.png` 和 `batch-{chromium,webkit}/revoked-preview.png` |
| 管理员代建、离线到期 | 5/3 Mbit/s、3 个来源 IP、8 个连接、仅上传 × 1.5。32,800 B 上传扣 49,200 B。停控制器后该规则到期，TCP 拒绝、UDP 无回显，另一账户双协议仍通。恢复后累计扣 98,352 B，移除单条额度仍保持只读和暂停。见 `managed-{chromium,webkit}/results.json`、`managed-{chromium,webkit}/limits.png`、`managed-{chromium,webkit}/read-only.png` |
| 权益加量与自动续期 | 启用自动续费、重复申请 5 MiB 加量包、模拟续期窗口并重复调度。仅一笔加量、一笔续费。保留规则、额度池与原端口，普通一次性加量随原期限结束。见 `TestSelfProductAutomaticRenewalAndPack` |
| 旧价、换主与退还名额 | 原计价 100 分/GiB、新计价 200 分/GiB，均仅上传 × 1.5。原用户迟到日扣 150 分，另一天 37 分，新用户 150 分。每个批次和对账都重放一次。退还未使用名额不丢历史，已停用但未删除的规则仍占名额。见 `TestSelfMeteredMultiDayReturnAndReassignment`、`extra-metered.log` |
| 自助目标与管理中继 | 先授权客户字面目标、备用目标及域名，再将同一主机用作前置的映射地址。预览和执行均检查已生效、待下发和回退配置。确认停用后真实 IX 经中继建立 mTLS。恢复客户规则时，已成为管理地址的 DNS 答案在最终拨号阶段仍被拒绝。见 `relay-self-{chromium,webkit}/results.json`、`relay-self-{chromium,webkit}/refused.png`、`relay-self-{chromium,webkit}/active.png`、`self-relay.log` 和[管理中继说明](management-relay.md) |

补验修正了下列授权一致性问题。待确认的延期保留原回收时间，Node 拒绝时仍按原期限处理。管理员代建的流量、限速、并发数和期限独立保存，重新按当前授权取较严限制。续费和重新分配速率不会丢失单条规则的重置周期或放宽原上限。旧测试版本若只有合并后的限制，按现有限制保守继承，管理员可在表单重新确认。新管理员字段 `managed` 不返回普通用户。相关用例为 `TestSelfGrantRollbackRetainsOriginalDeadline`、`TestSelfManagedCeilingsThroughRenewal`、`TestSelfManagedIndependentExpiry` 和 `TestSelfProductRejectedRenewalRefund`。

## 授权和发布边界

- 三种模式为 `fixed`、`custom`、`both`。旧记录缺少模式和自动选号字段时，继续按固定落地、手动指定入口端口处理。新授权可单独开启手填或自动，不能把缺省端口当作已授权自动选号。每份来源独立计算模板、协议、地址、端口、期限和名额。模板附加限制取交集。
- 控制器采用 `ss-` 规则与 `selfservice-` 归属。手动来源为 `manual`，订阅使用 `sg-` 权益标识，门户的来源、模板与固定落地引用按账户隔离。客户只能看可用别名和自己的自填目标。SDK 的普通目录预览与往返会隐藏和恢复自助私有字段及额度身份。API 密钥没有管理员或门户权限。
- 配置保存复核会话、账户、版本、目录、资源绑定、端口和部署状态。用户变更操作限制每账户每分钟 120 次。自动预演只做规划，提交时重新检查端口冲突和模板。复用原部署作业、确认与逆序回退。请求键关联原作业，重试应保持同一个键和原始请求。操作审计保留来源、规则、作业和变更摘要，可结合前后目录核对，不复制目标和凭据到事件列表。
- 控制器拒绝 URL、路径、凭据、含糊主机、非法端口、私网、保留地址、管理主机与可能回环。固定中转沿用管理员审批，公网检查只施加在客户最终目标。显式开启域名后，受管出口逐次复核别名与全部 IPv4/IPv6 答案，连接已核对的地址。混入危险候选会整体拒绝。目录加入新的管理地址时，现有字面目标也要匹配保护清单，域名出口获得最新保护。
- 禁止名单变化时，授权域名若可能解析到新限制的地址和端口，列出一项可能冲突，沿用手动复核或已授权的托管自动停用流程。控制器不会代替出口解析判断。手动审核期间仍需管理员及时停用相关规则，资源复核后启动才下发更新后的出口限制。强制停用、余额不足、过期和客户主动停用独立记录。旧「禁用授权」仅限后续操作。需要中止已有业务时用「撤权并停用」并核对回执。
- 受控模板和驱动参数由管理员维护。多入口统一使用同一本地端口并检查各自的 NAT 后端口。多入口占一个规则名额。持续占用与停止、回收区分处理。按来源预留端口段时，所有相关入口和协议都必须能原子保留。预留数为零只关闭保留段。修改目标不会重建计量身份。

| 资源 | 允许范围 | 限制 |
|---|---|---|
| 内置直连 | 单目标、多目标、受管解析、TCP 或 UDP | 覆盖 PROXY 只在纯 TCP 上启用 |
| 正向受管 GOST | 固定多跳、策略出口与逐出口目标许可，单目标或多目标 | 本次两跳实测主端口关闭时 TCP 改选 B:443。开启原主端口后新 TCP 和 UDP 访问 A:8446，规则未改。相同账户共用出口时合并同权限的目标，不同账户持有独立授权。见 `current-egress.log` |
| 反向受管 GOST | 核准的单个 IP 或域名，出口自行回连并核实最终地址 | 本次 TCP/UDP 实测获准域名成功，勾选多目标在授权时拒绝 |
| Realm、直接外置 GOST | 本次双协议实测核准的固定公网 IP 直连 | 域名和多目标都不交给外置进程处理 |
| socat | TCP、UDP 或双协议，固定 IP 单目标 | UDP 须具备 `socat-udp-v1`，不支持客户域名 |
| iptables、nftables | 仅符合原有固定 IPv4 与池限制的单目标 | 禁止附加无法执行的到期、速率、额度、按量或 PROXY，不可出售自助权益 |
| FXP V1、V3 | 原有单个受管出口与固定 IP 单目标 | 不启用客户域名、多目标、商家映射和任意私网 |
| FXP V2 UDP | 可沿用已批准的必经跳点和正向出口，业务目的为固定 IP 单目标 | 不启用反向、客户域名或备用最终目标 |
| Nginx Stream | 单一 IP 目的，传输和出口由管理员维护。双协议模板可选授权内的 TCP、UDP 或两者 | 纯 UDP 不下发 TLS 材料。仅 TCP 可单独覆盖向目标发送的 PROXY，不允许二次解析或客户目标池 |
| 专用 WireGuard 私网、商家映射、外部托管服务 | 只沿用受信固定资源。受管 GOST 经过 WireGuard 时仍须由最终受管出口复核 | 不开放私网本身作为客户自填段。包含商家映射的模板必须使用与映射完全一致的固定别名 |

上表限定自助权限，不替代各驱动自己的地址族、版本、运行时和本机许可检查。本次逐驱动采用指定组合实传。其他内核、硬件、拓扑和每种传输选项的全部排列仍需对应环境复测。承载层实测与限制另见[网络测试和承载验证](next-diagnostics.md)。UDP 在建立会话时选定一个对端，不会因没有回包而重放已发送的数据。

### 固定 IP 和 PROXY 的逐驱动复测

交付的 ARM64 程序使用临时客户经门户接口开通服务。测试不直接写控制器数据库，不借助管理员权限修改客户线路。

| 试验范围 | 实测 | 证据，相对 `bin/next-release/` |
|---|---|---|
| 内置直连、外置 Realm、外置 GOST、正反向受管 GOST、FXP V1、V2 UDP、V3、Nginx 直连、Stream 明文和 Stream TLS | 11 条路径先双协议收发 A:8443，在相同入口更新为 B:443。未授权域名被拒，目录版本不变。只选 UDP 时拒绝 PROXY 头且回显正确。再单独选 TCP，逐条检查关闭、v2、v1、继承及门户实际设置。总计 44 次双协议回显、11 次纯 UDP 回显、44 次 TCP 首部核验。FXP V2 经两个中继和两个候选出口，Nginx Stream 使用两个出口。 | `verified-build/self-carriers/results.json`、`checks/proxy-matrix-2.log` |
| socat、iptables 和 nftables | Debian 12.15 ARM64，内核 6.1.0-59。每个驱动都验证新建、改落地、计量延续与删除后阻断新流。socat 另核对四种 TCP 发送方式。NAT 到期、域名和 PROXY 授权均拒绝。nftables 首次收发 604 / 514 B，改目标后累计 1,156 / 1,078 B。iptables 为 552 / 566 → 1,104 / 1,130 B。内核口径含报头与握手，实测值随 TCP 确认帧而变化。 | `verified-build/linux-self.json`、`checks/frozen-kernel.log` |
| 同一客户两台普通权限 Node 接受真实 DNAT | 两个入口各自排除 20000、20001，20002 映射到授权外，选中本地 20003。经独立的 nftables 上游表连接 20018 和 20019，四条转换规则每条命中两次，八次回显均核对实际目标和随机载荷。清理时保留原有测试表和链。 | `verified-build/linux-self.json` 的 `dual_nat` |

首轮实测中 Debian nftables 1.0.6 无法推断连接跟踪端口的协议，计量探测和规则应用失败，节点退回上版。修复后在生成转发、双向计量和能力探测规则时均先限定原连接的 TCP 或 UDP 协议。Nginx 双协议模板单选 UDP 曾因配置检查要求完全一致而返回 409。现在仍要求共享模板和授权版本完全匹配，仅允许实际监听收窄到授权内协议，UDP 不解密或下发 TCP 证书及私钥。纯 TCP 仅允许修改业务目标侧 PROXY，模板和入口信任保持原样。FXP V3 的 TCP 承载偏好也不会写入纯 UDP 分配。

复测第一组需要本机预置的 Node 和 Nginx 镜像、授权的 FXP 2.2.126、OpenSSL 及从同架构官方 v2.2.0 包提取的两份外置驱动。第二组只在已备好[本地 Debian 实验室](linux-node-lab.md)和[入站测试依赖](next-plugins.md)的 Apple 芯片 Mac 上执行。脚本要求全部系统包位于缓存中，创建独立的临时客机并在结束后回收。

```sh
python3 -B scripts/test_selfservice_carriers.py --binary bin/hopaxis-linux-arm64 \
  --fxp "$HOPAXIS_FXP" --drivers "$VERIFIED_DRIVERS_DIR"
python3 -B scripts/lab_linux/self_destinations.py --binary bin/hopaxis-linux-arm64
```

## 订单、计量和重置

自助权益新购、续期、赠送、兑换、加量、同步与停止由现有商城订单事务驱动。权益本身无需虚构一条转发。涉及在用规则的变更等作业确认，失败按原订单路径补偿。各权益按独立共享池核销，套餐总速率在所有启用规则的实际入口间按整数向下均分。每个入口份额不足 1 Mbit/s 时拒绝扩大，避免零值变成不限速。用户仍受账户整体限制。

独立按量线路不可变成用户可编辑规则。管理员另发自助按量产品，客户先确认单价、计量方向和倍率。新席位等首条规则 10 分钟，同一账户同一产品占一个名额。停用保留名额，最后一条删除后等待至少 120 秒与账务核对。迟到样本沿用原授权和价格快照。按 UTC 日累计入口字节和计量方向、千分倍率、分/GiB 单价计算累计应付，扣除已结算差额。业务数据只计算入口一次。双浏览器均实测 RX 32,800 B、TX 77 B，临时费率 1,000,000 分/GiB、倍率 1，累计应付与实付均 30 分，待扣为零。测试仅操作临时数据库钱包。

管理员重置需填写原因并预演。范围 `display` 只改变展示基线，旧日补报保留在原始总量，重置当天从已知计数继续累计。`metered` 单独处理按量显示。`rule` 与 `grant` 分别更新规则额度或授权共享池的周期标识。新额度等节点确认，失败可回退。重置不撤销已入账金额，也不解除只读或人工停用。

### U10、A05、A06 与账户额度联合验收

`scripts/test_selfservice_combined.py` 使用两个分别注册、各自持久化身份和额度的真实 Node 进程。同一隔离 Linux 网络命名空间内有两个独立入口 IP，两台回显容器对每个应用字节各返回一个字节。每次收包都检查长度以及目标主机和端口标识。为缩短观察窗口，本次将两个测试节点设为实时通信。所有计量都取实际业务流量，不包含管理链路。控制器和 Node 分别正常停止后重新启动，未模拟硬件掉电。

客户甲用测试余额 1,000 分支付 150 分。重复提交只产生一笔订单，余额 850 分。订阅同时在两台入口预留 20001–20010，并开通十条双协议规则。另在 20070 使用手动授权，因此账户共管理 22 个入口实例。客户乙使用另一份授权占用 20080。

1. **单规则严格额度**覆盖 20001 的两台入口，仅下载，倍率 1.5。每台实际下载 131,072 B，共 262,144 B，扣量为 `262144 × 1500 ÷ 1000 = 393216 B`。两台不能各领整份额度。用尽后两台仅拒绝这一条，20002 仍可使用。
2. **付费订阅严格额度**覆盖十条规则，双向合计，倍率 1.25。两台各累计 524,288 B，合计上传和下载各 524,288 B。扣量为 `(524288 + 524288) × 1250 ÷ 1000 = 1310720 B`。20001 的原始字节已包含其中，不再叠加上一级加权结果。逐次检查授权总量 `held` 含已消费部分，满足 `consumed ≤ held ≤ quota`。付费规则全部受限时 20070 仍可用。
3. **账户总额度**包括付费和手动授权。两台通过 20070 各上传和下载 32,768 B，账户原始上传和下载各 589,824 B。扣量为 `(589824 + 589824) × 1500 ÷ 1000 = 1769472 B`。两台均回执暂停后，客户乙的业务仍通。仅为账户增加 98,304 B，两个严格池继续拒绝新请求。20070 用 UDP 上传并接收 8,192 B，新增账户扣量 24,576 B，余 73,728 B。账户限额按已上报计量触发，和两种严格额度的预授上限不同。本次逐次等候回执，不用该样本推断任意并发下的账户超额上界。
4. **每台入口的账户会话上限**设为 3 个 IP、5 个连接。第一台的四条有效双向连接来自三个地址，第四个来源的 TCP 和 UDP 都被拒绝。同一 IP 建立第五条后，第六条连接被拒。释放一个独占来源后新来源可接入。第二台同时观察到一个独立来源和连接。全部关断后两台回执为零。客户乙在相同来源地址仍独立可达。

| 观察时刻 | 20001 累计扣量 B | 十条订阅累计扣量 B | 账户累计扣量 B | 账户剩余 B |
|---|---:|---:|---:|---:|
| 每入口 IP、并发检查后 | 0 | 122,880 | 147,456 | 1,622,016 |
| 两个目标切换前后 | 98,304 | 286,720 | 344,064 | 1,425,408 |
| 控制器离线期间继续回显，恢复后补报 | 196,608 | 491,520 | 589,824 | 1,179,648 |
| 第一台 Node 重启后 | 196,608 | 491,520 | 589,824 | 1,179,648 |
| 20001 用尽 | 393,216 | 819,200 | 983,040 | 786,432 |
| 20002 继续转发 | 393,216 | 983,040 | 1,179,648 | 589,824 |
| 订阅用尽 | 393,216 | 1,310,720 | 1,572,864 | 196,608 |
| 账户用尽 | 393,216 | 1,310,720 | 1,769,472 | 0 |
| 仅增加账户上限，再完成一次 UDP 回显 | 393,216 | 1,310,720 | 1,794,048 | 73,728 |

管理员通过 `GET /api/v2/shared-quotas?service=<规则编号>` 和 `GET /api/v2/account-limits` 核对。门户使用 `GET /api/v2/portal/selfservice` 和 `GET /api/v2/portal/account-limits`，不暴露入口主机编号。受限规则隐藏不可用的对外地址，并叠加显示 `rule_quota`、`grant_quota`、`account_quota`。管理员仍可核对或修改限制。独立额度按原始字节计算是否还能转发，避免倍率取整后仅剩名义字节时误报可用。对应测试为 `TestSelfQuotaDisplayWeightedRemainder` 和 `TestSelfAccountQuotaPauseOnlyCurrentCycleAndVersion`。

本次证据为 `combined-{chromium,webkit}/results.json` 和 `combined-{chromium,webkit}.log`。其中 `states` 逐步保存原始值、两台已用和已授权额度、账户剩余和各级原因，`sessions` 记录来源与并发，`transfers` 保留实际收包标识。界面见同目录 `subscription.png`、`rule.png`、`account.png`。命令去掉 `--browser` 可只复现 HTTPS 接口及真实数据面。

首轮协议验证在客户乙两个入口的最后一批用量到达前读取了账户。其中一次只读到 6 次回显的 24,576 B。本轮收紧断言，等两个入口都完成上报，逐一与已收包记录对账。两种浏览器均记录 7 次完整回显，乙上传和下载各 28,672 B，甲的 12 个观察点在两次运行间一致。该用例发现并修正了门户在额度实际耗尽后仍显示可用地址的问题，计量与执行仍由原账户策略和共享额度实现。

## 请求、响应与旧数据

以下为隔离环境 `scripts/test_selfservice_next.py` 使用的 JSON 结构。账户、选项和请求键在此替换为示例值。IP 仅在测试容器的独立网桥内分配，不要从外网访问示例地址。调用方使用相应管理员或门户会话，POST 类型为 `application/json`，提交前读取 GET 返回的 `account`、`version` 和 `revision`。管理员 GET 用 `?account=<账户>` 选择账户。

管理员通过 `POST /api/v2/selfservice` 保存授权。模板编号为管理员目录中已核准的模板，客户请求只传其可见选项编号。

```json
{
  "account":"demo","version":0,"revision":2,"action":"grant",
  "grant":{
    "first":20000,"last":20099,"limit":3,"manual":true,"auto":true,
    "destination_mode":"custom","templates":[{"id":"private-template","label":"入口 A"}],
    "protocols":["tcp","udp","both"],"address_mode":"allow",
    "addresses":["45.244.171.3","45.244.171.4"],"target_ports":"443,8443-8446",
    "limits":{"quota_bytes":134217728,"direction":"total","reset":"never"},
    "max_targets":11,"allow_proxy":true
  }
}
```

客户通过 `POST /api/v2/portal/selfservice` 提交。首次设置 `preview:true` 返回 `{"status":"preview","port":20001,"count":1,"disabled":false}`。去掉 `preview` 再提交，同一操作重试沿用相同请求键。随后 GET 复核状态。

```json
{
  "account":"demo","version":1,"revision":2,"action":"create","key":"demo-request-0001",
  "name":"端口切换","source":"manual","template":"本人模板选项编号",
  "destination_mode":"custom","target_host":"45.244.171.3","target_port":8443,
  "protocol":"both","auto":true
}
```

- 提交响应例如 `{"status":"pending","id":"ss-示例编号"}`。待确认期间读到的仍是上一份已生效目录。确认后 `status` 变为 `succeeded`。用原 ID、新版本、`action:"update"`、`port:20001` 替代 `auto`，把 `target_port` 改成 443。明确启用 `auto:true` 时编辑也优先保留原端口。
- 传入自填和固定两种分支，或向 `stop` 附带目标，返回 HTTP 400 与 `{"error":"该操作不接受多余字段"}`。过期版本返回 HTTP 409 与 `{"error":"规则或授权已更新，请刷新"}`。不接受 JSON 重复字段、非规范字段、未知字段、混用分支、错误类型和空对象值。
- 旧方式如 `{"account":"demo","revision":2,"version":1,"action":"create","name":"旧固定落地","template":"本人模板选项编号","destination":"本人固定选项编号","port":20001}` 继续适用于旧固定授权。既有 KV 未指定模式时不自动开启自填。旧套餐不增加 `selfservice` 则仍按固定线路交付。
- `destination_mode:"multi"` 只接收 `targets`。结构为 `{"version":1,"strategy":"failover","items":[{"host":"45.244.171.3","port":8443},{"host":"45.244.171.4","port":443}]}`。其余策略有 `round_robin`、`random`、`ip_hash`。最多 11 个目标，还须符合 `max_targets`。每一项均复核权限。仅建连阶段允许切换，不能重放客户已发送的数据。
- `proxy` 可省略或为 `inherit`，授权后纯 TCP 可选 `off`、`v1`、`v2`。模板入站 PROXY 信任来源不会变更。自助授权撤回时重建规则的继承设置。

## 批量与文件

在「我的转发规则」按类型、授权、模板、个人组、状态和对外入口组合查找。选择「显示与排序 → 分类手工排序」，只保留业务类型筛选，即可拖动序号或点击序号跨页移动。普通客户可在「批量收藏」中选择名下订阅、按量、自助或只读代建线路，调整个人收藏。只读记录不会因此获得启停、删除、复制或导出权限。

选择可编辑规则后，在批量操作或导入时勾选「后台逐项执行」。先逐行核对再确认。界面每组最多 500 条，超大目录会缩小到每组 200 条，较大选择需分别确认。清单中的 `*` 表示随机选号，必须有相应授权。指定端口先核对，随机端口在预览时选定。预览不预占端口，若已被其他任务占用，该行失败，不会换号。原生 JSON 保留地址族和授权引用。JSON v2 单目标兼容字段需重新选择本人的来源、模板和协议，不接收管理策略。详见[批量管理线路](batch.md)。

任务提交后可关闭窗口。「后台任务」保存本人最近 16 条记录，队列满时需等待。不同账户可并行准备，每个账户按任务顺序执行，实际节点下发仍共用全局配置作业。每行在执行前重新核对原规则、授权、目标、端口、额度和计费条件。控制器重启后继续跟踪已下发的原作业。取消时可勾选待执行行，不勾选会取消全部尚未下发的行。正在下发或回退的作业继续，成功项保留。结束后可选择失败行、修正原始行号对应的内容、重新预览并确认。

门户在批量请求的 `batch` 内加 `"background":true`。任务记录使用 `POST /api/v2/portal/selfservice/tasks` 并提交当前 `account`。操作 `list` 列出本人记录，`read`、`cancel`、`retry` 还要传任务 `id`。取消和重试可用 `lines` 指定原始行号。重试只返回失败行草稿，仍须重新预览和确认。支持会话不可代办后台任务。


个人组操作独立于转发作业，删除分组只解除成员关系。预览 `action:"batch"` 时设置 `preview:true` 和 `batch:{"version":1,"rows":[{"line":1,"groups":["常用"],"rule":{"action":"create","name":"示例","source":"manual","template":"本人模板选项编号","protocol":"tcp","port":20001,"destination_mode":"custom","target_host":"45.244.171.3","target_port":443}}]}`。正式提交时带回预览的 `batch.ticket`。逐行指定端口优先，其次分配显式端口列表或范围。仅在授权并明确选择 `auto_fill` 时自动补齐。已指定的冲突端口保持失败。每批最多 500 行，请求体最多 2 MiB。默认接受项合并部署，共用回退边界。只对失败行重新预检，避免重复创建。

导出 JSON 使用下列格式。页面一次最多选择 5000 行，每 500 行分一片，单片文件上限 4 MiB。分片带相同的 `transfer` 与有序编号，可复核后合并或逐片导入。导入保留可编辑字段，重新验证所有授权。只读代建规则不允许导出为可编辑规则。

```json
{"format":"hopaxis.selfservice","version":1,"transfer":"demo","part":1,"parts":1,"rows":[
  {"name":"示例","source":"manual","template":"本人模板选项编号","template_label":"入口 A","protocol":"tcp",
   "port":20001,"destination_mode":"custom","target_host":"45.244.171.3","target_port":443,
   "proxy":"inherit","groups":["常用"],"paused":false}
]}
```

TXT 仅用于单目标，格式如 `20001:45.244.171.3:443`，IPv6 主机须加方括号，TXT 不保存授权、策略或组。ny 导入仅映射允许的名称、端口、目标、目标策略和出站 PROXY 选项。入口信任、凭据、其他账户、用量和权限字段一律不导入。

## 本机复现与回退

```sh
export GOTOOLCHAIN=go1.26.12 GOPROXY=off GOMAXPROCS=2
mkdir -p bin/next-release/self/tmp
export TMPDIR="$PWD/bin/next-release/self/tmp"
go test -p 2 -count=1 -v ./internal/control ./internal/planner ./internal/spec ./internal/driver -run '^Test(Self|TargetPolicy)'
go test -race -p 2 -count=1 ./internal/spec ./internal/planner ./internal/driver ./internal/control -run '^Test(Self|TargetPolicy|CommerceSelf|CommerceDirect)'
HOPAXIS_TEST_SELFSERVICE_UI=1 go test -p 2 -count=1 ./internal/control -run '^TestSelfServiceBrowser$'
HOPAXIS_TEST_TARGET_UI=1 go test -p 2 -count=1 ./internal/control -run '^TestTargetPolicyBrowser$'
node --test scripts/test_selfservice_transfer.mjs
python3 -Bu scripts/test_next_i18n.py --browser both
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -p 2 -buildvcs=false -o bin/next-release/self/controller-linux ./cmd/hopaxis
python3 -Bu scripts/test_selfservice_next.py --binary bin/next-release/self/controller-linux --browser chromium
python3 -Bu scripts/test_selfservice_next.py --binary bin/next-release/self/controller-linux --browser webkit
python3 -Bu scripts/test_selfservice_egress.py --binary bin/next-release/self/controller-linux --ipv6
out=bin/next-release/self
python3 -Bu scripts/test_selfservice_multi_entry.py --binary "$out/controller-linux"
for engine in chromium webkit
do
  python3 -Bu scripts/test_selfservice_paid_live.py --binary "$out/controller-linux" --browser "$engine"
  python3 -Bu scripts/test_selfservice_batch_ui.py --binary "$out/controller-linux" --browser "$engine"
  python3 -Bu scripts/test_selfservice_managed.py --binary "$out/controller-linux" --browser "$engine"
  python3 -Bu scripts/test_selfservice_relay.py --binary "$out/controller-linux" --browser "$engine"
  python3 -Bu scripts/test_selfservice_combined.py --binary "$out/controller-linux" --browser "$engine"
  python3 -Bu scripts/test_selfservice_upgrade.py --browser "$engine" --binary "$out/controller-linux" --previous "$out/upgrade/controller-aba2308-linux"
done
```

升级测试使用独立的旧版源码目录，先核对其对应 `aba2308`。在该目录执行 `GOTOOLCHAIN=go1.26.12 GOPROXY=off GOMAXPROCS=2 CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -mod=readonly -buildvcs=false -p 2 -ldflags "-X main.version=v2.2.0" -o "$old_binary" ./cmd/hopaxis`，其中 `old_binary` 为上述 `--previous` 所指的绝对路径。此次旧版 ARM64 测试文件 SHA-256 为 `0935edecf05e899ab7dd443ca75d7a87bd51c3bfd24ba479296aa0cf014f6232`。脚本只创建新的临时数据。首轮移动端测试在旧视图刷新的瞬间选中了即将替换的用量控件。现在等新目标和编辑按钮一起出现后再核对实时读数。

Docker 应预置本机架构的 `node:24-bookworm-slim`，脚本禁止拉取。amd64 环境改用 `GOARCH=amd64`。可选 `--drivers <本地驱动归档> --drivers-sha256 <独立可信摘要>` 追加真实 Realm/GOST 二进制测试。受控 DNS 从隔离容器内部解析，仅测试容器添加映射，宿主设置保持原状。所有连接由内部网桥中回显容器接收。外部支付仅使用隔离商户替身。结果位于 `browser-chromium/`、`browser-webkit/`、`selfservice-egress.json`。两次浏览器运行会覆盖顶层 `selfservice-e2e.json`，本次另存为各浏览器的 `results-v2.json`。

升级时先备份数据库与 Node，保持固定授权，逐台确认 `self-target-v1` 和需用的共享额度能力已协商，再发自填授权。升级中断时检查最近作业和已确认版本，不能假定未回执即未执行。回退前检查更新中心的自助告警。先禁用新版手动授权、下架产品，撤回或迁移新版规则，等待订单和作业结清，释放预占与按量名额，复核跨周期迟报和未结账款。旧版无法理解这些权限和出口限制。回退检查只读，不会自行删改客户业务。

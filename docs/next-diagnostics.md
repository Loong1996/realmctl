# 节点服务检测与客户排障

新功能在「监控与用量 → 服务检测」及「用户中心 → 消息与支持 → 网络测试」。原有监控与测速、相邻节点诊断和业务转发独立保留。节点通过 `health-probes-v1` 声明能力，双方协商后才传本机许可摘要、任务和回执。旧端不下发新任务，撤回协商时取消本机执行。SSE 只唤醒对应节点，未开启时使用原管理轮询。日常没有任务时不发送检查正文，许可未改变只确认一次。调度缓存只记到期时间，写事务先使缓存失效，回滚不保留未提交授权。

客户连接地址与采样、单独体检、固定域名、外部客户端和长时测速见[客户网络测试与授权测速](customer-network.md)。

## 功能入口和授权

| 编号 | 操作入口 | 主要请求 | 服务端与节点复核 |
|---|---|---|---|
| B03 | 服务检测 → 周期检查 | `GET /api/v2/health-probes?node=a`，POST 同路径，不附查询串 | 管理员、链路监控应用、协商、节点本机精确目标与管理地址保护 |
| B05 | 自助规则卡片或列表详情 → 自测与历史，或网络测试 → 本人规则 | `GET /api/v2/portal/network-tests?account=…&service=…`，POST 动作 `diagnose` | 当前账户、持有的有效自助授权 `allow_test`、实际代次、路径、额度、活动监听和出口限制 |
| B06 | 服务检测 → 独立主机授权，门户网络测试 → 独立测试台 | `GET /api/v2/health-probes/access?node=a` 与 POST，客户 POST `station/cancel` | 测试台总开关、主机、明确账户、有效的手动或产品授权 `allow_looking_glass`、本机精确目标与工具 |
| B07 | 独立主机授权 → 外部客户端测速，客户点击「启动 iperf3」 | 客户 POST `iperf3/cancel`，GET 网络测试列表读取状态 | B06 基础权限，再加每客户端授权、固定来源、本机地址和专用端口，校验速率、时长与流量预算 |
| B12 | 服务检测 → 公开服务检查 | `GET /api/v2/health-probes/public?node=a` 与 POST `settings/run/stop` | 独立总开关、管理员明确确认、固定服务清单、本机逐项许可、TLS 与地址族 |

以上管理端操作不开放给普通 API 密钥。客户接口还要求启用用户与套餐应用、本人有效会话和相符的账户。临时支持会话无权开始检测。每次 POST 使用 `application/json`，禁止携带未经允许的参数。账户切换、撤权、变更资源或重新登记节点后，旧审核信息不可代替当前授权。工作记录存入现有 KV，操作通过原审计链留痕，不另建数据库或外部任务队列。

## 本机许可

新装或升级后默认没有独立联网权限。由主机管理员在 Node 私有数据目录放置 `network-tests.json`，文件必须为普通文件，归本机服务账号或 root 所有，权限建议 0600，不使用软链接。先查看当前文件再合并修改，避免意外删除其他许可。文件上限 32 KiB，拒绝未知字段、重复键和非规范地址。若许可失效，独立测试保持关闭。变更经下一次读取和心跳上报，运行中的任务每秒检查撤权，已替换的客户授权需由管理员重新核对。已有业务转发不依赖该文件。

最小配置为 `{"version":1}`。以下示例只用于说明格式，尖括号必须换成本机管理者确认可检测的单个公网 IP、URL 和专用端口。没有授权的部分直接省略。勿把访问令牌、私密路径、登录信息或客户凭据写入许可。

```json
{
  "version": 1,
  "checks": [
    {"kind":"ping","target":"<服务 IP>"},
    {"kind":"tcping","target":"<服务 IP>:443"},
    {"kind":"https","target":"https://status.example.test/ready","address":"<固定服务 IP>"}
  ],
  "stations": [
    {"address":"<自管测试 IP>","port":443,"methods":["ping","tcping","traceroute","mtr"]}
  ],
  "iperf3": [
    {"address":"<节点本机 IP>","port":29080,"client":"<客户端固定 IP>","seconds":35,"mbps":6,"mib":4}
  ],
  "public_services": ["youtube"]
}
```

- `checks` 最多 32 项。TCPing 的 IPv6 地址加方括号。HTTP/HTTPS 许可必须同时指定完整 URL 和将要连接的 IP。仅支持 HEAD，不携带 Cookie、凭据、查询串或代理环境变量，不跟随跳转。保留原始 Host、TLS 主机名与系统信任验证，响应头上限 16 KiB。间隔 10–86400 秒，单次超时 200–10000 毫秒且短于间隔，连续失败及成功各 1–20 次。HTTP 检查要填写预期状态码。每日实际开销取决于检查次数和外部响应。
- `stations` 最多 16 个精确目标。TCPing 额外指定一个获准端口，其他方式无需端口。禁用私网、回环、保留地址、管理地址和本机地址。节点文件只接受单个 IP。管理员可在独立主机授权中用 `grant.domains` 为已勾选目标绑定一个完整自管域名。测试台固定连接对应 IP，不查询 DNS。每账户至少间隔 10 秒，每小时不超过 60 次。每主机串行执行。Ping 与 TCPing 采样 3 次。Traceroute 和 MTR 最多 12 跳、15 秒、8 KiB 原始输出。只调用受信任路径中的系统 ELF 程序，环境和参数固定，缺少权限或工具时按实际状态返回。页面只呈现序号、已收与已发、平均延迟、丢包比例和波动。
- `iperf3` 最多 8 个客户端许可。滚动一小时内每账户最多申请 12 次，每主机最多 24 次。地址和来源必须同一地址族且不相同，端口 1024–65535，时限 10–90 秒，速率 1–100 Mbit/s，字节上限 1–128 MiB。使用节点本机真地址与业务池之外的独立端口，预检冲突还覆盖监听、NAT 和计费预留。Linux 系统工具需由管理员预装，程序和系统目录必须归 root，拒绝可被非持有者改写的程序、软链和 setuid。没有运行依赖时保持关闭，不会自动下载。仅接受该来源的单条 TCP 上传，控制流和数据流必须匹配同一会话。复制页面给出的标准命令，确认仍在有效期内后，在获准客户端执行。不能附加 UDP、反向、并行多流或自选服务器参数。接收进程只绑定本地回环，外部短时监听由 Node 持有。人工停止、撤权、异常退出或过期将关闭套接字。重启不会重放上次已领取的测速租约。管理连接失效时受本地到期上限约束。
- `public_services` 仅接受 `netflix`、`disney`、`youtube`、`spotify`、`bilibili`、`bahamut`、`abema`、`tiktok`、`gemini`、`grok`、`chatgpt`、`claude`。仅公开 HTTPS 入口，按地址族验证全部 DNS 候选再连接固定 IP，使用原域名验证证书。只取最多 64 KiB 内容，不执行脚本、登录、播放或绕过限制。HTTP 200 仅代表入口可达。只有明确的文字或地区状态元数据才会报告可用或受限，没有确认信号时保留未知。地区只有在明确报告时才显示。已完成结果允许缓存 60–86400 秒，记录最近 8 次任务，网络错误不重复当作有效命中。后台关闭总开关会取消待执行检查。

## 回执、告警与故障定位

B03 每项保留最近 120 次结果。手动复测不改变连续失败或成功计数，也不送入地址联动。自动检查以稳定事件编号去重，变更配置会更换摘要，暂停和删除会清除自动告警。未上报、能力不支持、策略撤销、证书错误、超时和 HTTP 状态不符单独记录。只有另获授权的 Ping 或 TCPing 才能由主机联动模块选作条件。HTTP 故障、公开服务结果、客户自测不会授权变更供应商地址。

B05 不接受用户额外输入的目标、节点、端口或拓扑。入口检查验证本机实际运行的监听、额度和准入状态。中继和出口按当前业务路径拆段，统一考虑主备、完整分支和共享前缀。最终目标需匹配该规则及 Node 实际监听，自定义落地还需明确批准单个 IP 与端口，域名要求匹配完整名称且解析地址限于获准的单个 IP 列表。外部托管、不能经受控路径检测的专用网络或不安全的固定目标返回未覆盖，不会绕行直连。UDP 单协议只报告主机连通性。各段时延独立，成功段平均值不能解释为客户端端到端延迟。失败率仅统计已执行的网络段，入口状态和未知区段不计入。门户保留最近 7 天、同一路径最多 24 次结果，账户总共最多 64 条任务索引。目标、拓扑、授权或分配代次变化后拒绝旧记录。工单引用在提交时重新核对账户、服务与当前授权，只发送结果编号和脱敏摘要。

## 接口样例

所有编号均为示例。必须从同一会话的 GET 读取真实版本与当前可见选项，不能跨账号复用。

```json
{"node":"a","action":"save","version":1,
 "check":{"alias":"就绪检查","endpoint":{"kind":"https","target":"https://status.example.test/ready","address":"<已批准 IP>"},
          "interval":60,"timeout_ms":3000,"expected":204,"failures":3,"recoveries":2}}
```

B03 编辑携带 `check.id`。其他动作使用 `id`、`version` 和 `pause/resume/retest/delete`。测试台管理员先核对本机许可及客户权益，再用 `switch` 设置总开关，用 `save` 保存当前主机 `local` 许可摘要、`grant.alias`、`grant.accounts`、已选 `grant.targets` 及 `grant.clients` 账户和测速许可配对。撤销主机使用 `remove`。B12 的 `settings` 和 `run` 需显式确认，服务名仅传已批准的枚举，地址族为 4、6 或 0（双栈）。

客户 POST 分别使用下列结构。查询本人可用主机和最近任务使用 `GET /api/v2/portal/network-tests?account=<用户>`。

```json
{"account":"用户","action":"diagnose","key":"request-example-01","service":"ss-本人规则","revision":7}
```

```json
{"account":"用户","action":"station","key":"request-example-02","station":"本人主机引用","method":"tcping","target":"<已批准 IP>","port":443}
```

```json
{"account":"用户","action":"iperf3","key":"request-example-03","station":"本人主机引用","client":"获准客户端引用"}
```

```json
{"account":"用户","action":"cancel","key":"request-example-04","station":"本人主机引用","id":"本人测试编号"}
```

## 隔离验收

证据位于 `bin/next-release/self/`，两种浏览器分别保留截图和结果。未向真实公开站点、商户或第三方主机发起探测。B12 页面截图来自本机隔离样本，不代表任何在线服务的真实地区状态。

| 编号 | 脚本与本机证据 | 结果 |
|---|---|---|
| B03 | `scripts/test_health_probes.py`，`health-{chromium,webkit}/` | 非特权 Linux Node 与临时 HTTPS 服务，证书主机名、204、503、超时、302 未跟随、真实 TCPing 和 ICMP Ping、暂停、手动复测、文件撤权 |
| B05 | `scripts/test_customer_diagnosis.py`，`diagnosis-{chromium,webkit}/` | 4 个真实 Node、两账户、GOST 必经中继和两个备用出口路径。授权 DNS 目标端口改为未监听端口后两个终点均拒绝，旧代次失效。门户提交并查看 C17 脱敏工单 |
| B06 | `scripts/test_network_station.py`，`station-{chromium,webkit}/` | 内部网桥 IPv4 和 IPv6 Ping、TCPing。非特权 Linux 实际运行 traceroute、MTR 到指定 IPv4 回显容器。撤权后不可见，旧引用拒绝。解析器另测多跳和丢包 |
| B07 | `scripts/test_network_iperf.py`，`iperf-{chromium,webkit}/` | Debian iperf3 3.12 单源 TCP 客户端。两端各接收 1,490,944 字节。手动停止、占用、错误来源、超时及进程强制退出再启动均清理端口。最终一轮 Chromium 宿主计数 35,093 → 1,569,597，WebKit 34,703 → 1,568,687。两次业务入口均为 32,807 → 32,807，中转保持 0 |
| B12 | `TestHealthPublicEvidence`、`TestHealthPublicTLSSealed`、`TestHealthPublicAdministration`、`TestHealthPublicBrowser`，`public-{chromium,webkit}/` | 测试解析器将 12 项服务与两种地址族的 24 次请求全部固定到本机临时 TLS，检查跳转不跟随、双栈候选和证书。浏览器使用模拟 Node 回执，覆盖七种状态、历史和移动端 |

以下命令要求预先准备本机 Docker、随本机架构的 `node:24-bookworm-slim`、Python Playwright、Chrome/Chromium 和 WebKit。下列 `$out/debian` 为预置的 ARM64 只读离线验收材料。包括 Bookworm 的 `InRelease`、`main/binary-arm64/Packages.xz` 与其中列示的 `traceroute mtr-tiny iperf3 libiperf0 libsctp1 libssl3 libjansson4 libncurses6` 软件包。测试脚本不下载，不安装宿主软件。使用临时无标签镜像，校验 Debian 密钥环签名、目录和包摘要，仅提取指定 ELF 和依赖，执行后删除镜像。未提供工具时可去掉独立测试台命令的 `--debian`，覆盖缺少依赖的状态。实际 iperf3 组合必须有预置包。

```sh
export GOTOOLCHAIN=go1.26.12 GOMAXPROCS=2 GOPROXY=off
out=bin/next-release/self
mkdir -p "$out/tmp"
export TMPDIR="$PWD/$out/tmp"
go test -race -p 2 -count=1 ./internal/{control,node,spec,observe,planner,driver} -run '^Test(CustomerDiagnosis|Health|SelfExternal)'
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -p 2 -buildvcs=false -o "$out/controller-linux" ./cmd/hopaxis
for engine in chromium webkit
do
  python3 -Bu scripts/test_health_probes.py --binary "$out/controller-linux" --browser "$engine"
  python3 -Bu scripts/test_customer_diagnosis.py --binary "$out/controller-linux" --browser "$engine"
  python3 -Bu scripts/test_network_station.py --binary "$out/controller-linux" --browser "$engine" --debian "$out/debian"
  python3 -Bu scripts/test_network_iperf.py --binary "$out/controller-linux" --browser "$engine" --debian "$out/debian"
  HOPAXIS_TEST_PUBLIC_BROWSER=$engine HOPAXIS_TEST_PUBLIC_CAPTURE="$PWD/$out" go test -p 2 -count=1 ./internal/control -run '^TestHealthPublicBrowser$'
done
```

回退前先停用各项自动检查和两个独立总开关，核对活动检测、残留监听、客户端权限及未读回执，再移除本机独立许可。若旧端没有对应能力，等待原授权过期后再操作，不将缺少上报视为通过。

## A13 独立隧道探测与实际承载测速

原有「监控与测速」分段和整链独立端口测试继续保留。新入口「监控与用量 → 隧道与承载测速」基于模板列出每个入口、必经中继、备用中继和出口组合，也可检测已有的受管 WireGuard 邻接关系。无需创建客户线路或固定落地。控制器、各节点必须同时协商 `carrier-check-v1` 和 `health-probes-v1`。旧节点和未单独允许的路径显示原因，不自动回退成直连。

1. 管理员核对模板和传输类型，打开「检查许可」。按页面所列地址选择独立高位端口，避免业务监听、NAT、预留端口和其他测试端口。要求每个成员有已登记的明确单播地址。托管 WireGuard 仅使用已授权相邻对端和端口，不能绕过私网。
2. 将所选路径的 `carriers` 条目合入各参与节点的 `network-tests.json`。每台节点批准相同的完整分支。不同分支可以共用必经中继，但会分别审批。所有参数都在节点本地复核。缺少许可、工具、连接中断或授权过期时不接通。
3. 页面分别显示运行时、各节点本机授权、检查启用状态和最近实测结果。启用检查可设置 5–1440 分钟的握手计划，0 表示仅手动检查。确认和启动分开，预览绑定当前会话、分支、版本、授权和费用影响，90 秒失效。全控制器一次执行一个承载测试。手动停止或配置变化时通知参与节点清理临时资源，管理失联后本机最多约 8 秒开始终止，普通任务最长 38 秒，长测依所选时长延长至最多 88 秒。
4. 选「预览检测」发送双端认证握手，选「预览测速」指定协议、速率和时长。每方向 1–30 秒，超过 5 秒需所有参与节点声明 `observe-speed-30-v1`，每方向最多 128 MiB。TCP 最高 100 Mbit/s，UDP 最高 50 Mbit/s。接收端先准备，必经成员全部就绪才触发发送。测试按实际上行、下行分别显示平均与采样峰值、时长、实收字节和 UDP 丢包与波动。测试使用单独的运行时、凭据、计数器和目标，遵循本次批准的 GOST、FXP、Nginx Stream 或 WireGuard 路径。宿主网卡会记录流量和协议开销，客户账单只看原有业务入口。该结果不覆盖客户端到入口、出口到客户目标、业务连接迁移和客户限速。
5. 刷新页面自动恢复在途显示。已结束的任务可以回看曲线或导出 JSON，手动取消也保留已收到的样本。查看历史时，拓扑或本机许可变化后旧结果不能代表新路径。关闭某个检查计划不会删除业务线路。控制器只持久化非敏感任务摘要，重启不重发旧会话密钥。必要时先停止活动测速再更换承载或回退。

管理员 GET `/api/v2/observe/carriers` 返回 `revision`、`version`、`branches`、`active` 和 `history`。POST 同路径，用 `enable` 或 `disable` 控制单个分支。为 `enable` 提交 GET 的 `branch` 编号、`signature`、两个版本、`protocol`、`minutes` 和 `confirm:true`。预演可以按下面的格式提交。

```json
{"action":"preview","branch":"分支编号","signature":"配置摘要","revision":7,"version":1,"protocol":"udp","mode":"speed","profile":{"mbps":2,"seconds":1}}
```

确认使用 `{"action":"start","ticket":"本次预览票据","confirm":true}`。停止使用 `{"action":"stop","id":"当前任务编号"}`。不接受客户目标或任意监听参数。

| 受控测试 | 实际结果 | 证据 |
|---|---|---|
| 真实 GOST | 零客户规则，入口经必经中继访问两个获准出口，TCP 各方向 250,000 B，UDP 各方向 249,600 B。停止后端口释放，换承载旧结果失效 | `a13-gost.log`、`carrier-{chromium,webkit}/` |
| FXP V2 UDP 2.2.126 | 两个必经中继和两个出口，实际 TCP 和 UDP。断开中继后报告离线，无直连替代 | `a13-fxp.log` |
| Nginx Stream | TLS TCP 和独立 UDP 真实双向收发。首轮隔离测试在立即重启进程时遇目录锁，改用在线重读本机许可后通过 | `a13-nginx-online.log` |
| 标准 WireGuard、ForwardxWG | 直接私网、GOST 正向、反向回连均验证 TCP 和 UDP，分别使用受管私网与已验证兼容运行时 | `a13-wg.log`、`a13-forwardxwg.log` |
| 三容器真实客户对照 | 实时模式下，入口、必经中继与出口主机分别多记录 1,231,837、2,300,020、1,193,206 字节。原业务入口 32,807 字节、中继 40,643 字节、出口 36,648 字节均不变。测速前后客户请求可正常回显 | `carrier-accounting.json`、`a13-accounting.log` |
| 同一链路的自适应上报 | 等待 299.3 秒后，控制器上的主机计数分别增加 1,271,200、2,320,735、1,209,601 字节。该轮原业务入口 32,807 字节、中继 40,642 字节和出口 36,648 字节均不变。另核对独立接口原始计数。首轮门户复查时测试客户端复用了空闲超时的连接，保留登录会话并新建 HTTPS 连接后重跑通过 | `carrier-accounting-adaptive.json`、`a13-accounting-adaptive-final.log` |

使用 `sh scripts/test_carrier_checks.sh gost`，其他模式为 `fxp`、`nginx`、`wg`、`forwardxwg`。只用本机已有镜像和经授权的 Linux 运行时。FXP 需指定兼容文件 `HOPAXIS_FXP`，ForwardxWG 需同时提供 `HOPAXIS_FORWARDXWG` 和独立可信的 `HOPAXIS_FORWARDXWG_SHA256`。其他组合仍受各自版本、主机许可、地址族及依赖限制。浏览器验收使用 `python3 -Bu scripts/test_carrier_ui.py --binary "$out/controller-linux" --browser chromium` 或 `--browser webkit`。实际网卡对照使用 `python3 -Bu scripts/test_carrier_meter.py --binary "$out/controller-linux"`。加 `HOPAXIS_TEST_CARRIER_ADAPTIVE=1` 可在默认自适应模式下覆盖可能延后至 300 秒的宿主计数。默认的 80 秒实时观察窗口不适于这种空闲周期。

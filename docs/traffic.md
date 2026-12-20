# 系统自检、流量统计与配额

要看公网出口用了多少流量，先在转发机上选公网网卡。想按客户使用的端口统计，选「客户端侧」。想看这台机器与目标服务器之间的流量，选「下一跳侧」。这些数字适合运维观察、预警和限额。与云服务商对账时，应使用合同约定的计费方向、接口和字节口径。

![流量与配额，面板示例数据](images/fleet-traffic.webp)

## 系统自检

在运行 `serve` 的服务器上执行。第一条命令只读检查，可以在第一次启动前使用。第二条输出便于脚本读取的 JSON。

```sh
sudo ./realmctl doctor
sudo ./realmctl doctor --json
```

自检包括系统、架构、内核、Realm 文件、网卡计数器、nftables、IPv4 和 IPv6 的 iptables 工具、systemd、SSH 客户端、解包与校验工具和 CA 证书。规则探测使用检查模式。看到某个可选工具缺失时，先核对实际启用的功能和可用后端。

| 测试环境 | 已验证的范围 |
|---|---|
| Debian 12、13，Ubuntu 24.04，CentOS Stream 9，Rocky Linux 9 | ARM64 容器，共用宿主 Linux 内核。真实 Realm TCP 和 UDP 转发、nftables 计量、网卡选择、历史、重启与配额 |
| Debian 12，无 `nft` 命令 | 独立 iptables-legacy 和 ip6tables-legacy，IPv4 与 IPv6 转发、计量与恢复 |
| Debian 13 ARM64 虚拟机 | 使用独立的 Debian 内核和 systemd。SSH 安装、回环管理、远程配额、服务重启、异常退出、跨重置日自动恢复、整机重启与重新配对 |
| Debian 13 和 CentOS Stream 9 的最小系统镜像 | 使用 apt-get 和 dnf 安装缺少的工具，断网后再次检查，没有重复安装 |

这份记录限定于表中组合。CentOS Linux 7/8、其他版本、AlmaLinux、OpenVZ 和裁剪内核仍要逐机检查。预编译包面向 Linux amd64、arm64 和 ARMv7。手动启动 `serve` 不依赖 systemd，SSH 自动部署和 `service install` 需要 systemd。

### 补齐依赖

确认清单后，可任选一个入口。

- 本机执行 `sudo ./realmctl doctor --install`。程序按当前系统和计量配置选择软件包。独立 Realm 程序用 `sudo ./realmctl realm install` 下载，也可在设置里指定已有路径。
- 用本机管理员密码登录，打开「设置 → 系统自检」或「流量统计 → 计量设置 → 系统自检」。核对软件包，确认后安装。任务由 `serve` 运行，关闭弹窗后可重开查看状态。个人访问码、配对控制器和第三方应用都不能调用安装接口。
- 在已授权的管理机上执行 `sudo ./realmctl ssh install --manage --meter --deps edge-b`。把 `edge-b` 换成已核对主机密钥并加入 [SSH 清单](fleet.md#通过-ssh-批量安装)的主机。`--meter` 开启被控机端口计量，`--deps` 允许从被控机的软件源补齐缺失工具。只执行 `ssh check` 不安装任何软件。
- 使用支持 `doctor` 的发布版安装脚本时，`REALMCTL_INSTALL_DEPS=1` 可在程序校验成功后调用自检安装。需要 root 和可用的软件源。下载脚本本身仍需 curl 或 wget，核对安装包需要 sha256sum。

本机安装识别 apt-get、dnf、yum 和 apk。后两种只验证了命令构造。系统工具来自当前软件源，例如 nftables、OpenSSH 客户端、tar、coreutils 和 CA 证书。安装不执行全系统升级，不主动切换已有防火墙策略。无外网的目标机应事先备齐工具和[离线安装包](fleet.md)，省略 `--deps`。通过 SSH 重新配对不会自动替换旧版程序。

工具齐全但计量不可用时，检查内核和 `CAP_NET_ADMIN`。传统 iptables 在容器中还可能需要 `CAP_NET_RAW`。检查系统是否允许读取 `/proc/net/dev`，以及 nft 的 JSON 和命名计数器是否可用。仅安装软件无法补齐容器被移除的能力。

## 选择统计范围

在「全局视图 → 流量统计」依次选择服务器、范围和口径。点击下方的端口或目标会切换趋势，图表可拖动，键盘可用方向键读取数值。旧节点保留原整机和规则读数，升级对应被控机后才会出现新配置入口。

| 口径 | 接收 RX | 发送 TX | 常见用途 |
|---|---|---|---|
| 整机网卡 `host` | 所选网卡收到 | 所选网卡发出 | 估算某个公网接口用量，包含 SSH 和其他服务 |
| 客户端侧 `client` | 客户端上传到本机监听端口 | 本机返回给客户端 | 按监听端口统计上传和下载 |
| 下一跳侧 `upstream` | 目标返回本机 | 本机发往目标 | 查看后端链路用量 |
| 双侧合计 `combined` | 两侧接收相加 | 两侧发送相加 | 查看同一次转发占用的两段流量 |

举例来说，客户端发来 1 GiB 数据，本机再把这份数据发给目标，客户端侧接收与下一跳侧发送各约 1 GiB。双侧收发合计约 2 GiB，还会受协议头、应答和重传影响。一天的起点和月份都按被统计服务器本地时间计算。

### 网卡和后端

端口计量默认关闭，整机计量单独运行。用本机管理员账号点击「计量设置」，可选择全部非回环网卡、排除虚拟网卡或手选接口。公网地址可能在虚拟接口、隧道或绑定接口上，建议先核对实际出口。选中同一链路的多个层次可能重复计算。切换网卡只影响之后的统计。

```sh
sudo ./realmctl traffic settings
sudo ./realmctl traffic settings --interfaces eth0
sudo ./realmctl traffic settings --backend auto
sudo ./realmctl traffic on
sudo ./realmctl traffic
```

`--interfaces` 也可填 `eth0,eth1`、`physical` 或 `all`。`--backend` 可填 `auto`、`nft`、`iptables`，与防火墙过滤方式分别设置。自动选择在没有已接管计数器时优先尝试 nftables，并兼容纯 iptables。切换前先结算旧计数器。旧工具突然被卸载时应先恢复它，完成结算之后再切换。

```sh
sudo ./realmctl traffic report --scope server --side host
sudo ./realmctl traffic report --scope target --ref 10.0.0.12 --side upstream
sudo ./realmctl traffic report --scope port --ref 443 --side client
sudo ./realmctl traffic report --scope rule --ref 1234abcd --side combined
```

`report` 返回 `total`、`days` 和 `months`。存在已知缺口时，`incomplete_days` 列出相关日期。`rule` 按当前规则 ID 查阅，包含可沿用的旧版客户端数据。`port` 跟踪数字端口，包括这个端口在新版计量中历次被重新分配后的用量。目标按规范化后的主机名或 IP 分组。旧版没有采集的维度不会从整机用量倒推。

## 月度配额

点击「添加配额」或已有配额。选择范围、方向、上限、每月重置日、预警比例和超额处理。下图使用示例数据。

<img src="images/traffic-quota-mobile.webp" width="330" alt="在手机上设置目标主机配额和每月重置日">

以下分别设置整机网卡发送量预警、某目标的客户端总量预警，以及监听端口的下载配额。第三条在实际达到上限时会暂停转发，请按实际需求选择 `warn` 或 `pause`。

```sh
sudo ./realmctl traffic quota set --scope server --side host --direction tx --limit 2TB --day 1 --warn 80 --action warn
sudo ./realmctl traffic quota set --scope target --ref 10.0.0.12 --side client --limit 500GiB --day 15 --warn 85 --action warn
sudo ./realmctl traffic quota set --scope port --ref 443 --side client --direction tx --limit 100GiB --day 31 --warn 90 --action pause
sudo ./realmctl traffic quota list
```

- `server` 默认使用整机网卡，也能按全机转发流量统计。`target` 和 `port` 默认使用客户端侧。除整机网卡外，其余口径都需要端口计量。
- 默认重置日为每月 1 日，预警线为 80%，方向为收发合计，超额时只告警。`1GB` 是 1,000,000,000 字节，`1GiB` 是 1,073,741,824 字节。命令行可直接给整数字节。
- 相同范围、对象、口径和方向对应一条配额。重新 `set` 会替换这条配额的设置，省略的可选参数恢复默认值。历史数据保留，本周期已有用量会计入新配额。调低上限或改重置日可能立即触发暂停。
- 按被控机本地时间零点重置。选择 31 日时，短月取最后一天。下一次采样会重新计算并恢复没有其他限制的已启用规则。手动关闭的规则不会被打开。
- 端口配额跟随端口号，目标配额覆盖同一目标的所有端口，包括后来增加的规则。配额在所属机器上保留，复制规则、迁移、导出和还原转发配置都不会把其他机器的配额或用量带过来。
- `pause` 只控制 realmctl 管理的转发。整机配额触发时暂停该机全部相关转发，不关闭 SSH、面板或其他服务。Realm 重新加载转发配置可能短暂影响同进程的其他连接。若无法安全应用含暂停限制的新配置，旧进程会停止，系统随后重试并显示同步错误。
- 采样间隔通常约 3 秒，达到阈值后才执行动作。高速传输可能超过上限。计量不完整会有提示，只有已记录的用量达到上限才会触发暂停。建议先运行一个观察周期，再为实际执行留出余量。
- 本机管理员可调整网卡、后端和计量开关。配对的「可管理」账号可编辑授权服务器的配额。「只读」「仅启停」账号不可改配额。多管理端修改同一版本时，后提交者需要重新读取。

解除上述端口限制需要指定同一方向。只有撤掉全部使用转发流量的配额后才能执行 `traffic off`，整机网卡配额可继续使用。

```sh
sudo ./realmctl traffic quota remove --scope port --ref 443 --side client --direction tx
```

## 统计精度和恢复

- 整机数据来自 [Linux 接口计数器](https://docs.kernel.org/networking/statistics.html)。端口统计使用 [nftables 命名计数器](https://netfilter.org/projects/nftables/manpage.html) 或 [iptables-save 的计数输出](https://man7.org/linux/man-pages/man8/iptables-save.8.html)。计量链没有放行或丢弃动作，也不读取业务内容。端口计量排除回环链路。
- 收发字节包含 IP 和传输层头。重传、分片、网卡卸载和过滤顺序会影响结果。iptables 的 `mangle` 计量可能包含稍后被防火墙拦截的包。对不同后端、应用有效载荷、物理网卡及运营商账单，不能保证数值相等。
- 下一跳使用解析后的地址、端口和协议匹配。其他进程访问相同目的端点也可能被计入。域名轮换、解析失败以及长连接继续使用旧地址可能产生偏差。多条规则共用下一跳时，按整机和同一目标只计一次，不把共享用量重复分给单端口。多个域名解析到同一个端点时，归属不明确的部分只进入整机转发汇总。
- nftables 使用独立的 `inet realmctl_meter` 表。iptables 使用 `mangle` 中的 `RCTL_METER_IN`、`RCTL_METER_OUT` 和独立计数链。规则变更沿用未变化的计数器，先结算再清理失效对象。异常清空计量规则后会尝试恢复。显式切换后端、链被外部清空和停机期间仍可能有缺口。
- 正常退出先停转发，再结算最后一次采样。每次采样原子写入增量及绝对位置，约每五分钟、跨日或重要变更时合并完整历史。同一内核和网络命名空间中的异常重启可根据仍在的计数器恢复。系统重启后重新建立基线。断电、计数器被重置或存储写入失败可能丢失最后一段，跨日恢复的增量按采样日归档。
- 保留最近 93 个有记录的日期、24 个有记录的月份及累计值。备份时建议先停止服务，保留同一份 `data/traffic.json` 和可选的 `data/traffic.recent.json`。记录损坏时程序保留原文件并报告异常。请先备份再进行人工恢复。

转发规则、目标和端口的累计项在移除后仍随日、月历史或配额引用保留。最后一项引用退出后，完整保存时清理。查看[磁盘与日志说明](operations.md#磁盘占用)。

## 如何核对

[隔离回归脚本](../internal/meter/testdata/README.md)使用真实 Realm 回显。每次发送 32 个 1,024 字节的 UDP 数据报。IPv4 每方向预期为 `32 × (1024 + 20 + 8) = 33,664` 字节，IPv6 为 `32 × (1024 + 40 + 8) = 34,304` 字节。脚本还检查规则变更、正常退出、强制退出、预警、暂停、共享端点和链修复。TCP 使用回显内容及收发字节下界验证，不预设分段大小。

`--during-edits` 在发送 4,096 个 UDP 数据报时分 8 次添加其他转发规则。原来一次单进程测试收到 4,069 个回包。使用按端口更新后，nftables 与传统 iptables 的 IPv4、IPv6 四组隔离测试各收到 4,096 个回包。IPv4 每方向记录 4,308,992 字节，IPv6 每方向 4,390,912 字节。测试也让同一条 TCP 连接跨过其他端口的改动、暂停和单进程意外退出。上述数字仅说明这组实测的转发和计数结果，不保证公网零丢包。查看[会中断哪些连接](operations.md#规则热更新)和[写满保留周期的容量示例](operations.md#磁盘占用)。

第三方应用可通过 [Open API 的流量和配额字段](integration-protocol.md#流量和配额)读取授权范围内的数据。还可查看[深色统计页](images/traffic-dark.webp)。

# realmctl

通过面板、命令行或第三方应用管理本机和已授权服务器上的 realm 转发。每台服务器独立运行、保存和应用自己的配置。支持直接配对、SSH 隧道或专用会话、被控端主动连接和 SSH 批量安装、升级与失败回滚。

```
来源 → 这台机器（realmctl + realm）→ 下一跳
```

每台转发机各放一份。如果只有 A 能访问内网的 B，在 B 上授权 A 后，从 A 的面板切换到 B 即可管理 B。B 可以同时授权多个管理端，A 也可以管理多台被控服务器。服务器管理默认关闭。

**[下载最新版本](https://github.com/Loong1996/realmctl/releases/latest)** · [一键安装](#一键安装) · [日志、磁盘占用与 API 安全](docs/operations.md) · [v0.11.1 发布说明](docs/releases/v0.11.1.md)

**[第三方接入与独立应用密钥](docs/open-api.md)** · [OpenAPI 3.1.1](internal/web/openapi.yaml) · [Python / TypeScript / PHP 客户端](sdk/README.md) · [OAuth、Webhook 与出站连接器](docs/integration-protocol.md)

**[多跳线路、审批与健康检查](docs/paths.md)** · [NodeInject 4.0 对接](docs/xboard-integration.md) · [升级与恢复](docs/releases/v0.4.0-upgrade.md) · [隔离验证结果和限制](docs/verification-paths.md)

**[接管旧版并原地升级](docs/adoption.md)** · **[多机管理与 SSH 批量安装](docs/fleet.md)** · [批量升级与回滚](docs/fleet.md#批量升级与回滚) · [跨机拓扑](docs/images/fleet-topology.webp) · [流量趋势](docs/images/fleet-traffic.webp) · [手机拓扑](docs/images/fleet-mobile.webp)

**[系统自检与流量配额](docs/traffic.md)** · [深色统计页](docs/images/traffic-dark.webp) · [手机配额设置](docs/images/traffic-quota-mobile.webp)

**[多对多配对和多端口配置](docs/servers.md)** · [管理关系图](docs/images/management-graph.webp) · [手机路径图](docs/images/routes-mobile.webp)

**[面板自启、固定账号与 SSH 密码登录](docs/console.md)** · [面板使用说明](#使用面板) · [手机界面](docs/images/panel-mobile.webp) · [深色界面](docs/images/panel-dark.webp) · [操作体验评估与改进记录](docs/panel-review.md)

![多机全局总览，离线示例数据](docs/images/fleet-overview.webp)

## 线路管理

打开「全局总览 → 线路管理 → 新建线路」，选入口服务器、填监听端口，需要时点「添加中转」，最后填落地地址和端口。预览会列出每台服务器的变更，确认后按下游优先顺序执行。

**管理员和已获授权的应用都可以直接使用服务器的对外地址**，所有下一跳和落地目标默认直接允许，无需提前逐台登记业务资料。地址缺失时点这一跳的地球图标补全。没有端口池时，中转端口可留空沿用入口端口。已登记的端口池与第三方授权范围继续生效。

![按实际流向选择入口、中转和落地](docs/images/route-quick.webp)

[手机操作](docs/images/route-quick-mobile.webp) · [服务器地址与检测](docs/images/route-server-mobile.webp) · [多跳、共享、审批和批量修改](docs/paths.md)

## 用自己的应用管理转发

只使用 realmctl 自带面板时，无需启用第三方接口或创建应用。在管理机的[「设置 → 第三方 API」](docs/console.md#第三方-api)选择直接对外访问、反向代理或仅本机。首次配置预选直接对外访问，确认启用前保持仅本机。直连默认[自动签发和续期](docs/console.md#直连证书)，只需填写域名或 IP、端口。调用方首次接入时导入面板下载的 CA，也可以选 Let’s Encrypt 或自定义证书。「应用接入」签发独立凭据并限制每个应用可访问的服务器和操作。新建应用默认有效 30 天，也可选择「永久有效」。命令行创建或更新应用时可使用 `--permanent`。

`serve` 常驻提供 Open API v1。面板关闭时，运维平台、脚本和机器人仍可通过应用密钥调用。第三方只连接管理端 A，A 沿用已经配好的 mTLS、SSH 或反向连接管理 B。B 和 C 的授权彼此独立。

例如，在已运行新版 `serve` 的机器上签发一个本机只读密钥并运行示例。请使用能访问该实例数据目录的系统账号，密钥文件必须是新文件。

```sh
./realmctl app grant dashboard --server local --scope servers:read,rules:read --ttl 24h --key-out ./dashboard.key
python3 sdk/python/example.py --key-file ./dashboard.key --server local
```

**「完整管理」包含全部 22 项第三方 API 权限**。按需授权时，选「自定义」直接勾选，或先点「全选」再取消不需要的权限。升级保留旧应用的授权范围。原有规则管理权限可在「编辑权限」里手动升级。[查看完整管理](docs/images/apps-full.webp) · [查看自定义清单](docs/images/apps-custom.webp)

在[「应用接入 → 新增应用」](docs/open-api.md#在面板里分配权限)选一次权限预设，即可按分组选择多台服务器。比如给值班机器人选「启停管理」，在「批量指定规则」输入 `443,22001-22099`，再选「全部可见，仅操作匹配规则」。它就能查看规则，但只能启停匹配的监听端口，看不到目标地址。需要先审批时，打开「操作需要审批」。

应用接入默认不新增网络监听，跨机请使用[专用 HTTPS 入口或出站连接器](docs/open-api.md#跨机接入)。不要公开原来的 8687 控制接口。使用发布包前可通过 `realmctl app help` 检查是否支持。

![应用接入，隔离环境的示例数据](docs/images/apps-overview.webp)

## 添加服务器和转发

在「服务器管理」点本机旁的铅笔，或打开本机「设置 → 编辑本机名称」，即可设置 [本机别名](docs/servers.md#本机名称)。命令行也可用 `sudo ./realmctl peer name "上海入口"`。别名保存在这台机器上，不会修改系统主机名、连接地址或其他管理端的备注。

1. 在「全局总览」或「服务器管理」点 **添加服务器**。首次通过 SSH 添加时就能填[中文别名](docs/images/ssh-alias.webp)，例如「东京中转 · 01」。有 SSH 账号就选「通过 SSH 添加」，已有一次性配对码可以直接使用，内网设备也可以主动连接管理端。
2. 在「服务器管理」点服务器旁的地球图标，填一次常用对外 IP 或域名。普通转发和新建线路都能复用，也可在此开启线路健康检测。SSH 地址与业务地址相同时，所有者可以选择带入主机地址。
3. 在「全部规则 → 添加转发」选择 **转发服务器** 和 **下一跳服务器**。选一个已有服务即可带入业务地址、端口和协议，也可以手动填写。手动添加时，下一跳端口留空表示与监听端口相同。

[添加服务器图解](docs/console.md#在面板中) · [选择服务器和端口](docs/servers.md#选择转发服务器和下一跳) · [授权与有效期](docs/open-api.md#应用有效期)

## 批量接入服务器

**已接管但提示「配对未完成」？** 先升级管理端 A。用本机所有者账号打开「全局总览 → 批量升级 → 继续配对」。核对主机、权限和目录后确认，A 会通过已保存的 SSH 登录信息更新 B 并配对。若没有待配对记录，选择「接管」并勾选 B 即可。[查看恢复步骤](docs/adoption.md#继续上次未完成的配对)

**B 已经手动安装了旧版？** 先把管理端 A 的核心服务和面板更新到 v0.11.1。在「全局总览 → 批量升级 → 接管」选择 B，将「接管后配对」设为「自动配对 · 可管理」，点「检查并预览」。核对原程序目录、数据目录和版本后再确认。此前提示「发现已有服务或安装目录」的目标也可从失败页直接进入「接管已有安装」。

![接管目标机前核对原程序和数据目录，示例数据](docs/images/adopt-review.webp)

首次接管使用与 A 相同的版本。确认后在 B 备份原程序、配置和服务单元，沿用原路径。程序切换会重启目标服务，自检失败会尝试恢复旧程序。B 已有配对会保留，后续可直接升级或回滚。仅支持可核实身份、运行于 Linux systemd 的 `realmctl.service`。详见[接管条件、预览和回滚](docs/adoption.md)。

如果 A 已运行本版 `serve`，而 B 和 C 只开放 SSH 和业务端口，可在 A 一次完成安装和配对。目标机需 Linux、systemd 和可执行管理命令的 root 或免交互 sudo 账号。两端使用 v0.6.1 或更新版本自动配对时，即使目标机设置了 `AllowTcpForwarding no`，也可使用 realmctl 专用 SSH 会话，无需修改 sshd 或开放公网管理端口。下列地址均为示例。

**直接用 SSH 账号密码**。在「全局总览 → 添加服务器 → 通过 SSH 添加」填写主机别名、地址、端口和账号，通过目标机控制台核对指纹，输入密码后点「保存并检查」。根据检查结果确认添加或预览接管。使用命令行也可以完成这四步。

```sh
sudo ./realmctl ssh allow 香港入口 root@192.0.2.15:56530 --password
sudo ./realmctl ssh test 香港入口
sudo ./realmctl ssh check 香港入口
sudo ./realmctl ssh install --manage 香港入口
```

`ssh allow 别名 用户@主机:端口` 只添加一条记录。中文别名中有空格时请加引号，后续命令直接沿用该别名。省略 `--password` 时使用系统 OpenSSH。也支持 `--alias 别名 --user 账号 --host 地址 --port 端口`。旧脚本一次添加多台请加 `--batch`。已有旧条目、私钥、密码轮换和跳板配置见[操作示例](docs/console.md#在命令行中)。

**批量使用系统密钥**。确保运行 `serve` 的系统用户能通过 SSH 密钥登录，并已核对每台目标机的主机密钥。

```sh
sudo ./realmctl ssh allow --batch edge-b ops@edge-c.example.org:2222
sudo ./realmctl ssh check edge-b ops@edge-c.example.org:2222
sudo ./realmctl ssh install --manage --group 内网 edge-b ops@edge-c.example.org:2222
```

也可仅执行第一行，再进入「全局视图 → SSH 安装」勾选目标。新安装使用 `/opt/realmctl`，被控端只在回环接口监听管理端口。发现已有服务时会停止新安装，可继续[接管已有安装](docs/adoption.md)。支持批量读取 `hosts.txt` 和管理端预备离线安装包，详见[安装指南](docs/fleet.md#通过-ssh-批量安装)。

如果需要在被控端开启端口计量，可在 `ssh install` 后加 `--meter`。再加 `--deps` 可从目标机的软件源安装缺少的系统工具。已备齐依赖的离线部署可省略 `--deps`。

从 v0.3.0 起，在「全局总览 → 批量升级」预览版本和顺序。也可在 A 执行 `sudo ./realmctl ssh upgrade --dry-run edge-b ops@edge-c.example.org:2222`，确认后去掉 `--dry-run`。首台通过自检后才继续。仅更新由 SSH 安装或已接管的 realmctl 程序，失败时尝试恢复该机原版本。[适用条件、手动回滚和中断恢复](docs/fleet.md#批量升级与回滚)。

## 流量与配额

在「全局视图 → 流量统计」选择服务器、目标主机或端口。先用「计量设置」选公网网卡，按需开启端口计量。点击「添加配额」可指定重置日、预警比例和超额处理。默认只告警。选择自动暂停后，被控机独立执行，关掉面板也会生效。

```sh
sudo ./realmctl doctor
sudo ./realmctl traffic on
sudo ./realmctl traffic quota set --scope port --ref 443 --limit 500GiB --day 15 --warn 80 --action warn
sudo ./realmctl traffic quota list
```

`doctor` 只做检查。确认清单后可用 `sudo ./realmctl doctor --install` 补齐依赖。Linux 可使用 nftables 或独立的 iptables 计量。客户端侧、下一跳侧和整机网卡各有统计范围，双侧合计会包含一次中转的两段流量。请先核对[统计口径与系统实测范围](docs/traffic.md)，避免用转发统计直接结算云厂商账单。

![流量趋势与月配额，离线示例数据](docs/images/fleet-traffic.webp)

## 转发与来源

![按目标机器查看转发路径，示例数据](docs/images/routes-map.webp)

默认开启防火墙管理。新规则继承全局白名单，也可以[只放行指定来源](docs/fleet.md#规则级白名单)。编辑来源时勾选「仅供指定规则使用」即可避免它进入全局名单。

- 来源 IP、网段直接放行。0.0.0.0/0 表示全部 IPv4 来源，::/0 表示全部 IPv6 来源
- 来源域名按间隔解析，默认 60 秒，解析到的 IP 才放行。解析失败时继续放行上次成功的地址，直到下一次解析成功
- 转发端口就是规则里的监听端口，不用再单独加一份端口白名单
- 这些监听端口上来源不在名单里的新连接会被丢掉
- 匹配的来源集合为空时，该端口拒绝外部新连接
- SSH（22）、面板端口、本机控制端口 8687、已配置的服务器管理端口和运行中的独立应用接口端口不能用于转发

下一跳可以是 IP 或域名。域名交给 realm 自己解析。来源域名的变化只改防火墙，不重启 realm。转发配置改变时会重写 `realm.toml`。从 v0.3.0 起，Linux 默认按端口更新，改动下一跳会重启对应端口，其他端口保持运行。自动模式超过 64 条启用规则时会切换至单进程。请用 `./realmctl reload` 查看实际模式，参阅[更新方式和断流范围](docs/operations.md#规则热更新)。

## 一键安装

适用于 Linux amd64、ARM64 和 ARMv7。通过 [GitHub Release](https://github.com/Loong1996/realmctl/releases/latest) 安装最新稳定版。默认目录为 `~/realmctl`，下载并校验程序后才替换，保留 `data/` 和已有可执行的 Realm。默认只安装程序。需要开机自启时可选下面的常驻安装方式。

```sh
curl -fsSL https://github.com/Loong1996/realmctl/releases/latest/download/install.sh | sh
cd ~/realmctl
sudo ./realmctl doctor
```

**新机同时安装核心服务和常驻面板**。以下命令需要 root 和运行中的 systemd。初始面板监听 `127.0.0.1:8686`。固定密码在终端隐藏输入，请通过 [SSH 隧道访问](docs/console.md#把管理面板设为开机自启)。

```sh
curl -fsSL https://github.com/Loong1996/realmctl/releases/latest/download/install.sh -o install.sh
sudo env REALMCTL_HOME=/opt/realmctl REALMCTL_INSTALL_PANEL=1 sh install.sh
cd /opt/realmctl
sudo ./realmctl panel account set admin
```

**已经有 `update` 命令**时，在原程序目录备份程序和数据，执行 `sudo ./realmctl update`。从 v0.6.0 首次升级，如需镜像加速，执行 `sudo env REALMCTL_MIRROR=auto ./realmctl update`。按提示重启核心服务，重新打开面板。重启可能中断现有连接。

**使用脚本升级现有安装**时，先备份程序和 `data/`。以下命令固定到 v0.11.1。把 `install_dir` 和 `data_dir` 改为实际程序和数据目录，核对预览及备份后再执行最后一行。

```sh
curl -fsSL https://github.com/Loong1996/realmctl/releases/download/v0.11.1/install.sh -o install-v0.11.1.sh
less install-v0.11.1.sh
install_dir="$HOME/realmctl"
data_dir="$install_dir/data"
REALMCTL_HOME="$install_dir" REALMCTL_DATA="$data_dir" REALMCTL_VERSION=v0.11.1 REALMCTL_CHECK_ONLY=1 sh install-v0.11.1.sh
REALMCTL_HOME="$install_dir" REALMCTL_DATA="$data_dir" REALMCTL_VERSION=v0.11.1 sh install-v0.11.1.sh
```

脚本核对本机程序的 SHA-256。如果提示流量主文件超过 112 MiB 或近期增量超过 16 MiB，请先阅读[升级与恢复](docs/releases/v0.4.0-upgrade.md)，核对计量历史。相同构建会跳过程序下载和替换，依然按选项处理 Realm、依赖和补全。在 SSH 托管目录中，脚本与批量升级和回滚共用文件锁。已有服务请在维护窗口重启 `serve`，重新打开 `panel`。使用 systemd 默认单元时，确认工作目录无误后执行 `sudo systemctl restart realmctl.service`。随后运行 `sudo ./realmctl reload` 核对实际规则更新方式。

| 选项 | 含义 |
|---|---|
| `REALMCTL_CHECK_ONLY=1` | 只预览版本、架构、安装目录和计划。默认读取官方校验清单，不下载程序、不写入安装目录、不安装依赖或补全 |
| `REALMCTL_VERSION=v0.11.1` | 选择指定版本。省略时使用最新正式版 |
| `REALMCTL_HOME=/opt/realmctl` | 指定程序目录。省略时使用当前用户的 `~/realmctl` |
| `REALMCTL_DATA=/var/lib/realmctl` | 指定数据目录，默认使用安装目录下的 `data/`。显式安装服务时将此路径传给服务，不迁移数据 |
| `REALMCTL_INSTALL_REALM=auto` | 默认仅在缺少可执行的 Realm 时安装。`always` 强制安装配套版本，`never` 跳过 |
| `REALMCTL_INSTALL_SERVICE=1` | 启用核心服务。已有服务须由相同目录和程序生成。重启正在运行的核心服务另加 `REALMCTL_RESTART_SERVICE=1` |
| `REALMCTL_INSTALL_PANEL=1` | 启用核心与常驻面板。支持 `REALMCTL_PANEL_LISTEN`、`REALMCTL_PANEL_HTTPS=1`、`REALMCTL_PANEL_TLS_NAME` 或配套的 `REALMCTL_PANEL_CERT` 和 `REALMCTL_PANEL_KEY` |
| `REALMCTL_ENABLE_API=1` | 启用核心与独立应用接口。必填 `REALMCTL_API_ORIGIN=https://api.example.org`。`REALMCTL_API_LISTEN` 默认 `127.0.0.1:9443`，由同机反向代理提供 HTTPS。非回环地址默认自动生成证书 |
| `REALMCTL_API_TLS=auto` | 使用本地 CA 签发和续期。选 `acme` 时需先阅读 [Let’s Encrypt 订户协议](https://letsencrypt.org/repository/)，同意后显式设置 `REALMCTL_API_ACCEPT_TERMS=1` 并确保公网可验证 TCP 80 |
| `REALMCTL_API_CERT`、`REALMCTL_API_KEY` | 使用自定义证书和私钥文件绝对路径，与自动证书选项互斥 |
| `REALMCTL_INSTALL_DEPS=1` | 使用本机软件源补齐缺失的系统工具，需 root。默认关闭，也可在安装后执行 `sudo ./realmctl doctor --install` |
| `REALMCTL_COMPLETION=0` | 跳过 Bash 补全安装 |
| `REALMCTL_MIRROR=auto` | 默认先尝试内置 HTTPS 镜像，下载或校验失败会换源，最后回到 GitHub。设为 `direct` 仅直连，也可指定单个 HTTPS 镜像前缀 |
| `REALMCTL_SHA256` | 仅配合指定版本，使用从可信渠道核对的对应架构二进制 SHA-256，跳过清单下载 |

从 v0.6.1 起，`update` 和安装脚本默认使用 `auto`。镜像只能提供公开程序包，会看到下载请求和来源地址。安装脚本本身和官方 `SHA256SUMS` 仍从 GitHub 取得。需要完全直连时，使用 `sudo env REALMCTL_MIRROR=direct ./realmctl update` 或 `REALMCTL_MIRROR=direct sh install.sh`。无法获取官方清单时，请用[离线包](https://github.com/Loong1996/realmctl/releases/latest/download/realmctl-offline-linux.tar.gz)或使用独立核对过的固定版本和摘要。

脚本本身需要 curl 或 wget、sha256sum、awk 和常用系统工具。`realmctl update` 也只信任官方校验清单。`realmctl realm install` 使用程序内固定的上游版本和摘要。跨版本升级请先核对[备份与回退步骤](docs/operations.md#升级备份与回退)。

**离线使用**　下载 [Linux 离线包](https://github.com/Loong1996/realmctl/releases/latest/download/realmctl-offline-linux.tar.gz) 和 [校验文件](https://github.com/Loong1996/realmctl/releases/latest/download/SHA256SUMS)，核对压缩包后解压。在 `realmctl-offline` 目录运行 `sh prepare.sh`。包内含三种架构的程序、Realm v2.9.6 原始压缩包、源码、使用说明和 SDK。第三方也可单独下载 [SDK 压缩包](https://github.com/Loong1996/realmctl/releases/latest/download/realmctl-sdk.zip)。

## 目录

```
~/realmctl/
  realmctl     # 这个程序
  realm        # 官方 realm，可由 realmctl realm install 下载
  data/        # 第一次运行生成
    state.json
    peer-identity.pem  # 使用服务器互联后生成，包含本机私钥
    panel-https.pem    # 使用自签名 HTTPS 时生成，包含独立私钥
    api-tls/           # 自动签发的证书和私钥，备份时加密保存
    api-listener.json  # 独立 API 配置，停用时为 api-listener.disabled.json
    integrations.json  # 应用、授权、回执和投递队列，包含敏感信息
    app-audit.jsonl    # 应用审计记录
    workflows/         # 业务资料、线路、审批、执行回执与健康样本
    panel-account/     # 固定登录账号与密码校验值
    panel-mfa/         # 可选的面板 TOTP 验证设置，包含敏感信息
    ssh_hosts          # 系统 OpenSSH 目标
    ssh-profiles/      # 别名、加密凭据和本机密钥，备份需单独保护
    ssh_jumps.json     # 可选的目标与跳板关系
    ssh-upgrade.json   # 最近一次已执行的批量升级或回滚
    history/           # 最多 50 份配置快照，合计最多 64 MiB
    traffic.json       # 流量历史、计数器基线与缺口日期
    traffic.recent.json # 两次完整保存之间的增量，合并后移除
    alerts.json        # 告警记录
    realm.toml
    realm.log          # Realm 标准输出
    realm.stderr.log   # Realm 标准错误
    log-archive/       # 每个流最多保留 3 份归档，旧版超大日志单独保留
```

无论在哪个目录执行，数据都在可执行文件旁边的 `data/`。要用别的位置：`--data` 或环境变量 `REALMCTL_DATA`。

执行 `sudo ./realmctl storage` 可查看运行日志、审计、流量和历史的磁盘占用。两类 Realm 运行日志分别按 8 MiB 滚动，合计最多 64 MiB。从 v0.4.0 起，流量记录另设 128 MiB 写入上限。旧版大日志、手工备份和系统日志另计。详细限制见[长期运行说明](docs/operations.md#磁盘占用)。

## 在服务器上

改防火墙、监听 443 这类端口时用 root。下面假设程序在 `~/realmctl/realmctl`。

`sudo ./realmctl serve` 在前台运行。按 Ctrl+C 会停止转发并结算流量。Linux 上守护进程意外退出时，受管的 realm 子进程会收到终止信号。长期运行建议使用 systemd，避免 SSH 断开后服务停止。

要断线还在、开机还在，装成 systemd 服务。它马上启动，指向当前这个文件，不搬动程序：

```bash
cd ~/realmctl
sudo ./realmctl service install
```

取消是 `sudo ./realmctl service uninstall`。数据还留在 `data/`。

服务起来之后再加规则：

```bash
sudo ./realmctl allow add domain home.example.com
sudo ./realmctl allow add ip 203.0.113.10
sudo ./realmctl rule add --listen 0.0.0.0:443 --remote 10.0.0.8:8443
```

只在当前终端里临时看，可以用 `sudo ./realmctl serve`。这个窗口不能关。

需要常驻面板时，在安装核心服务后执行以下命令。未设置固定账号时，用 `sudo ./realmctl panel password` 在可信终端查看本次临时口令。

```sh
sudo ./realmctl panel install
sudo ./realmctl panel status
```

也可仅临时打开面板。

```bash
sudo ./realmctl panel
```

未配置固定账号时，临时面板会在终端打印地址和本次随机口令。按 Ctrl+C 后面板关闭，口令失效。

## 使用面板

面板随 Go 程序一起编译，脚本、样式、图标和背景均从本机加载。要体验本地修改，请使用[自己编译](#自己编译)生成的程序。安装脚本下载已发版的文件。

新安装的临时面板默认监听 `127.0.0.1:8686`。已有机器保留保存的地址。未启用 HTTPS 时使用明文 HTTP。远程访问请使用[HTTPS 和个人账号](docs/fleet.md#https-与个人账号)，或只监听回环地址，通过 [SSH 隧道](https://man.openbsd.org/ssh.1#L)访问。

使用自有证书时指定 `--cert` 和 `--key`。内网自签名模式可用 `sudo ./realmctl panel --https`，启动时请核对终端打印的指纹。浏览器与面板的 HTTPS 证书和机器间的 mTLS 配对证书独立。

如果选择 SSH 本地转发，临时运行时在服务器的程序目录执行下面的命令。已运行常驻面板时跳过这一步。

```bash
sudo ./realmctl panel --listen 127.0.0.1:8686
```

在自己的电脑上另开终端，把 `user@server` 换成服务器的 SSH 登录地址，建立隧道。

```bash
ssh -N -L 127.0.0.1:8686:127.0.0.1:8686 user@server
```

用浏览器打开 `http://127.0.0.1:8686`，输入固定管理员账号和密码、本次临时口令或个人访问码。使用固定账号时，标签页只保存会话令牌。退出登录不会停止转发，也不会关闭面板。临时使用结束后在启动面板的终端按 `Ctrl+C`，再关闭隧道。

「全局视图」支持分组、跨机搜索、拓扑、按日或月查看流量及离线告警。打开服务器会回到「单机视图」。可在转发规则中批量启停、修改目标和跨机迁移，在「事件记录 → 配置历史」预览变更、恢复或导入导出。详见[多机操作说明](docs/fleet.md#全局视图)。

- **总览** 显示已启用的路径、上次同步时间和最近事件。图中的来源数按去重后的 IP 和网段统计，域名可以解析出多个地址。侧栏数字统计保存的条目，包含已停用的条目。
- **转发规则** 可按名称、端口、地址或备注搜索。点铅笔编辑，点开关启停，点地址复制。添加和编辑时可以在主机栏粘贴 `主机:端口` 或 `[IPv6]:端口`。
- **白名单** 支持 IP、网段和来源域名。域名解析失败时可查看上次成功的时间和地址。放行全部来源、移除最后一个有效来源等操作会提示影响。
- **事件记录** 支持按级别和关键词筛选最近 200 条事件。时间按浏览器所在时区显示。
- **服务与登录** 查看核心、面板和独立 API 状态，配置开机自启、监听端口、证书、账号及动态验证码。[桌面界面](docs/images/console-services.webp) · [深色手机版](docs/images/console-dark.webp) · [SSH 账号密码](docs/images/console-ssh-mobile.webp)
- **设置** 可调整对外访问地址、防火墙、流量计量和离线监测。在「高级设置」中调整 DNS、规则更新方式、程序路径、日志和超时。面板监听范围在「服务与登录 → 面板」修改，重启面板生效。主题和玻璃浓度仅保存在本浏览器。

在「设置 → 网络与防火墙」可选填一次[对外访问地址](docs/servers.md#对外访问地址)。例如填 `edge.example.com` 后，这台服务器的所有规则都会用该域名和各自的监听端口生成可复制的地址。留空也能正常转发。允许哪些客户端连接由白名单和防火墙决定。

刷新按钮仅读取数据。**立即同步** 会重新解析来源域名，并尝试应用已保存的配置。改动生效中的转发配置可能重启 realm。**配置预览** 显示按当前配置生成的内容，实际应用结果请结合页面告警和事件记录判断。

## 用 A 管理内网里的 B

两台都运行本版 `serve`。在 B 的程序目录执行下面的命令，把示例地址换成 B 的内网 IP。只向受信任的管理端开放此 TCP 端口。没有 `--manage` 时只授予查看权限。

```sh
sudo ./realmctl peer listen 10.0.0.2:8688
sudo ./realmctl peer invite --manage
```

在 A 的面板点「服务器管理 → 添加服务器 → 使用配对码」，粘贴 B 生成的一次性配对码。也可在 A 执行 `sudo ./realmctl peer connect --name 内网中转-B` 后粘贴。B 不需要开启网页面板。授权其他管理端时为每台分别生成新的配对码。

切到 B 后，在「转发规则」选择「多端口配置」，可以一次保存多条指向同一目标的映射。支持 `1443:443/tcp` 和 `8000-8003:9000-9003/udp` 等写法。详见[授权、撤销与批量编辑](docs/servers.md)。

## 串两台

这里描述实际业务流量的两跳转发，单独建立管理关系不会创建这些规则。每台都要放行来源，把监听端口转到下一跳。

第一台放行来源，下一跳指向第二台：

```bash
sudo ./realmctl allow add domain home.example.com
sudo ./realmctl rule add --listen 0.0.0.0:443 --remote 第二台公网IP:443
```

第二台只放行第一台，下一跳指向目标机器：

```bash
sudo ./realmctl allow add ip 第一台公网IP
sudo ./realmctl rule add --listen 0.0.0.0:443 --remote 目标IP:目标端口
```

## 防火墙

默认自动选择：有 `nft` 用 nftables，否则用 iptables。有 ipset 时来源地址放进集合。可以在设置里改成 `nft`、`iptables` 或 `off`。

**升级提示**　如果使用 iptables 和 ipset，升级前请核对已有的 `0.0.0.0/0` 或 `::/0`。旧版可能保存成功却未能写入 ipset。新版修复后，启用的全网段条目将允许该地址族的所有来源访问相应转发端口。详见[兼容性说明](docs/panel-review.md#本次修复的操作问题)。

机器上如果开着 firewalld 或 ufw，来源过滤仍由 realmctl 做，同时会在 firewalld / ufw 中按来源和转发端口添加相应的放行规则，避免后面再被丢掉。不会清空原来的防火墙规则。

具体后端取决于内核、工具和权限。已在 Debian 12/13、Ubuntu 24.04、CentOS Stream 9 和 Rocky Linux 9 的隔离环境验证。iptables 防火墙路径需要 `ip6tables`。旧版 CentOS 和其他发行版先执行 `sudo ./realmctl doctor`。

## 命令

```
realmctl version
realmctl serve
realmctl panel [--listen 127.0.0.1:8686] [--https] [--tls-name 名称] [--cert 证书 --key 私钥]
realmctl app help
realmctl app list
realmctl app pending
realmctl app audit
realmctl ssh list
realmctl panel install|configure|status|start|stop|restart|enable|disable|uninstall
realmctl panel account set admin
realmctl panel account status|disable
realmctl panel password
realmctl api status|enable|disable|cancel|ca|cert
realmctl ssh allow edge-b root@192.0.2.15:56530 --password
realmctl ssh test edge-b
realmctl ssh allow - < hosts.txt
realmctl ssh check - < hosts.txt
realmctl ssh install --manage --meter [--deps] --group 内网 - < hosts.txt
realmctl ssh adopt [--pair keep|read|manage] [--dry-run | --confirm] [--parallel 1] - < hosts.txt
realmctl ssh upgrade [--dry-run] [--parallel 1] [--version current|latest|vX.Y.Z] - < hosts.txt
realmctl ssh rollback [--dry-run] - < hosts.txt
realmctl ssh status [--refresh]
realmctl reload [auto|ports|single]
realmctl peer list
realmctl doctor [--install] [--json]
realmctl storage [--json]
realmctl mfa status|enable|disable [账号 ID]
realmctl ssh jump [目标机 前置机]
realmctl traffic [on|off]
realmctl traffic settings [--backend auto|nft|iptables] [--interfaces all|physical|eth0,eth1]
realmctl traffic report --scope server --side host
realmctl traffic quota list
realmctl traffic help
realmctl status
realmctl sync
realmctl rule list
realmctl rule add --listen 0.0.0.0:443 --remote 10.0.0.2:8443
realmctl rule enable 规则ID
realmctl rule disable 规则ID
realmctl rule rm 规则ID
realmctl allow list
realmctl allow add ip 203.0.113.8
realmctl allow add cidr 203.0.113.0/24
realmctl allow add domain home.example.com
realmctl allow enable 来源ID
realmctl allow disable 来源ID
realmctl allow rm 来源ID
realmctl dns
realmctl dns set 119.29.29.29 223.5.5.5
realmctl dns interval 60
realmctl update
realmctl completion install
realmctl realm install
realmctl service install
```

`version` 打印当前这个程序的版本。`status` 也会带上。面板侧栏和登录页同样显示。程序文件和服务里的版本不一样时，`status` 把两行都打出来。

升级时，旧版的默认 DNS 列表仍会自动迁移。使用本版 `dns set` 或面板设置手动指定的 DNS 将保留。

`dns set` 换成这台机器能问到的 DNS。来源域名和 realm 的下一跳域名都用这份名单。默认是腾讯 `119.29.29.29` 和阿里 `223.5.5.5`。面板的「设置」里也能改。

`update` 默认从镜像下载最新的 realmctl，核对官方 SHA-256 后换掉当前程序。`data/` 不动。已经装了 systemd 服务时，会询问是否马上重启，直接回车就是重启。没装服务时，前台的 `serve` 要自己重新开。

`completion install` 给 bash 加上 Tab 补全。装好后执行 `source ~/.bashrc`，或重新登录。`realmctl` 和 `./realmctl` 后面按 Tab。

`realm install` 下载官方 realm v2.9.6 的 musl 包到程序目录。已经有 realm 时，在设置里填它的路径。

`serve` 在前台跑。长期运行用 `service install`。

服务没在跑时，命令仍会把规则写进 `data/state.json`，下次 `serve` 或 systemd 服务起来再应用到 realm 和防火墙。

## 自己编译

本版使用 Go 1.26.12 构建。首次编译需能获取 `go.sum` 锁定的 Go 模块，或提前准备好模块缓存。发行版程序无需安装 Go。Go 及 `golang.org/x/crypto`、`x/sys`、`x/term` 的许可见 [Go Authors 许可](docs/LICENSE-Go.txt)。

```bash
ver=$(git describe --tags --always --dirty 2>/dev/null || echo dev)
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath \
  -ldflags "-X realmctl/internal/version.Version=${ver}" \
  -o realmctl ./cmd/realmctl
```

arm64 把 `GOARCH` 换成 `arm64`。也可以用 `make linux-amd64`、`make linux-arm64`、`make linux-armv7`。

## 发版

对已验证提交推送未使用的 `vX.Y.Z` 标签。GitHub Actions 会校验、测试、构建三个架构的二进制，按固定摘要验证上游 Realm 并试运行离线包。发布附件包括三个程序、`install.sh`、`realmctl-offline-linux.tar.gz`、`realmctl-sdk.zip` 和 `SHA256SUMS`。如存在 `docs/releases/<标签>.md`，使用该文件作为发布说明。

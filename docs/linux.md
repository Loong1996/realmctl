# Linux 原生部署

**使用 v2.18.0 的新节点**，请先读[新机一次粘贴接入](onboarding.md)。无需在目标机提前下载下方安装器，已有生产服务仍按匹配版本的维护步骤处理。

每台机器使用同一个 `hopaxis` 程序。只装管理面板就选 `controller`，只负责转发就选 `node`，管理机也参与转发就选 `both`。即使在同一台机器上，Node 仍然单独登记、独立运行。控制器停止后，Node 继续处理最后一次成功下发的配置。

## 宿主机 BBR

使用带 `setup-bbr.sh` 的新版发行包安装 Node 后，原生服务保留低权限，宿主机辅助服务只接收本机绑定的控制器签名任务。两个 BBR 授权缺省均为 `1`，安装时内核参数保持原样。可在 `/etc/hopaxis/node.env` 设置 `HOPAXIS_ALLOW_BBR=0` 禁止写入，或设置 `HOPAXIS_ALLOW_BBR_PERSIST=0` 禁止启动文件操作。修改后重启节点。详见[一键开启 BBR 和恢复](bbr.md)。

## 选择更新方式

下方下载命令针对已发布的 v2.18.0。首次迁到含[更新中心](update-center.md)的版本时，先保留原程序和数据备份。新版标准 systemd 管理面板在全新安装时自动启用更新服务。可用 `--no-updates` 或 `HOPAXIS_ALLOW_UPDATES=0` 关闭。已有环境、精简版和 HA 需单独核对。Linux 正式版 Node 默认允许按需升级。参阅[节点默认授权](node-permissions.md)。启用后日常操作请在面板执行，手工替换引导程序前先核对[受管版本记录](node-update-recovery.md)。

## 安装文件

支持 Linux amd64、arm64、armv7。需要 `curl`、系统 CA 证书、`sha256sum`、`install` 和常用 shell 工具。示例服务使用 systemd 247 及以上版本。先在新目录下载目标版本，再核对安装脚本。

```sh
mkdir -m 700 hopaxis-v2.18.0 && cd hopaxis-v2.18.0
base=https://github.com/Loong1996/HopAxis/releases/download/v2.18.0
curl -q -fsSL --proto '=https' --proto-redir '=https' "$base/install.sh" -o install.sh
curl -q -fsSL --proto '=https' --proto-redir '=https' "$base/SHA256SUMS" -o SHA256SUMS
awk '$2=="install.sh"||$2=="*install.sh"' SHA256SUMS | sha256sum -c -
```

确认校验通过，再从下表选一条命令。所有文件来自同一个发布页，SHA-256 用于核对完整性。也可以通过另一个可信渠道预先核实清单。安装器不会配置防火墙、停掉旧服务或自动启动进程。

| 场景 | 命令 |
| --- | --- |
| 只装程序，手动管理 | `sudo sh install.sh` |
| 独立管理机 | `sudo sh install.sh controller` |
| 转发机 | `sudo sh install.sh node` |
| 管理机兼任转发 | `sudo sh install.sh both` |
| 转发机另需外置 Realm 和 GOST | `sudo sh install.sh node --drivers` |

主程序在 `/usr/local/bin/hopaxis`，服务定义在 `/etc/systemd/system/hopaxis-*.service`。`--drivers` 依赖 `tar`、`gzip`，会校验并安装两个固定版本的上游程序及许可至 `/usr/local/lib/hopaxis/`。内置转发和 GOST 共享隧道无需额外安装。详见[驱动能力和限速](drivers.md)。

## 选择服务管理器和全局命令

本节用于含 `hopaxis-manage-linux.py` 的新版完整发行包。旧发布包仍按对应版本说明操作。先独立核验发行包、脚本与清单，把 `HOPAXIS_VERSION` 设置为包内程序版本。在解压的 `hopaxis/` 目录中，以下示例任选其一。

```sh
sudo env HOPAXIS_VERSION="$HOPAXIS_VERSION" sh ./install.sh controller --offline . --manage
sudo env HOPAXIS_VERSION="$HOPAXIS_VERSION" sh ./install.sh both --offline . --init openrc
sudo env HOPAXIS_VERSION="$HOPAXIS_VERSION" sh ./install.sh node --offline . --init sysv
```

`--init auto` 优先选正在运行的 systemd，随后识别 OpenRC、带 `update-rc.d` 的 SysV。原 systemd 单元仍要求 247 以上，使用独立动态用户。OpenRC、SysV 使用 `/etc/init.d/hopaxis-controller` 和 `/etc/init.d/hopaxis-node`，需要 Linux 的 `/proc`、`/usr/bin/python3` 3.9 以上、`useradd` 或 Alpine 的 `adduser` 与 `addgroup`，并会安装[全局管理命令](manage.md)。普通文件安装不启停角色。处于 systemd 管理下或已有不同管理器的同名服务时禁止混装。

OpenRC 和 SysV 创建独立的禁止登录账号，清空附加组并开启 `no_new_privs`。服务数据在 `/var/lib/hopaxis/<角色>`，目录权限 0700。日志写入仅 root 可读的 `/var/log/hopaxis-<角色>.log`，按本机策略轮转。与 systemd 的沙箱和崩溃重启行为有差别，需单独安排监控。配置文件沿用 `/etc/hopaxis/controller.env` 与 `node.env`，每行写一项 `HOPAXIS_变量=值`，采用字面量，不执行 shell，不能更改数据目录。Node 初次接入凭据由 root 复制到 `/run/hopaxis-node` 的受限文件。优先用 `join-node.sh native --init openrc` 或 `--init sysv` 配合原有登记参数完成令牌输入、开机注册和心跳校验。不得把实际令牌写入命令行。

```sh
# 仅为已配置好的面板选择本机对应的两行
sudo rc-update add hopaxis-controller default
sudo rc-service hopaxis-controller start

sudo update-rc.d hopaxis-controller defaults
sudo /etc/init.d/hopaxis-controller start
```

配置监听地址后通过 SSH 隧道检查 HTTPS 与初始密码。首次启动前可查看下文的地址示例。要查看持续事件，执行 `sudo hopaxis-manage controller follow`。原有受管更新需要 systemd 的地方仍有此要求，OpenRC 与 SysV 请先备份停机，再用受信任的同架构发行包升级。

### 按需启用校时

原生和 Docker 面板安装命令都可附加 `--time-sync`，默认不操作时钟。该选项授权 root 启用已安装的时间服务，请提前用可信系统源配置 chrony、ntpd 或 systemd-timesyncd，确认时钟源和出站策略。安装器通过进程、服务状态、自启注册及可用的 timedatectl 判断是否已有策略，发现已有 NTP 或 PTP 服务时保留原状，状态不明则中止。它不会卸载软件、改写时间服务器、直接调节系统时间或为校时安装软件包。与安装文件离线读取相互独立，启用的服务可能连接其配置的时间源。要求全程断网的主机请省略此选项。启用后另行检查 `chronyc tracking` 或 `timedatectl status` 中的同步结果。

### 单独选择转发工具

```sh
sudo env HOPAXIS_VERSION="$HOPAXIS_VERSION" sh ./install.sh node --offline . --manage --tools realm,gost,nginx,socat
sudo hopaxis-manage node inventory
sudo hopaxis-manage node tools
```

- `realm` 和 `gost` 成对安装，等同 `--drivers`。验证摘要和 ELF 架构，保留两份许可。独立维护用 `sh ./install.sh --tools-only --tools realm,gost --offline .`，沿用安装时的版本和清单。仅替换已登记且未被手工修改的文件才可附加 `--upgrade`。
- `nginx` 核对 Stream 静态编译参数或动态模块，`socat` 核对 TCP 支持。普通在线模式加 `--packages` 后，才会使用已配置的 apt、dnf 或 apk 软件源安装所选系统包。包的维护脚本可能启动 Nginx，请先核实端口占用。镜像或离线环境请先从已批准的系统仓库或本地包预装依赖，安装器拒绝调用在线包管理器。
- `fxp` 要求部署方持有授权，先核实目标架构与独立摘要，仅在所有对端可信时授权。原生 Node 安装时，或对已安装的 Node 执行以下命令。程序安装到 `/usr/local/lib/hopaxis/fxp`，`/etc/hopaxis/fxp.env` 固定绝对路径及摘要。systemd 使用受管的 `60-fxp.conf` 加载该文件。不会授权明文握手、内核远程维护或其他额外权限。详见 [FXP](fxp.md)。

```sh
sudo env HOPAXIS_VERSION="$HOPAXIS_VERSION" sh ./install.sh --offline . --tools-only --tools fxp \
  --fxp /srv/verified/fxp "$FXP_SHA256" --trusted-fxp-peers
```

工具清单显示本机程序路径和实际摘要。维护后再启动或重启 Node，在面板检查心跳上报的版本与能力。本机工具不会被注入容器，Docker Node 需要匹配的已核验镜像。

## 启动控制器

默认监听 `127.0.0.1:9800`。从原先依赖 9810 隐式默认值的版本升级时，如需保留原地址，请在重启前显式设置 `HOPAXIS_LISTEN=127.0.0.1:9810` 或原有绑定 IP 和端口。已有服务的 `--listen`、指定的对外地址和已确认的 HTTPS 入口继续有效。节点不会跟随控制器自动改端口。

[安装包缓存](node-packages.md)默认开启，镜像授权和离线导入另行配置。同机部署或通过 SSH 隧道管理时可以直接启动。远程 Node 需直接接入时，先编辑 `sudoedit /etc/hopaxis/controller.env`，替换为控制器实际可达的监听地址和管理域名。仅向可信管理来源和 Node 开放该端口。以下配置要求主机拥有指定 IP。

```ini
HOPAXIS_LISTEN=192.0.2.10:9800
HOPAXIS_ADVERTISE=https://control.example.com:9800
```

```sh
sudo systemctl enable --now hopaxis-controller
sudo journalctl -u hopaxis-controller -n 20 --no-pager
sudo cat /var/lib/hopaxis/controller/admin-password
```

初始密码文件仅在自动生成密码时存在，妥善保存。通过可信 SSH 会话记录启动日志中的公钥指纹。使用默认监听时，在管理电脑运行以下命令，把服务器名换成实际值。

```sh
ssh -N -L 127.0.0.1:9800:127.0.0.1:9800 user@server
```

打开 [管理台](https://127.0.0.1:9800/admin) 或[用户中心](https://127.0.0.1:9800/)。默认 HTTPS 使用控制器生成的证书，浏览器可能提示信任问题。通过已核验主机密钥的 SSH 隧道核对服务器身份，或配置受信任证书。不要关闭全局证书校验。管理面板和 Node 共用 HTTPS 入口，接入链路需要将 Node 的客户端证书交给控制器核验。

如有自己的证书链和私钥，在首次登记 Node 前执行 `sudo systemctl edit hopaxis-controller`，填入以下配置并重启服务。使用 [systemd 凭据机制](https://www.freedesktop.org/software/systemd/man/latest/systemd.exec.html#Credentials) 可让服务进程读取私有副本，原始私钥保持 root 独占。更换公钥前先安排节点身份迁移，绑定原指纹的 Node 会拒绝新公钥。

```ini
[Service]
LoadCredential=tls-cert:/etc/hopaxis/fullchain.pem
LoadCredential=tls-key:/etc/hopaxis/privkey.pem
Environment=HOPAXIS_TLS_CERT=%d/tls-cert
Environment=HOPAXIS_TLS_KEY=%d/tls-key
```

## 登记并启动 Node

1. 在控制器里创建节点，保存后签发一次性登记令牌。节点 ID 使用界面生成的实际值，区别于显示名。经可信渠道核对控制器日志里的 SHA-256 公钥指纹。
2. 在转发机上执行 `sudoedit /etc/hopaxis/node.env`。替换下面的三个值。同机运行且控制器监听回环时使用 `https://127.0.0.1:9800`。远程 Node 使用它能连接的控制器地址。没有公网出口但能访问跳板的 IX 也可通过持久 SSH 隧道连接，仍须核对同一指纹。

```ini
HOPAXIS_NODE_ID=entry-a
HOPAXIS_CONTROLLER=https://control.example.com:9800
HOPAXIS_FINGERPRINT=替换为控制器公钥指纹
```

3. 将一次性令牌写入 root 私有文件。下面的提示会隐藏输入，令牌不会进入命令历史。随后启动 Node 并检查日志。

```sh
sudo install -m 0600 /dev/null /etc/hopaxis/enrollment-token
sudo systemd-ask-password 'HopAxis 一次性登记令牌' | sudo tee /etc/hopaxis/enrollment-token >/dev/null
sudo test -s /etc/hopaxis/enrollment-token && sudo systemctl enable --now hopaxis-node
sudo journalctl -u hopaxis-node -n 20 --no-pager
```

4. 确认面板显示节点在线、所需驱动可用。执行 `sudo truncate -s 0 /etc/hopaxis/enrollment-token` 清空令牌。保留空文件供 systemd 启动时装载。后续回连使用 `/var/lib/hopaxis/node` 内的身份，切勿把该目录复制给其他节点。令牌过期尚未登记成功时，重新签发、写入令牌并 `sudo systemctl restart hopaxis-node`。

两个服务均使用独立的动态用户及私有持久目录，默认没有额外能力。首选高位端口。需要特权端口时可单独为 Node 设置 systemd 覆盖项，增加 `CapabilityBoundingSet=CAP_NET_BIND_SERVICE` 和 `AmbientCapabilities=CAP_NET_BIND_SERVICE`。可选 nftables 驱动需要独立网络权限，参阅[限制](drivers.md#nftables)，默认服务未授权。

## 离线安装

将 `hopaxis-offline-linux.tar.gz` 和发行版外层的 `SHA256SUMS` 通过可信渠道复制到目标机的新目录。核对整包校验值并确认通过后再解压。包内另有一份清单，安装器用它逐项核对本机所需的文件。离线安装不访问公网。

```sh
awk '$2=="hopaxis-offline-linux.tar.gz"||$2=="*hopaxis-offline-linux.tar.gz"' SHA256SUMS | sha256sum -c -
tar -xzf hopaxis-offline-linux.tar.gz
cd hopaxis
sudo sh install.sh node --offline .
```

需要外置内核时，最后一行改成 `sudo sh install.sh node --offline . --drivers`，安装器从 `drivers/<arch>/` 读取对应的程序及许可。控制器安装使用 `sudo sh install.sh controller --offline .`。

## 升级、回退和卸载

日常操作可在宿主机直接运行 `sudo hopaxis update` 或 `sudo hopaxis uninstall`。两者均支持 `--check`，同时存在两个角色时请选择 `node` 或 `controller`。查看[受管升级、永久清空和旧版补装命令](manage.md#直接升级或卸载)。下列手工步骤适用于未接入更新服务且没有受管版本记录的部署。

- **升级前** 从面板下载控制器备份，保护好其中的密钥。Node 停止后另行备份其私有数据及配置。停掉 Node 会中断该机转发，应安排维护窗口。控制器与 Node 共用可执行文件，更新前请停止本机已安装的两个角色。
- **升级** 核对目标版本的安装脚本和清单，运行 `sudo sh install.sh both --upgrade`，按实际角色替换 `both`。需要管理外置内核时加 `--drivers`。确认 `hopaxis version` 再启动原角色。安装器会检查 `/etc/hopaxis/.installed-*` 校验记录，拒绝覆盖手工改动或无记录的文件。建议一直通过 `systemctl edit` 定制服务。
- **回退** 停止受影响服务，使用旧版脚本和同版本可信文件执行 `--offline 目录 --upgrade`。先确认旧程序能够读取现有数据库，否则恢复升级前对应备份。不要让两台控制器同时下发。同机保留的 realmctl 需要按[迁移说明](migration.md)交接端口。
- **卸载** 下例适用于两个角色均已安装的机器。仅移除需要卸载的服务文件，最后一个角色卸载后再移除共享程序。保留 `/etc/hopaxis`、`/var/lib/hopaxis` 和 systemd 管理的 `/var/lib/private` 下对应持久数据。若装有外置内核，先确认没有其他使用方，再单独移除。

```sh
sudo systemctl disable --now hopaxis-node hopaxis-controller
sudo rm /etc/systemd/system/hopaxis-node.service /etc/systemd/system/hopaxis-controller.service
sudo systemctl daemon-reload
sudo rm /usr/local/bin/hopaxis
```

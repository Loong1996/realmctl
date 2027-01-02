# 国内从零部署 HopAxis 开发版与离线恢复演练

正式版安装请参阅[国内镜像与完全离线安装](china-install.md)。以下开发包演练适用于全新的 Linux 测试机。安装机无需访问 GitHub、GHCR 或其他公网地址，也无需 Go、Git、Node.js。准备 Bash、GNU coreutils、awk、tar、gzip 和用于本机健康检查的 curl。按部署方式从系统安装介质或内网软件源预装 Docker Engine 和支持 `--pull never` 的 Compose v2，或 systemd 247 及以上。下文的启动、停机和恢复命令由运维人员在隔离主机上按需执行。

**先选版本，再选一种部署方式。** 当前开发包由 `scripts/package.sh dev` 生成。开发版每次构建的标签相同，交付时记录外层清单摘要、镜像 ID、日期和原包，按摘要分目录留存。请勿直接覆盖已运行的正式版、已有的 `hopaxis:dev` 镜像或控制器数据。

| 用途 | 本次开发版 | 正式版示例 |
| --- | --- | --- |
| 安装脚本变量 / 程序版本 | `HOPAXIS_VERSION=dev` / `dev` | 默认 `v2.18.1` |
| Compose 项目 / 镜像 | `hopaxis-dev` / `hopaxis:dev` | `hopaxis` / `ghcr.io/loong1996/hopaxis:2.18.1` |
| 原生整包 | `hopaxis-dev-linux.tar.gz` | `hopaxis-offline-linux.tar.gz` |

开发版应使用交付目录中的 `compose.yaml`。源码根目录的同名文件默认指向正式版。标准版新建控制器默认 `full`，下文显式设置 `HOPAXIS_PROFILE=full` 演练完整组件，手动运行时等价于 `controller --profile full`。恢复或重启后沿用数据库中保存的应用设置，到「应用中心」查看、启停应用。Compose 的 `--profile node` 只控制 Node 服务是否参与启动。

## 交付、验收与国内分发

制作方交付整个 `bin/hopaxis-cn/`，或将它原样放到内网制品库，另经可信渠道交付最终 `SHA256SUMS` 文件自身的 SHA-256。附件追加完毕后，制作方须更新清单再交接。不从未经验证的站点直接执行脚本。旧 `bin/hopaxis-dev` 缺安装脚本和服务散件，不能混用两批文件。

- **顶层**有 `TRY.md`、`SHA256SUMS`、`install.sh`、`load-image.sh`、`fetch-drivers.sh`、`hopaxis-manage.sh`、`join-node.sh`、`setup-updates.sh`、`install-panel-docker.sh`、内核版本清单与三个分架构内核包、两个 `.service`、`compose.yaml`、Linux 散件和整包、Docker 镜像、`hopaxis-sdk.zip`、三种 Node IPK 和配套 LuCI IPK。最终交付另有 `hopaxis-dev-source.tar.gz`、`VALIDATION.md`。移动端文件按实际交付核对，不参与服务器启动。
- **原生整包**解压为 `hopaxis/`，内含另一份 `SHA256SUMS`、三种 Linux 程序、服务、安装脚本、`drivers/<架构>/{realm,gost,LICENSE.realm,LICENSE.gost}`、文档、SDK、插件示例和许可。Docker 镜像和 `load-image.sh` 在外层。
- **选架构**时原生看 `uname -m`，Docker 看守护进程的 `docker info --format '{{.Architecture}}'`。`x86_64` 对应 `amd64`，`aarch64` 对应 `arm64`，`armv7l` 对应 `armv7`。OpenWrt 另核对 [opkg 架构和依赖](openwrt.md)，IPK 的 `2.18.1~dev-1` 是包版本。

在可信源码树根目录用 Python 3.10+ 做验收。默认仅只读检查，无需 Docker。`--simulate` 复用同版源码里的 `test_china_install.py`，在临时目录模拟三个架构的 systemd 安装与 Docker 导入，拒绝下载请求，不执行包内程序。仅有首包时省略 `--complete`。未提供独立摘要时只能判断内部一致性。

```bash
python3 -B scripts/test_offline_bundle.py bin/hopaxis-cn --simulate
python3 -B scripts/test_offline_bundle.py bin/hopaxis-cn --complete --sha256 "$APPROVED_SHA256"
```

安装机用只读介质或内网传输完整目录。下文从该目录开始，在同一个干净的 Bash 会话执行。先把 `APPROVED_SHA256` 设为可信渠道收到的 64 位摘要。任一项失败即停止，重新核对交付批次。

```bash
set -euo pipefail
umask 077
cd /mnt/hopaxis-cn
bundle=$PWD
[[ $APPROVED_SHA256 =~ ^[[:xdigit:]]{64}$ ]]
printf '%s  SHA256SUMS\n' "$APPROVED_SHA256" | sha256sum -c -
sha256sum --strict -c SHA256SUMS
unset HOPAXIS_SUMS_FILE HOPAXIS_SUMS_SHA256
```

若只允许访问国内 HTTPS 镜像，可按[国内镜像配置](china-install.md)在可信分发机准备 `<根地址>/dev/`。安装机预置已独立校验的脚本和 Compose 文件，显式传入 `HOPAXIS_VERSION=dev`、`HOPAXIS_MIRRORS`、`HOPAXIS_MIRROR_ONLY=1` 与 `HOPAXIS_SUMS_SHA256`，去掉 `--offline 目录`。镜像必须直接返回文件，缺件或重定向应失败。以下离线方案不需要镜像站。安装器和 Compose 的下载限制不约束运行中的外部集成，演练机另行隔离出网，不配置真实支付、通知、DNS 或自动更新。

## 方案一 · Docker Compose

确认 Docker 上下文为本机测试引擎、项目名和回环端口空闲。控制器和 Node 共用一个镜像，分别持有命名卷。先核对输出平台、镜像 ID 和程序版本。

```bash
docker context show
docker compose version
export HOPAXIS_IMAGE=hopaxis:dev HOPAXIS_PROFILE=full
export HOPAXIS_PUBLISH=127.0.0.1:19810
HOPAXIS_VERSION=dev HOPAXIS_SUMS_SHA256="$APPROVED_SHA256" \
  sh ./load-image.sh --offline "$bundle"
dc() { docker compose -p hopaxis-dev -f "$bundle/compose.yaml" "$@"; }
dc --profile node config --quiet
test "$(docker run --rm --pull never --network none "$HOPAXIS_IMAGE" version)" = dev
dc up -d --pull never controller
dc logs --tail=20 controller
```

日志出现 `HopAxis dev Controller` 和公钥指纹后领取首次凭据。将管理口令转存到密码管理器，不贴进工单。后续会话要恢复上面的变量及 `dc` 函数，保持项目名与卷名一致。

```bash
private=$(mktemp -d)
dc cp controller:/data/admin-password "$private/admin-password"
dc cp controller:/data/controller-ca.pem "$private/controller-ca.pem"
chmod 600 "$private/admin-password"
curl -q -fsS --noproxy '*' --cacert "$private/controller-ca.pem" https://127.0.0.1:19810/healthz
```

## 方案二 · systemd

从同一交付目录开始。下例仅装控制器，若同机转发将 `controller` 改成 `both --drivers`，仅转发用 `node --drivers` 并跳过控制器配置。内置驱动可省略 `--drivers`。安装器只部署文件，须单独启动。

```bash
sudo env HOPAXIS_VERSION=dev HOPAXIS_SUMS_SHA256="$APPROVED_SHA256" \
  sh ./install.sh controller --offline "$bundle"
test "$(/usr/local/bin/hopaxis version)" = dev
sudo systemctl edit hopaxis-controller
```

在新机的覆盖配置中写入以下两行，保留原服务文件和安装器校验记录。

```ini
[Service]
Environment=HOPAXIS_PROFILE=full HOPAXIS_LISTEN=127.0.0.1:19810
```

```bash
sudo systemctl enable --now hopaxis-controller
sudo journalctl -u hopaxis-controller -n 20 --no-pager
sudo test -s /var/lib/hopaxis/controller/admin-password
sudo curl -q -fsS --noproxy '*' --cacert /var/lib/hopaxis/controller/controller-ca.pem \
  https://127.0.0.1:19810/healthz
```

在私有终端通过 `sudo cat /var/lib/hopaxis/controller/admin-password` 领取初始口令。若只携带原生整包，先用可信外层清单逐项核对整包，再解压到新目录。切换至 `hopaxis/`，运行 `sha256sum -c SHA256SUMS`，再执行 `sudo env HOPAXIS_VERSION=dev sh ./install.sh controller --offline .`。此时使用内层清单，不能把外层摘要传给安装器。

## 登录和接入验收

1. 在管理电脑用 `ssh -N -L 127.0.0.1:19810:127.0.0.1:19810 user@server` 转发，核对 SSH 主机身份、私有 CA 与日志指纹。访问 `https://127.0.0.1:19810`，登录后修改初始口令，复核应用中心。初始文件不会随改密更新。健康检查成功只证明控制器及数据库可用。
2. 如需转发，在面板登记测试 Node。按 [Docker 接入步骤](docker.md#在管理机或其他转发机接入-node) 或 [systemd 接入步骤](linux.md#登记并启动-node) 设置节点 ID、已核对的公钥指纹、一次性令牌。同机 `HOPAXIS_CONTROLLER=https://127.0.0.1:19810`，远程节点需可达的管理网地址，首次启动前另配监听、发布地址和 `HOPAXIS_ADVERTISE`。不要在命令行记录令牌。
3. Compose 需导出 `HOPAXIS_NODE_ID`、`HOPAXIS_FINGERPRINT` 和 `HOPAXIS_CONTROLLER`，在私有 Bash 终端运行下列命令。systemd 使用 `/etc/hopaxis/node.env` 和 `LoadCredential`，登记成功后清空并保留 `/etc/hopaxis/enrollment-token` 文件。确认面板在线、版本 `dev`、驱动可用。重启测试节点后再次确认身份与版本，转发验收只使用经授权的本地测试目标。

```bash
read -rsp '一次性登记令牌 ' token
printf '%s\n' "$token" | dc --profile node run --pull never --rm -T --no-deps node token
unset token
dc --profile node up -d --no-deps --pull never node
dc --profile node logs --tail=20 node
```

## 备份、恢复与回退演练

仅适用默认 SQLite。外部主库走[数据库原生恢复](databases.md)。先等待下发和补偿结束，在「系统设置」导出加密备份，单独保管解密口令、管理员凭据、外置 TLS 密钥和配置。记录公钥指纹、目录版本、节点版本和用量时间点。每台 Node 停机后单独备份其私有卷或 `/var/lib/hopaxis/node`。不要复制运行中的 SQLite 主文件或复用在线节点身份。

隔离旧控制器，演练使用断开外部网络的独立测试主机、同一批程序和空目录或空卷。`restore` 读取备份，在目标中创建新的 `controller.db`。先确认输出的目录版本再启动。以下两种方式任选一种。

- **原生**在私有工作目录执行。确认恢复成功后，可在隔离机上使用回环端口前台复核。正式接管前按 [Linux 数据目录与动态用户要求](linux.md) 恢复服务配置和目录权限，勿直接覆盖旧数据库。

```bash
work=$(mktemp -d)
/usr/local/bin/hopaxis restore --data "$work/controller" \
  --from /secure/controller.db.age --passphrase-file /secure/backup-key
/usr/local/bin/hopaxis controller --data "$work/controller" --listen 127.0.0.1:19811
```

- **Compose**在新项目中恢复到空卷。下面假定本机 Docker 引擎，备份和口令为两个独立的只读挂载，已安排容器用户 65532 可读，父目录仅管理员可访问。勿将口令写进环境变量。恢复后续用新项目名，避免误启动原卷。

```bash
dr() { docker compose -p hopaxis-dev-drill -f "$bundle/compose.yaml" "$@"; }
dr run --pull never --rm -T --no-deps \
  -v /secure/controller.db.age:/backup.age:ro -v /secure/backup-key:/key:ro \
  controller restore --data /data --from /backup.age --passphrase-file /key
HOPAXIS_PUBLISH=127.0.0.1:19811 dr up -d --pull never controller
dr logs --tail=20 controller
```

用备份时有效的口令登录，核验 `/healthz`、原公钥指纹、应用设置、目录版本和审计。检查备份之后撤销的身份、用量缺口和未结束作业。演练结束用 Ctrl+C 或 `dr stop controller`，保留数据。仅在旧控制器已隔离且版本一致时允许节点重连，详见[运维恢复](operations.md)。

**升级或回退**须留维护窗口。先备份并停止本机运行的角色，Node 停机会中断既有连接。原生用目标批次已核验的 `install.sh` 和 `--offline`，保留原角色、驱动参数，追加 `--upgrade`，重新核对 `hopaxis version`。Compose 重新载入目标批次镜像，保持项目名和卷，按角色用 `up -d --pull never --force-recreate` 重建，禁止 `down -v`。若旧程序无法读取新库，从升级前同批备份恢复至新位置。切勿同时启动持有同一身份的两个控制器。

## 故障定位

| 现象 | 排查与停止条件 |
| --- | --- |
| 清单不符、缺少脚本或 `No verified offline drivers` | 停止安装。检查内外层清单、批次、`dev` 变量和整包是否齐全。禁止用本机重新生成的清单绕过校验。 |
| Compose 提示要拉取或找不到镜像 | 保留 `--pull never`，检查 Docker 上下文、服务端架构、`dc config --images` 和 `docker image inspect hopaxis:dev`。核对该批次镜像 ID。 |
| 服务未启动或端口冲突 | 查看 `dc ps -a`、`dc logs` 或 `systemctl status` 和 `journalctl`。核对回环端口、环境文件、动态用户权限。`Unmanaged or edited file` 需先核对本地改动与 `/etc/hopaxis/.installed-*`，不要删除记录强装。 |
| 证书错误、Node 离线 | 核对时钟、地址、指纹、CA、令牌有效期和端到端双向 TLS。不要跳过证书验证。确认令牌过期且未登记时重新签发。 |
| 恢复拒绝写入、节点版本领先 | 保留原卷，另选空目录或新项目。确认备份和口令配对。版本分歧时暂停下发，寻找更新备份，按[恢复流程](operations.md)核对节点和用量。 |

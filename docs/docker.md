# 用 Docker 部署 HopAxis

使用一键 Docker 面板时，可在「节点管理通道 → 修改监听」[按需发布管理端口](secure-channels.md)。旧宿主机缺少升级命令或端口管理功能时，先看[维护命令和监管服务补装](manage.md)。

控制器只管理配置。需要在管理机转发时，单独启动同一镜像的 Node 服务。两者使用不同进程和不同的持久卷。其他转发机只启动 Node。只有固定端口映射、没有 VPS 的 IX 在面板里登记为商家映射。

新机可以直接[一键安装 Docker 管理面板](install-panel.md)，按当前源码、受信镜像或离线方式启动。

## 在 Linux 宿主机开启 BBR

使用含 `setup-bbr.sh` 的新包和接入向导安装 Linux 节点时，`join-node.sh docker` 及 `docker --compose` 会在支持的宿主机上配置 BBR 辅助服务。两项授权默认开启，修改参数需在面板确认。自己使用 Compose 模板或已有容器时，请先按[已有节点接入说明](bbr.md)在宿主机上安装同版辅助服务。不要给容器添加特权、网络管理能力、Docker 套接字或可写的系统参数目录。 新版向导也会设置受限的宿主机转发和区域入站通道，见[默认权限](node-permissions.md)。

## 节点分发

在有 Docker Engine 的新 Linux 主机上，从[安装向导](onboarding.md)选择 Compose 或独立 Docker。镜像由受信清单验证，导入后只按本地镜像 ID 启动。新装无需提前向目标机复制安装脚本或应用容器的令牌文件。

当前配套镜像为控制器预留了空的 `/node-packages` 目录。要允许面板离线导入和缓存包，可显式叠加 [compose.packages.yaml](examples/compose.packages.yaml)。这个文件只增加控制器的专用缓存卷和严格镜像设置。默认 Compose 仍只挂载数据卷。首次在独立开发目录使用时，先按[试用说明](try-dev.md)核验并导入对应架构镜像，再运行下列命令。已有部署要沿用项目名和现有覆盖文件，不要用新的卷冒充旧库。

```sh
docker compose -f compose.yaml -f docs/examples/compose.packages.yaml config --quiet
docker compose -f compose.yaml -f docs/examples/compose.packages.yaml up -d --pull never controller
```

`HOPAXIS_NODE_PACKAGE_SOURCES` 可用于明确允许本机访问指定 HTTPS 源，留空只允许导入本地文件。挂载[SSH 授权清单](ssh-install.md)时给 UID 65532 只读权限。不要挂载宿主机 Docker 套接字。使用更新中心前先核对受管 Compose 服务使用的最终配置包含同一个卷及全部挂载。

## 受管更新

下方 v2.18.0 示例适用于手工部署。需要在[更新中心](update-center.md)更新整套镜像时，在宿主机给控制器和每个 Node 各接入一个更新服务。首次接入后，网页即可选择版本并升级或回滚，保留项目和数据卷。手工重建已接入服务时带上版本和通信目录叠加文件，避免启动原镜像。面板不需要 Docker 套接字。

## 选择可选组件

新版标准控制器首次建库默认开启全部内置应用，需要精简时设置 `HOPAXIS_PROFILE=light`。已有部署保留应用状态，后续在「应用中心」管理。仅使用仓库 Compose 文件时，宿主机更新服务请按[更新中心](update-center.md)单独接入。可以用 Compose 叠加文件挂载可选配置，例如为控制器配置动态 DNS 与支付，为 Node 提供首次接入的代理设置。按实际需要删去不使用的变量和挂载，确保文件对容器服务用户 UID 65532 可读。

```yaml
services:
  controller:
    environment:
      HOPAXIS_DNS_FILE: /run/secrets/dns.json
      HOPAXIS_PAYMENT_FILE: /run/secrets/payment.json
    volumes:
      - /secure/dns.json:/run/secrets/dns.json:ro
      - /secure/payment.json:/run/secrets/payment.json:ro
  node:
    environment:
      HOPAXIS_PROXY_FILE: /run/secrets/proxy
    volumes:
      - /secure/proxy:/run/secrets/proxy:ro
```

将片段保存为 `compose.local.yaml` 后，用 `docker compose -f compose.yaml -f compose.local.yaml --profile node config --quiet` 检查合并结果，启动时也使用这两个文件。配置文件的格式分别见[节点维护](automation.md)与[支付](payments.md)。默认使用 SQLite，使用 MySQL 或 PostgreSQL 前先阅读[主库的目录和凭据要求](databases.md)。请勿给只读容器启用原生自升级。

## 获取镜像与 Compose 文件

以下命令适用于 Linux、Docker Engine 和 Docker Compose v2 或更高版本，交互输入使用 Bash。在每台主机上为 HopAxis 选择独立目录。已有部署升级前先备份，保留原来的 Compose 项目名与数据卷。

```bash
mkdir -p ~/hopaxis
cd ~/hopaxis
curl -fLsS https://github.com/Loong1996/HopAxis/releases/download/v2.18.0/compose.yaml -o compose.yaml
curl -fLsS https://github.com/Loong1996/HopAxis/releases/download/v2.18.0/load-image.sh -o load-image.sh
sh load-image.sh
```

控制器与 Node 复用镜像 `ghcr.io/loong1996/hopaxis:2.18.0`。如果访问镜像仓库受限，在联网环境从 [v2.18.0 发布页](https://github.com/Loong1996/HopAxis/releases/tag/v2.18.0) 下载 `compose.yaml`、`SHA256SUMS` 和对应架构的镜像包。把三个文件复制到部署目录，改用下面的命令。架构可选 `amd64`、`arm64` 和 `armv7`。

```bash
arch=amd64
image="hopaxis-docker-linux-$arch.tar.gz"
grep -E "  (compose[.]yaml|hopaxis-docker-linux-${arch}[.]tar[.]gz)$" SHA256SUMS > docker.sums
test "$(wc -l < docker.sums)" -eq 2 && sha256sum -c docker.sums && docker load -i "$image"
```

## 启动管理面板

本版 Compose 为控制器增加了独立的节点安装包缓存卷，不放宽容器权限。现有项目不要直接覆盖原 Compose 文件。要保留主机的 9810 端口，可设置 `HOPAXIS_PUBLISH=127.0.0.1:9810`，映射到容器内的 9800，并继续使用主机对外可达的地址。直接通过 Docker 网络访问控制器的 Node 则应与容器内监听端口一致。

默认只发布本机 `127.0.0.1:9800`。只在本机使用可直接启动。需要其他机器主动接入时，首次启动前在 `.env` 指定发布地址和可达的 HTTPS 地址，例如下列管理网地址。请按实际情况替换，并在上游防火墙限制管理端口的访问来源。

```dotenv
HOPAXIS_PUBLISH=10.20.0.5:9800
HOPAXIS_ADVERTISE=https://10.20.0.5:9800
```

`HOPAXIS_PUBLISH` 是主机侧绑定地址及端口。本版 Compose 显式设置容器监听端口 9800。`HOPAXIS_ADVERTISE` 提供自动识别时的首选管理地址，其主机名或 IP 也在首次生成证书时加入证书。仅更改地址不会重新签发已有证书。

```bash
docker compose up -d controller
docker compose logs --tail=20 controller
umask 077
mkdir -p private
docker compose cp controller:/data/admin-password private/admin-password
docker compose cp controller:/data/controller-ca.pem private/controller-ca.pem
curl --cacert private/controller-ca.pem https://127.0.0.1:9800/healthz
```

最后一条命令按实际发布地址替换。首次启动会生成随机密码，日志仅显示文件位置和控制器公钥指纹。将密码保存在密码管理器中。默认使用私有 CA，通过可信通道取回 CA 公共证书，在专用的管理浏览器中建立信任后打开面板。远程管理默认回环地址时，可在管理电脑上执行 `ssh -N -L 127.0.0.1:9800:127.0.0.1:9800 user@server` 并访问 [管理台](https://127.0.0.1:9800/admin) 或[用户中心](https://127.0.0.1:9800/)。Node 直接与控制器完成双向 TLS，使用反向代理时需保留端到端 TLS。

## 在管理机或其他转发机接入 Node

1. 在面板「节点管理 → 接入节点」（手机上进入「资源 → 节点」）填写机器信息，确认保存。生成接入凭据，记录节点 ID 和一次性令牌，核对控制器日志里的公钥指纹。
2. 在转发机的 Compose 目录中把以下三行加入 `.env`。如果与控制器同机，保留原有配置。控制器采用默认本机发布方式时，同机 Node 可以填 `https://127.0.0.1:9800`。
3. 将令牌通过标准输入写入 Node 卷，启动 Node。令牌有效期 10 分钟，勿写入 `.env`、命令行参数或镜像。

```dotenv
HOPAXIS_CONTROLLER=https://10.20.0.5:9800
HOPAXIS_NODE_ID=替换为控制器分配的节点ID
HOPAXIS_FINGERPRINT=替换为核对过的64位十六进制指纹
```

```bash
read -rsp '一次性登记令牌 ' token
printf '\n'
printf '%s\n' "$token" | docker compose --profile node run --rm -T --no-deps node token
unset token
docker compose --profile node up -d --no-deps node
docker compose --profile node logs --tail=20 node
```

在面板中确认节点在线、驱动列表正确。后续重启保留 Node 卷即可。只运行转发的服务器也用上面带 `--no-deps node` 的启动命令，避免启动额外的控制器。

Node 默认采用 [Linux 主机网络](https://docs.docker.com/engine/network/drivers/host/)，业务监听直接占用主机端口，无需逐个添加 Docker 端口映射。建议使用高位端口，避开管理端口与其他服务。主机若位于 NAT 后，还需在上游开放对应映射。Compose 与接入脚本会移除 Linux capabilities 并将根文件系统设为只读。自行使用 `docker run` 时要显式传入这些限制。镜像以 UID 65532 运行，内置 `native`、`gost-relay`，并包含 Realm 和 GOST 两个外置程序。默认容器不提供 nftables。限速和计量说明见[转发驱动](drivers.md)。

## 备份、恢复与升级

使用 SQLite 时在「系统设置」下载控制器数据库备份。开发版可直接选择加密备份，恢复时还需单独挂载并指定 `--passphrase-file`。备份含身份私钥，应加密保存在异机。另存管理员密码和 `.env`。每台 Node 的身份、已确认的转发配置和待补报用量保存在它自己的卷中。普通升级和停止都应保留这些卷，[带 `--volumes` 的 down](https://docs.docker.com/reference/cli/docker/compose/down/) 会删除项目的命名卷。

恢复时先停用、隔离旧控制器。以下示例假定在新主机使用空的控制器卷，并已准备好相同版本的镜像、Compose 文件和管理地址。把 `/secure/hopaxis.db` 替换为可信备份路径。为只读挂载准备仅管理员可进入的临时目录，容器 UID 65532 可读取其中单独挂载的文件。

```bash
(
  set -e
  tmp=$(mktemp -d)
  trap 'rm -f "$tmp/backup.db" && rmdir "$tmp"' EXIT
  install -m 0444 /secure/hopaxis.db "$tmp/backup.db"
  docker compose run --rm -T --no-deps -v "$tmp/backup.db:/backup.db:ro" controller restore --from /backup.db
)
```

确认恢复成功后再执行 `docker compose up -d controller`。使用备份时的密码登录，核对公钥指纹、节点版本和统计缺口。如果只换了管理地址，保留原节点卷、ID 与指纹，更新转发机的 `HOPAXIS_CONTROLLER` 并重新执行启动 Node 的命令。控制器重建时不能从 Node 自动找回已丢失的历史数据。

升级前先导出备份并记录当前镜像标签。获取已验证的新镜像与对应版本的 Compose 文件，保留 `.env` 和卷。分别重新执行本机需要的角色启动命令。重建 Node 容器会中断该机现有连接，请安排维护窗口。

## 源码构建与验收

在源码仓库根目录执行下面的命令。需要支持 `!reset` 的 Compose 和 Python 3.10 或以上。验收脚本使用随机 Compose 项目名、临时数据卷、隔离的桥接网络与本机临时端口，验证双向 TLS、真实转发、重启和异卷恢复。结束时清理测试项目。

```bash
docker build --build-arg VERSION=dev -t hopaxis:docker-qa .
python3 scripts/test_docker.py --image hopaxis:docker-qa
```

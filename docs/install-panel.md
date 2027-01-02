# 一条命令安装 Docker 管理面板

使用一键 Docker 面板时，可在「节点管理通道 → 修改监听」[按需发布管理端口](secure-channels.md)。旧宿主机缺少升级命令或端口管理功能时，先看[维护命令和监管服务补装](manage.md)。

本脚本只启动 Controller，管理机需要转发时请另行[接入 Node](onboarding.md)。在 Linux 上使用 Bash 4.4+、curl、tar、sha256sum、flock、Docker Engine 和系统级 Compose v2+。脚本默认下载并核验 v2.18.1 正式容器，绑定本机 127.0.0.1:9800。

新脚本默认把主机 `127.0.0.1:9800` 映射到容器 `9800`。旧项目保留自己的 Compose 文件与安装记录。重复安装时，未指定的端口、缓存选项和应用模式沿用原记录。若使用 v2.6.0 标签归档的旧脚本，新装时可显式传入 `--port 9800 --node-cache`，继续使用原容器内的 9810。控制器界面的「节点接入地址」只影响新安装命令。

## 使用正式镜像

如果缺少下载命令本身，Debian 或 Ubuntu 可先在 root 终端执行 `apt-get update && apt-get install -y ca-certificates curl bash`。标准 root 安装还提供 [hopaxis update 和 hopaxis uninstall](manage.md#直接升级或卸载)。安装完成后，用户门户位于根地址，管理员从 `/admin` 登录。

在 Linux 新机上执行以下命令，或复制本页下方的离线命令。

```bash
curl -fsSL https://raw.githubusercontent.com/Loong1996/HopAxis/main/scripts/install-panel-docker.sh | bash -s -- install --language zh-CN
```

在可信源码目录也可通过 SSH 将本地脚本交给授权主机。请替换下面的主机名。目标机已有脚本时可运行 `bash install-panel-docker.sh install --language zh-CN`。

```bash
ssh root@your-server 'bash -s -- install --language zh-CN' < scripts/install-panel-docker.sh
```

管道会执行源站提供的代码。固定审阅过的提交可用完整提交号替换 `main`。需独立核查脚本时，先下载到私有目录，核对摘要后再运行。已有 v2.2.0 标签中没有本次新增脚本，勿将该标签用于脚本 URL。镜像清单及文件会另行验证。存量部署请读[升级与回退](compatibility.md)。

- 安装前加 `--check` 核对 Docker 及输入参数。缺少 Docker 时，先按[官方安装说明](https://docs.docker.com/engine/install/)配置系统软件源。允许脚本在已配好软件源的 apt 或 dnf 主机上安装缺少的软件包并启用服务时，再显式加 `--install-docker`。镜像或离线安装不会安装这些依赖。
- 语言支持 `zh-CN` 和 `en-US`，仅影响安装终端。标准版建库时启用全部 13 个内置应用，`--profile light` 仅启动核心功能。两种模式的[首次向导](panel-setup.md)均默认使用英文并选中「个人自用」，完成设置后按所选场景启用应用。之后可在「应用中心 → 内置应用」点「启用全部」。
- 新装默认创建独立的节点安装包缓存卷。使用支持 GitHub 接入的新版控制器时，普通在线新装可让节点直接下载，或由管理员手动缓存。离线、指定镜像或禁回源安装保留限制。旧项目沿用原配置。可用 `--no-node-cache` 关闭，旧参数 `--node-cache` 继续可用。无需挂载宿主 Docker 套接字。
- root 默认目录为 `/opt/hopaxis`，其他用户为 `$HOME/hopaxis`。可用 `--dir` 指定私有绝对路径，目录及父路径不能是符号链接，也不能由其他用户写入。项目名为 `hopaxis-panel`，数据卷为 `hopaxis-panel-data`。
- HTTPS 验证通过后打印访问地址、CA 文件和查看初始密码的命令。首次凭据位于安装目录的 `admin-password`，权限为 0600。新安装首次登录后，请在[初始化向导](panel-setup.md)中改密并核对管理设置，确认新密码可用后清理不再需要的副本。`controller-ca.pem` 是公开 CA，先核对再信任。远程管理时执行 `ssh -N -L 127.0.0.1:9800:127.0.0.1:9800 user@server`，然后访问 [管理台](https://127.0.0.1:9800/admin) 或[用户中心](https://127.0.0.1:9800/)。
- 需要远端 Node 接入时，首次安装显式提供 `--bind 10.0.0.5 --port 9800 --advertise https://panel.example.org:9800`，换成实际管理网地址和 Node 可达的 HTTPS 地址。在上游限制访问，脚本不修改防火墙。内置证书不是公网 CA 证书。
- 状态查看使用 `bash install-panel-docker.sh status`。重复安装使用原参数，核验容器、镜像、权限、数据卷和证书，不重置初始密码，也不唤醒维护中已停的控制器。遇到端口冲突，先解决冲突后用原命令重试。已变更的部署使用原 Compose 项目或[更新中心](update-center.md)维护。不要删除数据卷。

### 自动检查和宿主机更新

普通在线一键安装的正式版新库会在启动后检查一次 GitHub 正式发布，此后每 12 小时检查一次。安装时可加 `--no-auto-check`，以后也可在「更新中心」调整。检查只读发布信息，升级和回滚须经管理员确认。

使用 Linux root、本机 Docker Engine、Compose 和正在运行的 systemd 时，新版在线安装脚本会在首次启动后自动配置 `hopaxis-update-hopaxis-panel-controller.service`，仅管理本项目的控制器。安装程序核验镜像中的程序与发行清单，在 `/var/lib/hopaxis-updates/hopaxis-panel/controller` 保存专用程序与通信配置。首次接入会短暂重建容器，面板只挂载通信目录，不接触 Docker 套接字，也不替换宿主机共享程序。已有项目、离线包、指定镜像、旧工具、非 root 部署和开发版不会自动接入。可用 `--no-updates` 或 `HOPAXIS_ALLOW_UPDATES=0` 跳过。查看[其他部署的手工接入方法](update-center.md)。

## 安装方式与持久化

首次登录可在 SQLite、自动部署的 MySQL 8.4 或 PostgreSQL 17、自备空库之间选择。自动部署需要支持 `volume-subpath` 的 Docker 和配套宿主监管服务。服务只通过套接字连接数据库。详见[数据卷、存储位置和整站换机](databases.md)。

## 卸载和重装

一键命令 `hopaxis uninstall controller` 保留面板数据、原配置和 Docker 镜像，托管数据库容器会停止。**保留镜像是为了离线重装**，请勿手动清空。用下表的 `reinstall` 恢复后，用原管理员凭据登录并选择复用。需要独立新面板时，先做好备份，再选全新安装。新数据位于 `/data/installations/<编号>`，原数据保留。既有卷或绑定归属不符时停止，禁止直接接管。

彻底删除前先运行 `hopaxis uninstall controller --purge --check`。核对归属、备份和范围后执行 `hopaxis uninstall controller --purge`。该操作同时删除此安装的面板卷、保留的旧数据目录、托管 MySQL 和 PostgreSQL 容器及其专用卷、可选缓存卷、安装记录和监管服务。移除专属卷后会复查并清理闲置的受管 HopAxis 镜像。最后一个角色移除时还会清理已登记的共享命令及旧版文件。外部数据库、通用数据库镜像、其他安装、未知卷和用户手工文件保留。

如仍看到镜像，先看预检或卸载输出中的保留原因。全部角色清空后可用 `hopaxis cleanup --check` 核对历史镜像。宿主机命令已移除时，参考[历史镜像核查与清理](manage.md#docker-镜像核查与清理)。

在面板所在 Linux 主机的交互式 root 终端操作，需 Python 3.9 或更新版本。以下命令分别执行，按需选择一条。默认项目为 `hopaxis-panel`。新版在线安装在项目中留有同版维护工具，离线时也可以运行。

| 目标 | 在默认安装目录操作 |
| --- | --- |
| 查看版本、容器与卷绑定 | `python3 -I /opt/hopaxis/hopaxis-panel.py status` |
| 仅预览彻底卸载范围和镜像清单（新版维护工具） | `python3 -I /opt/hopaxis/hopaxis-panel.py purge --check` |
| 停止并卸载，保留数据和配置 | `python3 -I /opt/hopaxis/hopaxis-panel.py uninstall` |
| 使用原镜像和原卷重建并启动 | `python3 -I /opt/hopaxis/hopaxis-panel.py reinstall` |
| 删除此面板及其专属卷 | `python3 -I /opt/hopaxis/hopaxis-panel.py purge` |

没有本地维护工具时，使用带有维护命令的新版安装脚本。脚本会核验对应发行包中的工具。自定义目录追加 `--dir` 和原绝对路径。

```bash
curl -fsSL https://raw.githubusercontent.com/Loong1996/HopAxis/main/scripts/install-panel-docker.sh | bash -s -- uninstall
```

- `uninstall` 默认保留数据库、面板身份、缓存、版本记录、配置和原镜像，暂停对应宿主更新服务。用 `reinstall` 可恢复同一版本。要升级保留数据，请到「更新中心」操作。
- **彻底重装前先停写，导出备份并验证能恢复。** 将命令末尾的 `uninstall` 改为 `purge`，核对清单后在终端输入完整确认文字。直接回车取消。清理范围包括面板专属数据卷、可选缓存卷、空项目网络、已核实的面板安装文件和对应更新服务。不会清理其他容器、共享镜像、外部数据库、Node 和自定义文件。自定义文件仍在时，先核对后再使用该目录。
- 端口冲突留下的未启动容器也可以核验清理。卷被其他容器使用、更新任务未完成、安装标记不符或 Compose 配置被修改时会停止。不要直接删除卷或清空 Docker。
- 清理后重装将产生新的面板身份。需要继续管理原节点时，恢复带原身份的可信备份，或安排重新接入。只想打开功能时，直接到应用中心切换即可。

## 新版宿主机维护选项

支持全局管理助手的新版完整发行包可在安装时选 `--manage`，要求 Linux root、Python 3.9 以上及同版已核验的管理组件。只携带镜像的旧离线包和单文件试用包请省略该参数。使用新版本时显式传入版本和独立清单摘要。以下示例假定对应文件已放入 `$RELEASE_DIR`。

```bash
sudo bash ./install-panel-docker.sh install --offline "$RELEASE_DIR" \
  --version "$HOPAXIS_VERSION" --sha256 "$TRUSTED_SUMS_SHA256" --manage --node-cache
sudo hopaxis-manage menu
```

可选 `--time-sync` 仅在明确授权时检查并启用宿主机既有校时服务，存在正在运行或已启用的提供者时保留当前策略。详见[校时说明](linux.md#按需启用校时)。`--check` 与 `status` 不更改时钟。安装使用镜像时可加 `--mirror-only` 强制关闭官方回源。

新版[本机管理菜单](manage.md)支持对安装器创建的项目执行停止、持续日志、离线改密、保留卷卸载与同镜像重建。永久清理前先停写，备份控制器数据与证书并验证可恢复性。程序将比对安装记录、实际卷挂载和其他使用者。不要直接运行 `docker compose down -v`。

## 国内镜像和离线

下例中的两个地址均为示意地址。镜像站提供脚本及对应版本目录，含 `SHA256SUMS` 与 `hopaxis-docker-linux-<arch>.tar.gz`。可重复使用 `--mirror`。镜像只接受直达 HTTPS，指定镜像默认不会请求 GitHub，显式配置 `HOPAXIS_MIRROR_ONLY=0` 才允许补充官方源。私有 CA 由引导命令和安装脚本分别设置，不能关闭 TLS 校验。

```bash
curl -fsSL https://repo.example.org/releases/v2.18.1/install-panel-docker.sh | bash -s -- install --language zh-CN --version v2.18.1 --sha256 "$TRUSTED_SUMS_SHA256" --mirror https://repo.example.org/releases --node-cache
bash install-panel-docker.sh install --offline /srv/hopaxis/v2.18.1 --version v2.18.1 --sha256 "$TRUSTED_SUMS_SHA256" --node-cache
```

v2.18.1 的 [SHA256SUMS](https://github.com/Loong1996/HopAxis/releases/download/v2.18.1/SHA256SUMS) 文件指纹为 `5bc8123532d4ec4f8d5004ed796198c10e22ab112982803f3e5a10d9409632a3`，可与发布页核对。主分支引导脚本已内置此指纹。

使用镜像或离线包前，把从独立可信渠道核对的 `SHA256SUMS` 文件本身的 SHA-256 保存为 `TRUSTED_SUMS_SHA256`。镜像站准备 `v2.18.1/` 目录，使用同一批次的脚本、原始清单和对应架构的 Docker 镜像。版本标签中的脚本也包含在清单里，因此标签脚本在官方在线安装时从代码仓库读取本版独立指纹，主分支脚本在正式版验证后直接内置指纹。镜像和离线模式不会为此连接 GitHub。保留显式选择 v2.2.0 时的原指纹。

从[正式发布页](https://github.com/Loong1996/HopAxis/releases/tag/v2.18.1)获取 `install-panel-docker.sh`、`SHA256SUMS` 和 `hopaxis-docker-linux-<arch>.tar.gz`，放在同一目录即可离线安装。脚本按 Docker 守护进程架构选择镜像，不依赖 Docker Hub 或 GHCR。部署缓存请阅读[节点安装包](node-packages.md)。

## 开发版单文件试用

以下仅适用于自行生成的开发包，正式版使用上面的安装脚本及镜像。选择和目标 Linux Docker 守护进程一致的 `HopAxis-panel-linux-amd64.run`、`HopAxis-panel-linux-arm64.run` 或 `HopAxis-panel-linux-armv7.run`。拷到预装 Docker 和 Compose 的空白测试机，用独立可信的 SHA-256 核实整个文件，再直接运行。以 x86_64 为例，以下命令会启用完整应用，新实例的管理端和客户前台分别位于 `/` 和 `/portal`。

```bash
bash HopAxis-panel-linux-amd64.run install --language zh-CN --profile full
```

单文件包含引导脚本、同批次开发清单和该架构的 Docker 镜像。它只从本地取包，不依赖外网。用 `verify` 复核内嵌载荷，`status` 查看本脚本安装的容器。单文件是带二进制尾部的本地安装包，不能通过管道执行。保留 `hopaxis:dev` 同名镜像和已有项目保护。旧开发版已占用标签时应使用新的隔离测试机。不要删除原有卷。

### 把开发包放在自己的 HTTPS 下载站

收到完整目录后，使用事先核对的 `packages/SHA256SUMS` 摘要作为 `TRUSTED_SUMS_SHA256`。在受信的分发机上选一个新的专用目录，使用本批程序的 [mirror prepare](distribution.md)。核对目录中所有文件的公开范围，包括源码、移动开发包和 SDK。若只分发面板，可只复制本批清单、脚本和需要的 Docker 镜像到静态站点的 `dev/` 目录，不修改原清单。

```bash
hopaxis mirror prepare --from ./packages --to ./public --version dev --sha256 "$TRUSTED_SUMS_SHA256"
```

假设下载站将 `public` 映射到 `https://repo.example.org/releases`，在空白 Linux 测试机执行下面一行。替换两处站点前缀并提供同一清单指纹。命令中的脚本来源也需要核验。离线验收页的「安装包」区可以按站点、模式和缓存选择生成命令，生成时不连接站点。

```bash
curl -fsSL https://repo.example.org/releases/dev/install-panel-docker.sh | bash -s -- install --language zh-CN --profile full --version dev --sha256 "$TRUSTED_SUMS_SHA256" --mirror https://repo.example.org/releases
```

### 从同一批材料接入 Node

缓存默认开启。在「节点运维 → 节点安装包」选择「离线导入」，版本选择 `dev`。如果没有匹配的可信记录，在导入时填写该批次摘要。选择「离线导入」，按需选择架构、原生、驱动和 Docker，上传完整交付目录中的 `node/HopAxis-node-offline.zip`。仅确认过的节点安装材料可在节点下载路径访问。导入后到[接入向导](onboarding.md)生成授权命令。控制器的管理口令、身份私钥和数据库都不属于分发目录。

复测默认参数使用含本版指纹的主分支安装脚本、v2.18.1 正式镜像和受控 HTTPS 站点。须先准备[隔离 Linux 实验室](linux-node-lab.md)与已核实的本地发布文件。

```bash
python3 -B scripts/lab_linux/panel_install.py --defaults --packages "$PUBLISHED_ASSETS" --sha256 "$TRUSTED_SUMS_SHA256"
```

### 从开发目录重建单文件

已有自己构建、核验过的完整开发版 `packages/` 时，指定新的空白输出路径，运行以下命令。生成器要求当前源码和安装目录中的引导脚本逐字节一致。每份自解压文件只携带本架构镜像、引导脚本和发布清单，其他架构不用一起传。

```bash
python3 -B scripts/test_offline_bundle.py packages --sha256 "$TRUSTED_SUMS_SHA256" --simulate
python3 -B scripts/panel_kit.py packages installers --sha256 "$TRUSTED_SUMS_SHA256"
```

需要重制节点离线导入包时，先在已有清单的受信分发目录重新校验每个文件，再在空白路径生成 ZIP。命令不带入本机凭据、管理数据或开发工作目录。单架构可用[节点安装包清单](node-packages.md)精简。

```bash
(
  set -eu
  cd packages
  test "$(shasum -a 256 SHA256SUMS | cut -d' ' -f1)" = "$TRUSTED_SUMS_SHA256"
  shasum -a 256 -c SHA256SUMS
  test ! -e ../HopAxis-node-offline.zip
  zip -3 ../HopAxis-node-offline.zip SHA256SUMS join-node.sh install.sh hopaxis-node.service \
    load-image.sh hopaxis-drivers.json hopaxis-linux-{amd64,arm64,armv7} \
    hopaxis-{drivers,docker}-linux-{amd64,arm64,armv7}.tar.gz
)
```

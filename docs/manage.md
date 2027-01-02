# 通过 SSH 管理本机服务

## 一键 Docker 面板的旧宿主机

标准 Linux 一键 Docker 面板从 v2.15.0 起统一安装和升级控制器、宿主机命令与独立监管服务。v2.14.0 的用户在旧版更新中心先勾选同步升级宿主组件。旧版命令不全或监管服务未接入时，在默认目录的面板宿主机核实发行来源和备份后，运行一次统一升级。

```sh
curl -fsSL https://github.com/Loong1996/HopAxis/releases/download/v2.18.1/install.sh | sudo sh -s -- --upgrade-panel
sudo hopaxis status
```

命令会核对安装记录，更新本机命令和专用监管程序，再以管理员身份确认面板升级。缺少独立更新服务的标准 systemd 主机首次接入需要单独确认重建容器，数据卷会保留。已有非标准单元、自定义 Compose 或共用启动程序时，先核对部署，勿直接覆盖。如安装器提示备用命令，请用 `sudo hopaxis-cli status`。

之后在「更新中心」确认升级，或运行 `sudo hopaxis update controller`。支持同步的面板会自动包含宿主组件。面板通过健康检查后，监管服务核验新版命令并安排自身重启。用 `sudo hopaxis status` 核对三个版本。`--sync-host` 仍可要求宿主机必须支持同步。`--repair-host` 仅补装命令及刷新已接入的独立监管程序，适合单独修复版本差异。

只需安装维护命令时可继续使用下方的 `--commands-only`。交互终端上的 `hopaxis version` 可显示面板组件信息，脚本捕获输出仍得到单行版本号。

## 直接升级或卸载

在**安装服务的 Linux 宿主机**运行下列命令。原生安装使用已有的 `hopaxis` 程序。一键 Docker 面板、独立 Docker 节点和 Compose 节点的新装程序会从已校验的镜像或安装包中提取本机命令，校验发行清单，保留现有原生引导程序。Docker 面板要求 root 安装和本机标准 Docker 套接字。请勿在应用容器中执行。

```sh
sudo hopaxis update --check
sudo hopaxis update
```

只有一个角色时自动选择。同机有两种角色时请明确指定 `controller` 或 `node`。面板默认查询自己的最新正式版，节点默认跟随当前面板版本。可以通过 `--version v2.x.y` 指定更高的正式版本。`--check` 会登录并读取状态，可能会刷新版本索引，没有停机或下发。默认先显示目标和当前版本，需要输入 `yes` 才会继续。

- **面板**沿用[更新中心](update-center.md)的版本来源、预览、管理员复核、备份、重启和健康检查。更新时面板会短暂中断，成功以对应任务的最终回执为准。标准 systemd 面板全新安装会开启更新服务，可在安装时用 `--no-updates` 关闭。已有安装、手工配置、HA 和精简版不会因补装命令而更改授权。
- **节点**沿用「节点维护」的在线状态、版本和权限复核、缓存与下载策略。`--accelerate` 选择面板补包加速。独立 Docker 只更新卷内程序，已接入宿主更新服务的 Compose 角色会更新镜像。面板无法访问或节点离线时请先恢复管理通信。首次启用更新或检测到数据目录禁止执行时，先在管理后台 `/admin` 的「节点维护」运行升级预检。
- 命令默认使用本机登记的管理地址和公钥指纹，面板优先读取本机 CA。修改过监听或使用可信反向代理时可显式给出 `--controller https://面板域名:端口` 以及经核实的 `--fingerprint` 或 `--ca`。管理通信根地址不带 `/admin`。Docker 面板的安装目录非默认时请加 `--dir /实际安装目录`，同角色混装请加 `--native` 或 `--docker`。
- 登录时在终端隐藏输入主管理员密码，已开启两步验证时再输入验证码。面板升级复核需要**新的**验证码。请只在可信主机上输入密码。对于第三方托管的节点，建议直接在管理后台发起升级，或用「节点维护」生成的一次性 SSH 命令。自动化可使用权限 `0600` 的 `--password-file`、`--otp-file` 及 `--approval-otp-file`，`--yes` 只跳过交互确认，不跳过身份、权限和版本检查。不要把密码写在命令行里。
- 默认等待 16 分钟，可用 `--timeout 20m` 调整。终端断开或超时后，已提交的任务仍可能在执行。请到管理后台核实最终状态后再决定是否重试。

### 通过 Caddy 或其他 HTTPS 反代升级

直接连接的节点默认核对接入时保存的面板公钥。反代使用独立证书时，先核实面板域名，再用站点证书对应的系统 CA 或专用 CA。不要把节点登记指纹换成未经核对的站点指纹。

```sh
sudo hopaxis update node --controller https://panel.example.org --system-ca --check
sudo hopaxis update node --controller https://panel.example.org --system-ca
```

私有证书改用 `--ca /etc/ssl/panel-ca.pem`。`--system-ca` 必须明确指定 `--controller`，不能与 `--ca` 或 `--fingerprint` 一起使用。直连校验失败时不会自动切换信任方式。

### 旧版补装命令

旧版没有 `hopaxis update` 或宿主机找不到 `hopaxis` 时，在已核对项目来源的 root 终端执行下列命令。默认使用与脚本配套的发行版。补装不会替换旧引导程序、改动服务配置或重启进程。

```sh
curl -fsSL https://raw.githubusercontent.com/Loong1996/HopAxis/main/install.sh | sh -s -- --commands-only
```

也可在已核验的新版离线发行目录运行 `sudo sh ./install.sh --offline . --commands-only`。若已有其他版本的 `hopaxis`，安装器会显示备用命令 `hopaxis-cli`，此时用 `sudo hopaxis-cli update node` 或 `sudo hopaxis-cli uninstall node --purge`。旧面板如果未接入宿主更新服务，请先按[首次授权说明](update-center.md)接入。补装命令不会绕过旧版本的管理授权。

受管 Compose 的宿主更新服务与容器各自独立。要让已有主机使用新版缓存清理，请补装命令后按[宿主更新服务](compose-supervisor.md)单独预检并升级。此时 `--supervisor` 的目标是本机更新服务。

### 卸载和清空

在交互式 SSH 终端直接运行 `sudo hopaxis uninstall`。菜单可选保留数据、彻底卸载、检查并清理历史残留，直接回车取消。同机多角色可选择范围。指定角色且未传 `--purge` 时沿用保留数据的行为。

| 只读预检 | 查看范围 |
| --- | --- |
| `sudo hopaxis uninstall controller --purge --check` | 面板容器、专属卷、安装记录、镜像清理或保留原因及共享文件候选清单 |
| `sudo hopaxis uninstall all --purge --check` | 本机安装器识别的全部角色 |
| `sudo hopaxis cleanup --check` | 所有角色清空后遗留的命令、驱动、登记记录、受管镜像及可单独确认的旧版镜像 |

`sudo hopaxis cleanup` 仅用于没有服务和保留数据的机器。执行前会显示清单并要求确认。清理范围包括 `/usr/local/bin/hopaxis`、`hopaxis-cli`、`hopaxis-manage` 及可核验的配套文件。缺少登记记录时只认已核对发行清单的官方旧版二进制。检测到正在使用的角色、挂载或程序会停止。手动修改的文件、外部数据库、自定义更新源、系统依赖及网络恢复记录不会强删，按终端列出的路径核对。

若旧命令已经消失，可用同版安装器独立预检，无需重装。确认已核实目标和备份后，移除下方的 `--check` 进行交互式清理。

```sh
curl -fsSL https://github.com/Loong1996/HopAxis/releases/download/v2.18.1/install.sh | sudo sh -s -- --cleanup --check
```

空间估算使用可读取的文件占用，排除共享镜像和不可计量的卷。彻底卸载后会复查已知路径和历史镜像。仍有其他角色时共享程序保留至最后一个角色清空。

```sh
sudo hopaxis uninstall --check
sudo hopaxis uninstall node
```

默认停止并移除对应服务，保留配置、数据和 Docker 镜像供同版离线重装。下面的 `--purge` 会**永久删除数据**，包括该机所选角色的数据库、凭据、版本和安装记录，以及 Docker 部署的专属数据卷。先将备份复制到待删目录和卷以外的位置，核实可恢复，再按需要**只选一条**。`all` 仅针对本机安装器识别到的角色，远程节点需在各自宿主机操作。

```sh
sudo hopaxis uninstall node --purge
sudo hopaxis uninstall controller --purge
sudo hopaxis uninstall all --purge
```

先加 `--check` 可以只看范围。交互模式按提示输入整行确认词。若已经复核备份和清理范围，自动化可用 `sudo hopaxis uninstall all --purge --yes`。无确认清空必须写明角色。命令会先核对服务来源、配置摘要、挂载、容器和卷归属，遇到自定义覆盖、共享卷、身份不符或未完成的更新任务时拒绝对应操作。请先检查提示，分步清理中断后应核对剩余文件和卷。

清空原生节点会一并删除其专属数据目录内的更新缓存，独立 Docker 节点的缓存随专属数据卷删除。Compose 部署在停止受管更新服务并核对安装归属后，还会清理版本清单、镜像缓存、节点校验记录和更新通信文件。遇到自建 `source.env` 时保留该文件和可能共享的缓存。目录中有其他文件时不会递归删除，重装前请按终端提示核对。

最后一个角色移除后，会尝试清理本机安装器登记的共享程序和驱动。只清理与该机节点身份一致、已经停用且没有挂起任务和恢复记录的宿主网络服务数据。保留外部数据库、手工配置、系统软件包和账号、第三方证书、共享镜像、宿主机网络调优及恢复记录。准备废弃的节点请在管理后台另行撤销身份。自建 Compose 项目和手工部署需按自己的安装清单清理。

### Docker 镜像核查与清理

| 操作 | 镜像处理 |
| --- | --- |
| 保留数据卸载 | 保留原镜像和卷。`reinstall` 不联网拉取镜像 |
| 彻底卸载 | 预检显示镜像 ID、版本、标签或保留原因。等本次所有角色的容器和专属卷移除后，按安装和更新记录复查闲置的正式版镜像。最后一个角色清空后再检查宿主更新服务留下的旧镜像 |
| 独立清理历史残留 | 所有角色清空后先执行 `sudo hopaxis cleanup --check`。核对清单，再交互执行 `sudo hopaxis cleanup`。无安装记录且仅保留正式版本标签的镜像可能由用户手工拉取，须单独输入 `DELETE hopaxis release-images` 才会清理。直接回车或 `--yes` 都保留这类镜像 |

仍有其他受管数据卷、运行中或已停止的容器引用、其他标签或仓库引用时，镜像会保留。开发版、身份不符或无法核实的镜像也会保留。托管数据库使用通用的 `mysql:8.4` 和 `postgres:17-alpine` 镜像，删除数据库容器及专属卷后仍保留这些镜像。命令不会全局清理或强制删除。

可用以下只读命令核对镜像和引用它的容器。将 `<镜像ID>` 换为上一步列出的完整 ID。

```sh
sudo docker image ls --no-trunc --filter 'reference=ghcr.io/loong1996/hopaxis:*' --filter 'reference=hopaxis-local-update:*'
sudo docker container ls --all --filter 'ancestor=<镜像ID>'
```

旧版命令和随安装保存的维护工具只具备对应版本的清理能力。若宿主命令已随卸载移除，可在**已核验的新版源码目录**用 `sudo python3 -I -B scripts/hopaxis-manage-linux.py cleanup /opt/hopaxis check` 预检，确认范围后去掉最后的 `check` 交互清理。使用自定义面板目录时请替换路径。

### 缺少依赖时

安装脚本会列出缺少的工具和当前软件源对应的安装命令，覆盖 apt、dnf、yum、apk、pacman 和 zypper。缺少 Docker 或 Compose v2 时，先核对本机软件源是否包含相应版本。安装命令只显示，系统包仍由管理员决定是否安装。

如果最外层的 `curl` 或 `bash` 就不存在，下载脚本无法启动。例如 Debian 或 Ubuntu 的 root 终端先执行下列命令，再重新粘贴接入或安装命令。

```sh
apt-get update && apt-get install -y ca-certificates curl bash
```

## 原有交互菜单

仅维护官方一键安装的 Docker 面板时，可直接使用[安装脚本的卸载和重装命令](install-panel.md#卸载和重装)。默认保留数据，无须先安装全局管理菜单。

登录目标 Linux 主机，进入独立核验过的同版完整发行目录，设置好 `HOPAXIS_VERSION`。新版可以随[原生部署](linux.md)或[一键 Docker 面板](install-panel.md)添加 `--manage`，也可只安装管理命令。旧版缺少管理助手时，继续使用原有查询命令。

```sh
sudo env HOPAXIS_VERSION="$HOPAXIS_VERSION" sh ./install.sh --offline . --manage-only
sudo hopaxis-manage menu
```

全局入口位于 `/usr/local/bin/hopaxis-manage`，受管助手在 `/usr/local/lib/hopaxis/`。管理组件需要 Python 3.9 以上，原生和容器清理须在 Linux root 的交互终端操作。每次调用助手前按 `/etc/hopaxis/.installed-*` 重新核对摘要。完整发行目录也可用 `sh ./hopaxis-manage.sh menu`，先独立验证同目录的清单与脚本。源码树中的 `sh scripts/hopaxis-manage.sh --help` 和常规查询不依赖单独安装管理命令。

先选原生面板、原生 Node、一键 Docker 面板、Compose Node、独立 Docker Node 或其他 Compose 项目，再选操作。菜单第 7 项设置本次下载使用的[自控镜像](china-install.md)，第 8 项进入本地 Docker 面板安装。执行一次后退出。菜单和子命令采用相同的检查及确认逻辑。停止、重启、卸载会中断管理或转发，请提前安排窗口。

| 操作 | 说明 |
| --- | --- |
| `status` | 默认操作，显示目标和当前状态。读取成功即可返回 0，停机时也能查询 |
| `logs [行数]` | 最近 30 行的事件摘要，可传 1 到 200 |
| `follow [行数]` | 持续跟随同一服务或容器的脱敏事件，默认从最近 30 行开始。按 Ctrl+C 结束 |
| `version` | 查看已安装程序的版本或已有容器的镜像版本标签 |
| `start` | 启动当前已停止的服务 |
| `stop` | 停止正在运行的服务 |
| `restart` | 重启正在运行的服务。已停止时需明确使用 `start` |

## 原生服务

`controller menu` 与 `node menu` 分别进入对应角色。OpenRC、SysV 使用安装器登记的 init.d 服务，查询和启停命令与 systemd 相同。运行中的角色使用各自的 PID 和启动时间记录，停止前会再次核对账号、可执行文件和角色目录，异常时不强杀。

```sh
sudo hopaxis-manage controller follow 50
sudo hopaxis-manage node install
sudo hopaxis-manage node inventory
sudo hopaxis-manage node tools
```

原生 Node 的 `retry` 用于原机重试登记，`proxy` 用于修改首次管理代理并重试。提示时输入无凭据的代理地址和端口、`direct` 或 `system`。已保存的代理设置优先，在线节点请在「节点维护 → 管理代理」验证并切换。安装与更新工具见[转发工具](linux.md#单独选择转发工具)。

`controller install` 安装本机面板服务文件，配置并启动参见 [Linux](linux.md)。`repair` 或 `reinstall` 按原版本恢复安装器管理的文件，保留配置、身份和数据。Node 会尝试启动并验证认证心跳，面板需自行启动。`upgrade` 选择经核验的新发行包，需要先备份并停止共用程序的两个角色。受管更新或手工定制部署需遵循[更新中心](update-center.md)的恢复说明。启停不会自动重新注册开机自启，保留卸载重装后需按原服务管理器重新启用。

### systemd

适用于[原生安装](linux.md)的 `hopaxis-controller.service` 与 `hopaxis-node.service`。本机同时承担两种角色时分别管理。使用有权限的账号执行，脚本不会自动提权。

```sh
sh scripts/hopaxis-manage.sh controller
sh scripts/hopaxis-manage.sh node version
sudo sh scripts/hopaxis-manage.sh node logs 50
sudo sh scripts/hopaxis-manage.sh node restart
```

最后一条命令会显示目标状态和确认提示。核对后输入 `restart hopaxis-node.service` 并回车，输入其他内容或直接回车取消。需要交互式 SSH 终端。启动、停止和重启均不修改开机自启设置。

## Docker Compose

使用[部署时](docker.md)的项目工作目录与项目名。仓库自带 Compose 文件默认项目名为 `hopaxis`。如果部署时用了 `-p`，这里填写当时指定的值。目录可含空格，请正确引用路径。

```sh
sh scripts/hopaxis-manage.sh --compose /srv/hopaxis --project hopaxis controller status
sh scripts/hopaxis-manage.sh --compose /srv/hopaxis --project hopaxis controller logs 20
sh scripts/hopaxis-manage.sh --compose /srv/hopaxis --project hopaxis node version
sh scripts/hopaxis-manage.sh --compose /srv/hopaxis --project hopaxis node restart
```

重启示例的确认语为 `restart hopaxis/node`。先核对显示的目录、完整容器 ID、项目和角色。只读取本机 `/var/run/docker.sock`，使用 Compose 项目、工作目录、角色和常规服务容器标签定位目标，核对标准镜像入口和角色参数。没有匹配项、存在多个副本、使用自定义入口或确认期间目标发生变化时，脚本会停止操作。容器尚未创建时请按部署文档单独初始化。常规查询和启停不会加载 `.env`、下载镜像、创建卷或重建容器。仅支持标准本机 Docker 套接字。

安装器创建的部署使用以下定位参数。其他项目限查询、日志和启停。

```sh
sudo hopaxis-manage --compose /opt/hopaxis --project hopaxis-panel controller menu
sudo hopaxis-manage --compose /etc/hopaxis/compose-node --project hopaxis-node node menu
sudo hopaxis-manage --docker-node node menu
```

若面板使用 `--dir`，需把 `/opt/hopaxis` 换成原目录。仅安装器登记的 root 项目支持下面的生命周期管理。主机不会向容器提供 Docker 套接字。

## 保留卸载、重装与清理

先停止对应角色，备份控制器数据库、证书和密钥、Node 私有目录及相关配置。外部主库另做同一时点备份。把备份放在待删除目录和卷之外，验证可还原后再操作。节点永久下线还要在控制器撤销身份。卸载本机程序不会从控制器删除登记记录。

| 命令 | 范围与结果 |
| --- | --- |
| `uninstall` | 默认保留数据。移除选中原生服务，或移除安装器登记的已停止容器。保留配置、身份、卷、原镜像、安装记录和共享工具 |
| `reinstall` | 原生使用经核验的同版安装包。容器仅使用已记录的本机镜像和原卷，可从已停止或保留卸载状态重建，禁拉取、禁构建。重建后仍需启动和验证 |
| `purge` | 永久删除单个角色，清理本角色记录中闲置的受管镜像。要求输入含角色和实际目录或项目及卷名的完整确认语。其他输入、空回车、非终端均取消。原生已保留卸载的服务先按原版重装并停机，再选清理 |
| `hopaxis-manage cleanup` | 所有角色均移除后单独确认清理受管共享程序、外置驱动、安装助手、全局命令、对应校验记录及[历史镜像](#docker-镜像核查与清理)。发现本机角色、受管卷、更新目录、在用程序或文件被改写时停止。保留系统包、系统账号和手工文件 |

例如，一键面板保留数据重装可在交互终端分步执行。每次先核实显示的完整容器 ID 和目标。

```sh
sudo hopaxis-manage --compose /opt/hopaxis --project hopaxis-panel controller stop
sudo hopaxis-manage --compose /opt/hopaxis --project hopaxis-panel controller uninstall
sudo hopaxis-manage --compose /opt/hopaxis --project hopaxis-panel controller reinstall
sudo hopaxis-manage --compose /opt/hopaxis --project hopaxis-panel controller start
sudo bash ./install-panel-docker.sh status --dir /opt/hopaxis
```

- **原生清理** 会列出本角色整个私有数据目录、已知配置、安装器写入的覆盖项和接入记录。检查目录来源、数据库独占锁、挂载点、服务状态与文件归属。跨角色链接、额外挂载、自定义覆盖或受管更新记录会阻止永久清理。证书等文件若放在角色数据目录内，也会被删除。
- **容器清理** 逐一核对安装标记、镜像 ID、角色命令、权限、项目工作目录、Compose 摘要、实际读写挂载与卷使用者。面板使用 `hopaxis-panel-data` 以及启用缓存时的 `hopaxis-panel-packages`，Node 使用 `hopaxis-node-data`。清理对应的独占本地卷、面板空项目网络、已列出的安装文件和核实无引用的受管镜像。Node 的两处只读凭据绑定必须匹配。任意宿主目录挂载、外部卷驱动、共享卷、旧版缺少摘要的 Compose Node、容器被替换或修改 YAML 时拒绝接管。保留卸载后需保管好原目录、镜像、卷和 `.removed` 记录。Docker 操作分步执行，中途失败请先核对剩余卷和备份，勿盲目初始化空库。

## 离线改密

停写备份后，原生面板执行 `sudo hopaxis-manage controller passwd`，一键 Docker 面板执行 `sudo hopaxis-manage --compose /opt/hopaxis --project hopaxis-panel controller passwd`。确认目标后隐藏输入两遍 12–72 字节的新密码。使用原版 `hopaxis passwd` 从标准输入读取密码，Docker 使用原镜像和独占数据卷，禁用网络。改密不会关闭[管理员两步验证](admin-factor.md)，原始密码文件不再有效。重新启动面板后用新密码和动态码登录，确认后清理旧密码副本。此菜单适用于标准 SQLite 部署，外部主库必须在已绑定的原目录及相同主库环境中按[运维指南](operations.md)操作。

## 查看结果

- 停止或重启 Node 会中断该机的转发连接。控制器停机期间管理功能不可用，仍在运行的 Node 继续执行已确认的版本。操作后脚本会再次检查进程或容器状态，还需在面板上核实节点在线和业务可达性。
- 日志仅输出识别出的启动、配置生效、连接异常、证书续期、采样失败等事件及时间，其他内容隐藏并计数。系统日志沿用主机时间，容器日志取 Docker 的时间戳。脚本不展示命令行、环境变量、原始错误和连接串。排障需要原文时，在受控终端单独查看，分享前请脱敏。
- 版本命令识别正式版本号与 `dev`。若已替换磁盘程序但尚未重启，或使用 Node 自升级，实际运行版本请在面板「节点维护」核实。
- 在源码目录执行 `python3 -B scripts/test_manage.py` 可检查参数、命令范围、日志隐藏、交互确认与目标变化保护。此测试使用临时模拟命令和伪终端，不调用真实 systemd 或 Docker。

另可运行 `python3 -B scripts/test_linux_manage.py`、`python3 -B scripts/test_join_node.py` 和 `python3 -B scripts/test_china_install.py`。这些用例使用临时路径、模拟命令与合成数据，不要求真实系统服务或 Docker 守护进程。安装好项目指定的 Go 工具链并备齐本地模块缓存后，运行 `sh scripts/test_linux_password.sh` 可用临时 SQLite 库和实际命令检查停机保护、改密、二次验证及恢复码单次使用。

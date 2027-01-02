# 国内镜像加速与离线安装

新机直接使用当前控制器的[准备节点安装包](node-packages.md)和[安装向导](onboarding.md)。从第一份清单开始即可限制到指定来源，无需提前传入接入脚本。项目不提供默认公共加速域名。下文是手工取得安装器后的独立操作。

适用于 Linux amd64、arm64、armv7。原生安装使用 [install.sh](../install.sh)，Docker 使用 [load-image.sh](../deploy/docker/load-image.sh) 和 [compose.yaml](../compose.yaml)。两种安装都只准备文件或导入镜像，之后按 [Linux 部署](linux.md) 或 [Docker 部署](docker.md) 配置服务、登记节点并启动。

从 [v2.18.0 发布页](https://github.com/Loong1996/HopAxis/releases/tag/v2.18.0) 或已核验的内网制品库取得同版安装器、清单和制品。v2.0.0 原版脚本没有镜像选项。

## 面板优先与严格镜像入口

新版 `install.sh`、`join-node.sh` 和 `fetch-drivers.sh` 均接受 `--mirror https://repo.example.cn/releases`，多站点用英文逗号连接。此参数强制禁回源，覆盖进程里原有的回源允许值。Docker 面板使用可重复的 `--mirror` 并显式追加 `--mirror-only`。SSH 全局菜单第 7 项可为本次安装流程设置自控镜像和独立清单摘要，退出后不持久化。只用自管、无重定向的 HTTPS 站点，镜像应直接提供原始字节，禁止服务端再跳转或对外代理。私有 CA 通过 `HOPAXIS_CA_FILE` 指定，下载地址不写账号、令牌或查询参数。

先从独立可信渠道核对 `SHA256SUMS` 的 SHA-256，在下列变量中填写真实版本、摘要和已校验的节点登记参数。部署目标为原生、Docker 主机或独立备料机时分别选择对应命令。

```sh
sudo env HOPAXIS_VERSION="$HOPAXIS_VERSION" HOPAXIS_SUMS_SHA256="$TRUSTED_SUMS_SHA256" \
  sh ./install.sh controller --manage --mirror https://repo.example.cn/releases
sudo env HOPAXIS_VERSION="$HOPAXIS_VERSION" HOPAXIS_SUMS_SHA256="$TRUSTED_SUMS_SHA256" \
  sh ./join-node.sh native --id "$NODE_ID" --controller "$PANEL" --fingerprint "$PIN" \
  --panel-first --mirror https://repo.example.cn/releases --manage
sh ./fetch-drivers.sh amd64 ./drivers --mirror https://repo.example.cn/releases
```

`--panel-first` 仅用于在线新机，优先按清单摘要查 `/node-packages/<摘要>/<版本>/`，其次查同一管理源的 `/releases/<版本>/`，最后仅尝试另行指定的镜像。先在[节点安装包](node-packages.md)中导入同一版完整包。面板专用 CA 由 `HOPAXIS_PANEL_CA` 指定，作用范围限管理源。登记公钥指纹、分发 TLS 证书、清单摘要分别核验。

离线场景直接使用 `--offline`，不要使用 `--panel-first`。全局管理功能需要在已核验目录中同时保留 `install.sh`、`join-node.sh`、`hopaxis-manage.sh`、`hopaxis-manage-linux.py`、`install-panel-docker.sh` 及匹配的清单。解压原生整包后核对内层清单，不能把整包的外层清单摘要当作内层摘要。离线安装文件不会回源，节点上线仍要求目标节点能连接控制器。

## 先确认脚本和清单的来源

脚本运行后才会核对下载的文件。执行前先独立确认 `install.sh`、`load-image.sh` 或 `fetch-drivers.sh` 本身可信。自行修改的脚本需要由维护者审阅，再从独立可信渠道发布**该脚本的摘要**。原版清单中的同名条目只适用于原版脚本。不要将未经校验的镜像响应直接交给 `sudo sh`。

例如，从内部 HTTPS 站点下载定制的安装脚本时，先在仅自己可写的新目录设置 `INSTALL_SHA256` 为经另一渠道核对的 64 位十六进制值。下例要求镜像直接返回文件，校验成功后再用该脚本。

```sh
(
  set -eu
  umask 077
  : "${INSTALL_SHA256:?请先取得可信的脚本摘要}"
  trap 'rm -f install.sh.part' EXIT
  curl -q -fsSL --proto '=https' --proto-redir '=https' --max-redirs 0 --retry 3 \
    https://ops.example.com/tools/install.sh -o install.sh.part
  printf '%s  install.sh.part\n' "$INSTALL_SHA256" | sha256sum -c -
  mv install.sh.part install.sh
)
```

程序、服务和 Docker 镜像还需要对应版本的 `SHA256SUMS`。从下面选择一种方式。请勿把同一未经核验的代理提供的清单与程序一起作为可信输入。

| 可用的信任来源 | 设置与行为 |
| --- | --- |
| 已独立取得的本地清单 | 指定 `HOPAXIS_SUMS_FILE`，直接读取，建议使用绝对路径。 |
| 已独立核实的整个清单文件的 SHA-256 | 指定 `HOPAXIS_SUMS_SHA256`，按镜像顺序下载清单并核对原始字节。若也指定了本地清单，会核对本地文件，失败立即停止。 |
| 可以直连 GitHub 官方发布页 | 两项都省略，在线时只从 GitHub 下载清单，再从镜像下载大文件。官方清单无法取得时停止。 |

`HOPAXIS_MIRRORS` 用英文逗号分隔多个 HTTPS 根地址，末尾的斜杠可省略。地址不含版本、账号、密码、查询参数或片段。默认按顺序尝试各镜像，curl 对暂时性错误最多重试 3 次，校验不符会切换来源，最后允许官方直连。不设镜像时仍可按原方式安装。

**禁止回源**时设 `HOPAXIS_MIRROR_ONLY=1`。在线安装和导入镜像必须同时给出镜像根地址和上述两种独立校验信息之一。脚本禁止跟随重定向，镜像应直接提供文件并具备受信任的 TLS 证书。此开关只控制脚本发出的下载请求，镜像服务器是否自行访问上游、Docker 守护进程及 Compose 如何联网需分别配置。

## Linux 原生安装

在存放可信新版 `install.sh` 的目录中执行。以下用示例域名，使用前替换为自建站点。将可信的发行版清单放在当前目录的 `SHA256SUMS`，通过 `sudo env` 明确传入配置。

```sh
version=v2.18.0
mirrors=https://cn-a.example.com/hopaxis,https://cn-b.example.com/hopaxis
sudo env HOPAXIS_VERSION="$version" HOPAXIS_MIRRORS="$mirrors" \
  HOPAXIS_MIRROR_ONLY=1 HOPAXIS_SUMS_FILE="$PWD/SHA256SUMS" \
  sh ./install.sh node --drivers
```

管理机用 `controller`，同机管理和转发用 `both`，仅装程序可省略角色。只用内置驱动可省略 `--drivers`。更新前备份并停止本机两个角色，确认版本后加 `--upgrade`。原有的本地改动保护仍生效。

只有可信清单摘要时，在上例中用 `HOPAXIS_SUMS_SHA256="$SUMS_DIGEST"` 替换 `HOPAXIS_SUMS_FILE=...`，其中 `SUMS_DIGEST` 从独立渠道取得。若允许访问 GitHub 并使用官方清单，可用以下命令。

```sh
sudo env HOPAXIS_VERSION="$version" HOPAXIS_MIRRORS="$mirrors" sh ./install.sh controller
```

## Docker 与 Compose

在已放入可信新版 `load-image.sh`、目标版 `compose.yaml` 和独立可信的发行版 `SHA256SUMS` 的目录运行。Compose 文件也会决定主机挂载和运行权限，应先核验。下例按正式发布清单的文件名匹配，要求恰好一个条目。

```sh
version=v2.18.0
mirrors=https://cn-a.example.com/hopaxis,https://cn-b.example.com/hopaxis
export HOPAXIS_IMAGE="ghcr.io/loong1996/hopaxis:${version#v}"
(
  set -eu
  awk '$2=="compose.yaml" {n++; line=$0} END{if(n!=1) exit 1; print line}' SHA256SUMS > compose.sums
  sha256sum -c compose.sums
  HOPAXIS_VERSION="$version" HOPAXIS_MIRRORS="$mirrors" \
    HOPAXIS_MIRROR_ONLY=1 HOPAXIS_SUMS_FILE="$PWD/SHA256SUMS" sh ./load-image.sh
  docker compose -f compose.yaml --profile node config --quiet
)
```

脚本根据当前 Docker **守护进程**的架构选择镜像，校验后执行 `docker load` 并检查版本标签。请确认当前 Docker 上下文和项目名，保留原部署的 `.env` 与卷。上一步成功且配置完成后，按角色启动。Node 首次运行前须按 [接入步骤](docker.md#在管理机或其他转发机接入-node) 写入令牌，离线时也给 `docker compose run` 添加 `--pull never`。

```sh
docker compose -f compose.yaml up -d --pull never controller
# 仅在需要运行 Node 且已登记的主机执行
docker compose -f compose.yaml --profile node up -d --no-deps --pull never node
```

## 无公网环境

`--offline` 只读取指定目录，不会尝试下载缺失文件。默认信任该目录的清单，须先确认其来源。若只信任另存的清单或已知摘要，可继续指定 `HOPAXIS_SUMS_FILE` 或 `HOPAXIS_SUMS_SHA256`。Docker 仍需能连接选定的 Docker 守护进程。

- **原生整包**。将正式版 `hopaxis-offline-linux.tar.gz` 与可信外层清单传到新目录。核验整包后再解压，包内含安装脚本、另一份清单、各架构程序和驱动。旧版随包脚本也支持此命令。不要把外层清单或摘要传给读取包内目录的安装器。
- **原生散件**。也可将对应架构程序、所选服务文件、可信外层清单放在同一目录，需要外置驱动时再放入离线整包。运行新版 `sudo sh ./install.sh node --offline /mnt/release --drivers`。
- **Docker**。单独携带 `hopaxis-docker-linux-<arch>.tar.gz`、可信外层清单和经核验的 Compose 文件。使用可信新版脚本运行 `sh ./load-image.sh --offline /mnt/release`，随后按上节启动。原生整包不含 Docker 镜像。

原生整包的校验与安装示例在新目录中执行。

```sh
(
  set -eu
  awk '$2=="hopaxis-offline-linux.tar.gz" {n++; line=$0} END{if(n!=1) exit 1; print line}' SHA256SUMS > offline.sums
  sha256sum -c offline.sums
  tar -xzf hopaxis-offline-linux.tar.gz
  cd hopaxis
  sudo sh ./install.sh node --offline . --drivers
)
```

## 镜像站目录与转发驱动

将发布文件按原始字节放到 `<根地址>/<版本>/<文件名>`，保持 `SHA256SUMS` 原样，包括换行。下面列出 amd64 所需文件，其余架构换成 `arm64` 或 `armv7`。只部署 Docker 时可只同步清单、镜像和 Compose 文件。

```text
hopaxis/
  v2.18.0/
    SHA256SUMS
    hopaxis-linux-amd64
    hopaxis-controller.service
    hopaxis-node.service
    hopaxis-offline-linux.tar.gz
    fetch-drivers.sh
    hopaxis-docker-linux-amd64.tar.gz
    compose.yaml
```

`install.sh --drivers` 在可信清单列出 `drivers/<arch>/realm` 时，从同一版本目录的 `drivers/<arch>/` 逐项核验并取出 `realm`、`gost`、`LICENSE.realm`、`LICENSE.gost`。若使用原版外层清单，镜像或离线安装优先核验整包并只取这四项。镜像未提供整包时，在线安装可改用清单核验过的 `fetch-drivers.sh`。**严格模式搭配旧版发布清单时请同步整包**，旧脚本不支持禁回源参数，会在下载前退出。

独立运行新版 `scripts/fetch-drivers.sh` 时，脚本内固定了各架构的 Realm 2.9.6 与 GOST 3.3.3 上游压缩包 SHA-256。保持压缩包原字节，勿重新打包。每个镜像会先查找 `<根地址>/<HopAxis 版本>/<上游文件名>`，再按原始 GitHub URL 去掉 `https://` 后的路径查找。例如 amd64 可转存到以下位置。

```text
hopaxis/github.com/zhboner/realm/releases/download/v2.9.6/realm-x86_64-unknown-linux-musl.tar.gz
hopaxis/github.com/go-gost/gost/releases/download/v3.3.3/gost_3.3.3_linux_amd64.tar.gz
```

```sh
HOPAXIS_MIRRORS="$mirrors" HOPAXIS_MIRROR_ONLY=1 HOPAXIS_VERSION=v2.18.0 \
  sh scripts/fetch-drivers.sh amd64 ./drivers
# 或将两个上游原始压缩包平放在 /mnt/archives
sh scripts/fetch-drivers.sh amd64 ./drivers-offline --offline /mnt/archives
```

脚本只在输出目录准备已校验的驱动和许可，拒绝覆盖同名文件。用法见[驱动说明](drivers.md)。可在源码根目录运行 `python3 -B scripts/test_china_install.py`，用临时目录、模拟下载和模拟 Docker 验证上述流程。

# 国内分发站与离线安装

可以把同一个已经核验的发布目录复制到国内对象存储、CDN 或自己的 HTTPS 服务器。安装机和 Node 只需连接这些地址。HopAxis 不预置第三方 GitHub 转发站。主机、域名、证书、带宽和缓存均由部署者管理。

## 生成只读镜像

在能取得正式制品的可信电脑上，准备一个含 `SHA256SUMS` 和清单内全部文件的 `dist` 目录。官方脚本、Compose、Linux 二进制和 Docker 离线镜像都在该目录。下面的工具随新版 HopAxis 提供，也可从源码运行 `make build` 后用 `bin/hopaxis` 调用。

```sh
# 签名可选。私钥只保存在可信制作机的私有目录，不上传到下载站。
umask 077
mkdir -p ./private
./bin/hopaxis mirror keygen --key ./private/release.key
# 把输出的 HOPAXIS_RELEASE_KEY 公钥通过可信渠道配置到 Node。
# 在可信构建机核对完整发布清单，通过独立渠道取得下面的 64 位摘要。
: "${APPROVED_SHA256:?请先设置已核验的 SHA256SUMS 摘要}"
./bin/hopaxis mirror prepare --from ./dist --to ./public --version v2.18.0 \
  --sha256 "$APPROVED_SHA256" --key ./private/release.key
```

`prepare` 核对清单原始字节和每个受支持文件的 SHA-256，拒绝重复条目、目录跳转、符号链接、无效文件和同名版本覆盖。通过后才将临时目录整体改名为 `public/v2.18.0`。清单签名是对清单原始字节的 Ed25519 签名，标准 Base64 存入 `SHA256SUMS.sig`。制品与版本的对应关系由制作方核实，Node 更新还会检查实际运行版本。不要签署来源不明的文件。

只复制 `public` 下对应版本的目录到下载站。可以直接用静态站点服务，也可按下列方式在分发机运行只读服务。它支持 GET、HEAD 和断点续传，拒绝目录索引、可写接口和任意文件路径。

```sh
hopaxis mirror serve --root /srv/hopaxis/public --listen 127.0.0.1:19811
```

上述方式需要已有的 HTTPS 反向代理，将下载域名的根路径转发到本机回环端口。也可直接设置 `--listen :8443 --tls-cert /path/fullchain.pem --tls-key /path/server.key`，非回环地址必须配置 TLS。私钥与备份不要放到静态站点目录。下载站与管理面板使用独立的端口、身份与存储。

## 复用现有控制器的 HTTPS 端口

在控制器本机显式配置 `--release-dir /srv/hopaxis/public` 或 `HOPAXIS_RELEASE_DIR` 后重启。此目录只能包含通过 `mirror prepare` 的公开文件，必须是绝对路径，容器中应只读挂载。选项默认关闭。打开「应用中心 → 国内下载」可切换 Node、控制器或 Docker，获得当前域名下带脚本与清单摘要校验的命令。原版 v2.0.0 脚本不支持镜像隔离，面板不会为其生成安装命令，请使用 v2.18.0 同版制品。

下载路径为 `/releases/<版本>/<文件>`，面向可访问该端口的所有人，不需要管理员 Cookie。控制器限制并发下载，不显示目录列表。目标机需先独立核验和信任控制器的 HTTPS 证书。大规模分发建议把同一目录交给独立静态站点，避免下载占用节点管理带宽。

## 安装端全程不访问 GitHub

使用 v2.18.0 发布页的脚本。首次下载脚本本身也要核对独立提供的可信摘要。使用旧版发行包时，额外分发新版安装器，原版清单和文件保持原样。具体命令、驱动路径和安装器摘要核验见[国内下载及离线安装](china-install.md)。下面以已有可信脚本为前提。

```sh
export HOPAXIS_MIRRORS=https://downloads.example.cn,https://backup.example.cn
export HOPAXIS_MIRROR_ONLY=1
export HOPAXIS_VERSION=v2.18.0
export HOPAXIS_SUMS_SHA256="$APPROVED_SHA256"
# 在 root 终端中安装 Node。不会自动启动服务。
sh install.sh node --drivers
# 或在 Docker 主机载入当前架构的完整镜像。
sh load-image.sh
docker compose up -d --pull never controller
```

`v2.0.0` 为旧正式版，未包含新增功能。试用本机开发包时选用 `--version dev` 生成独立目录，客户端须显式设置 `HOPAXIS_VERSION=dev`，使用开发包中同版的脚本和 Compose 文件。开发版必须使用严格镜像模式或 `--offline`，不用于在线升级。

已注册的 Linux Node 可按[节点镜像与缓存配置](node-mirrors.md)固定公钥，避免每次更新手动更换摘要。私钥丢失或泄露时，应停用旧镜像、通过可信渠道更新受信公钥。国内站不可用且启用严格模式时，操作会明确失败，既有转发正常保留。

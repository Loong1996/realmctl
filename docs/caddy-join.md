# 用现有 Caddy 站点接入 Linux 节点

从 v2.7.0 起，浏览器、面板缓存和节点管理可以共用一个 HTTPS 入口，例如 `https://panel.example.org:9800`。**如果已有 Caddy 反代能访问整个站点并透传 WebSocket 升级，就不需要增加路由。** 节点主动连接，不必另开公网管理端口、配置第二个域名、暴露源站或安装 Caddy 插件。业务监听仍使用按线路分配的端口。

## 新机接入

1. 核实正在访问自己的可信面板，以主管理员登录。打开「节点管理 → 接入节点」，填写业务地址和端口池，预览并保存。
2. 核对目标 ID、节点可达的 HTTPS 根地址、部署方式和本机权限。默认「自动选择」。通过普通 Caddy 连接时也可选「HTTPS 反代兼容」。核实域名能在目标机解析，尤其注意内网 DNS、浏览器隧道和容器端口映射。
3. 点击 **复制一键安装并接入命令**，在目标机的交互式 root 终端整段粘贴并执行一次。可以从任意目录开始。终端不再索取指纹、令牌、密码或确认。复制完成就能关掉浏览器，目标机仍须保持安装进程运行。
4. 等终端确认认证心跳和驱动。控制台应显示同一 ID 在线，版本和所需驱动匹配。最后从允许的来源实测一条业务线路。安装进度、服务运行或证书已签发都不能单独证明接入完成。

![一次粘贴向导，显示管理地址、部署和权限](images/node-caddy-desktop.png)

**有效期内请视为临时密码，未使用前泄露可能被抢先认领。** 一台机器一份命令。不要粘贴到聊天、工单、脚本仓库或录屏中。复制受限时点「显示命令」手动复制同一份。重新打开页面只能看到签发状态和原授权范围。需要另一份时，请明确撤销或重新生成。

- 首次认领限 **10 分钟**。认领时先验证控制器，再用本机临时密钥绑定任务。成功认领后原机有 **45 分钟** 完成大文件下载和登记。重试不会延长时限。
- 未知机器抢先认领时立即在原节点撤销该命令。若已完成登记，先检查公钥与连接记录，再按[身份撤销与换机](onboarding.md#换机恢复)隔离设备。撤销不会停止另一台机器的本地转发。
- 临时密钥优先保存在仅 root 可读且有超时的 [Linux 用户密钥环](https://man7.org/linux/man-pages/man7/user-keyring.7.html)。成功后清理。内核禁止密钥环时仅保留在本次进程中，中断后要重新生成命令。登记完成后依靠本机身份自动重连和续期。
- 终端会接收粘贴的原始内容。[Shell 历史](https://www.gnu.org/software/bash/manual/html_node/Bash-History-Facilities.html)、终端录制、主机审计和跨设备剪贴板可能保存它。使用受信终端，完成后清理临时剪贴板。安装器不会改动全局 Shell 设置、清空历史或关闭审计。若签发页面本身不可信，停止操作并先排查面板。

## 部署和下载条件

需要 Linux amd64、arm64 或 armv7，正确的系统时间和足够的可用空间。准备 `sh`、`sha256sum`、`flock`、`awk`、GNU 基础工具、`tar`、`gzip`、受信 CA，以及 curl 或支持 HTTPS 的 GNU wget 和 timeout。安装器会预检并在缺项时停止。普通流程无需向面板提供 SSH 账号。私有站点 CA 须由管理员提前建立可信关系。

| 方式 | 前置条件 | 完成后 |
| --- | --- | --- |
| Linux 原生 | systemd 247 或更高版本，独立数据目录 | `hopaxis-node.service` 启动并开机自启 |
| Docker Compose | 本机 Docker Engine、系统级 Compose v2 插件和未占用的项目及卷名 | 项目 `hopaxis-node`，数据卷 `hopaxis-node-data`。受支持的 systemd 宿主机可使用整镜像更新 |
| 独立 Docker | 本地 Docker 守护进程和独立数据卷 | 运行独立容器，程序按节点权限更新 |

**普通新装无需填写 SHA256SUMS 的摘要。** 面板先按已选版本取得可信摘要，默认跟随面板正式版，可手选版本。在「节点安装包」选择 GitHub、缓存、授权镜像或离线导入。只有面板能访问 GitHub 时，先在面板准备目标架构的包。新节点能访问面板缓存时就能在同一域名完成下载。备用下载地址只处理自动地址不可达的情况。GitHub 直连不使用这个备用地址。

- 项目交付内容包括同一份发布清单、`join-node.sh`、`hopaxis-claim-linux-架构`、相应安装器、程序、服务定义、所选组件或容器归档。不要替换旧版本目录中的文件。仅升级面板、仍指定原版 v2.6.3 节点包，无法使用新通道。
- 面板缓存只覆盖部分架构时，仅在允许官方来源且同一受信清单覆盖目标架构的情况下，才按架构直连 GitHub。严格镜像和禁回源策略继续生效。清单校验失败时不降级。
- 选择本地离线文件时，安装包从已有目录读取。一次粘贴仍需连接可信面板读取已固定摘要的引导脚本、认领和登记。与面板完全断网时不能完成在线登记。批量发现、首次管理代理和既有 IX 中继使用[原有流程](onboarding.md)。
- 单击授权锁定本次部署、地址、版本、架构、驱动和本机权限。安装后默认允许的 13 类按需能力和环境要求见[节点权限](node-permissions.md)。接入不会执行关机、开启 BBR 或主动添加业务防火墙规则。签名策略启用时，控制器须在受信的只读分发目录提供同版 `SHA256SUMS`、`SHA256SUMS.sig` 和配置好的 `HOPAXIS_RELEASE_KEY`。目标机验证 Ed25519 需要 OpenSSL 3。错签、丢失签名或公钥不一致都会停止。

## Caddy 最小配置

在已有站点优先保留当前配置。下面的例子假设 Caddy 在主机上占用外部 `9800`，HopAxis 的 HTTPS 上游只监听 `127.0.0.1:19800`。新装面板可用 `--port 19800` 选择该本机端口。若 Caddy 对外使用默认 443，也可以让面板继续用 `127.0.0.1:9800`，并替换示例中的上游端口。两个进程不能占用同一监听地址和端口。

```caddyfile
https://panel.example.org:9800 {
    reverse_proxy https://127.0.0.1:19800 {
        transport http {
            tls_trust_pool file /etc/caddy/hopaxis-controller-ca.pem
        }
    }
}
```

通过可信管理渠道将控制器数据目录中的公开 `controller-ca.pem` 放到示例位置，供 Caddy 读取。不要复制私钥。上游证书须覆盖 `127.0.0.1`。如果上游是容器网络别名且证书覆盖其他 DNS 名称，请将上游地址改为 Caddy 容器可达的服务地址，在 `transport http` 中设置 `tls_server_name` 为证书实际覆盖的名称。使用公开受信 CA 时可沿用系统信任库。请勿关闭上游验证。

Caddy 负责站点证书和续期。外部站点的域名、证书链和时间须通过目标机系统信任库或明确授权的私有 CA 验证。节点不固定 Caddy 叶证书，正常换证无需重新登记。参阅 [Caddy reverse_proxy 文档](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy)。

若存在路径白名单或统一网页登录拦截，保留面板和现有下载路径，允许 `GET /api/v2/public/node-loader/摘要.sh`、`POST /api/v2/installation-stage` 和 `GET /api/v2/node/channel` 的 WebSocket 升级。请勿向升级请求强加登录跳转、Cookie 或 Authorization。仅开放实际启用的公开分发目录。管理员 API 仍需正常登录。

## 恢复原机

适用于原版 v2.6.3 原生 systemd 节点已安装、仍在运行、从未成功上报，且没有现存业务或待上报用量的情况。先确认原站点、控制器身份和安装来源。不要先执行卸载、重置或撤销。

1. 保留控制器原目录、证书、数据库和密钥，升级控制器，确认所选安装包也已升级。
2. 在原节点记录重新打开接入向导。保持原节点 ID、管理地址、驱动选择和本机授权。若原机部署时使用的是其他地址，请先确认它在新环境仍可信且可达。点 **复制一次粘贴恢复命令**。
3. 在原机 root 终端粘贴一次。安装器将检查官方旧版程序和单元摘要、安装记录、运行进程、本机密钥及控制器绑定，停机前与加锁后都检查数据。符合条件才备份并短暂重启。授权后若尚未安装过，可选「作废旧令牌并新装」。
4. 启动后复核同一公钥、版本、认证心跳和实际监听。面板曾签发过证书但回包丢失时，只向同一公钥重新交付原证书。已在线且存在原机成功记录时，重复执行仅检查，不重新登记。

![移动版原机恢复入口，未显示任何凭据](images/node-caddy-recovery.png)

安装记录位于 `/etc/hopaxis/.node-install`，配置为 `/etc/hopaxis/node.env`，数据位于 `/var/lib/hopaxis/node`。原程序、受管记录及节点库备份保存在 root 私有的 `/etc/hopaxis/recovery-2.6.3.随机后缀`。备份可能包含私钥，不能上传作为诊断材料。新程序无法确认原身份时，迁移保护会尝试恢复旧程序和原记录。新程序已就绪但登记中断时，保留现状重试。

发现其他 ID、控制器公钥已改变、原机公钥不符、未知单元、手工修改、活跃业务或未确认用量时停止。保留现场，先核实原机或走受信换机流程。Docker、OpenRC、SysV 和自定义安装不走这条 v2.6.3 原生迁移路径。

## 凭据和诊断

- **自动选择**先尝试对同一地址执行固定公钥的直连握手，必要时再试标准 WSS。**直连双向 TLS** 只用原协议。**HTTPS 反代兼容** 直接使用 WSS。两种路径都要在提交凭据前核对同一控制器公钥及证书有效期。旧节点不指定管理方式时沿用直连。新程序也可用 `--management-mode auto|direct|wss` 和 `--management-ca`。
- WebSocket 内使用 [Go TLS 1.3](https://pkg.go.dev/crypto/tls) 与 HTTP/2。临时认领证书只允许办完本次登记。登记后换用原生独立节点证书，新建认证会话。续期、撤销、心跳、事件、回执和用量批次去重沿用原协议。忽略外部身份请求头。内层仅有节点接口白名单，不能转发到任意目标。
- 管理通道最多 4096 个，待认证和临时续办合计最多 96 个，内层握手限制 6 秒，未登记连接只允许一次引导操作。[NetConn](https://pkg.go.dev/github.com/coder/websocket@v1.8.17#NetConn) 建立后重新限制单条 WebSocket 消息为 64 KiB。心跳与事件流共用连接，事件流中断时继续认证轮询。反代重载可能暂时断开管理连接，节点会重连并核对版本，不会清除已提交的转发和配额。

| 提示 | 检查项 |
| --- | --- |
| 下载或校验失败 | 检查正式版本、可达来源、同版清单、认领程序与签名策略。不要拿陌生下载站给出的哈希直接授权 |
| 外层 HTTPS | 核对浏览器和目标机使用的域名、CA、中间证书、主机时钟。站点本身不可达时以终端提示为准 |
| 通道返回 403、404、502 | 依次检查网页登录或访问规则、`/api/v2/node/channel` 路径和面板版本、上游监听及证书。若返回 HTML 或重定向，排除对该路径的网页登录劫持 |
| 内层公钥或有效期异常 | 核对真正的控制器身份和时间。不要替换为 Caddy 公钥或自动接受未知指纹 |
| 认领冲突、过期、已撤销 | 检查是否被其他机器使用、配置是否变化。超时后回面板重签。若原机已取得续办资格，在期限内用原命令重试 |
| 发现已有配置、服务或数据，禁止覆盖 | 在报错的节点机[只读检查原安装](join-recovery.md#发现已有配置服务或数据禁止覆盖)。保留原服务、身份和数据卷 |
| 服务或证书未就绪 | 检查本机服务、原身份、授权范围和续办期限，保留现有数据库 |
| 心跳、版本或驱动不符 | 核对节点详情中的最近一次认证上报、实际运行版本、Native 及所选的 Realm 和 GOST |

## 升级和回退

先备份并更新控制器，再在「更新中心」分批升级节点。升级面板不会改写存量直连节点的连接方式。低于 v2.7.0 的程序无法处理反代管理通道。回滚前先完成或撤销未结束的授权，让需要反代的节点在可行的受信网络中切回原生直连并确认新鲜心跳。若没有直连路径，保留支持该通道的版本。自动恢复和回滚前先阅读[更新中心](update-center.md)与[兼容性要求](compatibility.md)。

详细接口见[安装 API](node-installation-api.md)。下一节为脱敏示意和复现方法。

## 命令示意

以下为从面板命令截取的两段结构示例。故意省略了下载函数、完整摘要和授权，**不能直接执行**。请只用自己的面板实时生成，不要手写、拼接或在脚本参数中传票据。

新机安装会先在权限受限的临时目录核验首段引导材料。只有通过校验后，才由安装器从专用文件描述符读取一次性授权。

```text
(
set +x +v +a
set -efu
umask 077
... check Linux, root, prerequisites and HTTPS ...
ha_url='https://panel.example.org:9800/api/v2/public/node-loader/<loader-sha256>.sh'
... download to private directory and verify SHA-256 before execution ...
ha_public(){
  ... pinned release, verified SHA256SUMS digest and approved sources ...
}
ha_install(){
  sh ./join-node.sh native --controller 'https://panel.example.org:9800' --fingerprint '<controller-spki-sha256>' --id 'edge-01' --one-paste auto --scope <scope> 3<<'HOPAXIS_CLAIM'
<redacted-single-use-ticket>
HOPAXIS_CLAIM
}
. "$ha_dir/loader"
)
```

原机恢复仍需完整的外层校验，使用同一节点和控制器。已绑定公钥时还会带上公开的 `--expected-key` 摘要。

```text
... identical verified loader and selected release ...
ha_install(){
  sh ./join-node.sh native --controller 'https://panel.example.org:9800' --fingerprint '<original-spki-sha256>' --id 'edge-01' --one-paste auto --scope <recovery-scope> --recover-join 3<<'HOPAXIS_CLAIM'
<redacted-recovery-ticket>
HOPAXIS_CLAIM
}
... run the verified loader ...
```

## 复现方法

在独立测试目录准备 [Debian ARM64 虚拟机实验室](linux-node-lab.md)、OpenSSL 3、Python Playwright、Chrome、Docker Engine 和标准 Caddy。使用项目 Go 工具链和本地隔离数据。`make VERSION=v2.18.0 linux` 构建三种架构的主程序与认领程序。正式打包还需 [Release 工作流](../.github/workflows/release.yml) 中固定的镜像和组件构建条件。本地测试构建不能冒充正式发行包，也不能写入同名官方目录。

### 用正式文件验收

从项目发布页取得原版 v2.6.3 和待测版的原始 `SHA256SUMS`，对应版本的 Linux arm64 程序、安装器、服务、同架构工具和 Docker 镜像归档。新版还要准备 `hopaxis-claim-linux-arm64`。在各自版本目录核对[独立发布指纹](../scripts/release-pins/)和实际使用的每个文件。不要改写原清单。将测试目录限定为公开的已验证资产，不要挂载用户配置或真实数据。

以下示例在仓库根目录运行，使用已安装的 gh、GNU sha256sum 和 Bash。变量 `CADDY` 指向已核验的标准可执行文件。`LAB_IMAGE` 指向本地已有、受信的 ARM64 容器运行环境。测试不拉取它的镜像，实际运行的是从各版本目录读取、复核后只读挂载的 Linux 控制器程序。

```bash
set -euo pipefail
root="$PWD/bin/join-release-lab"
for version in v2.6.3 v2.18.0; do
  dir="$root/$version"
  mkdir -p "$dir"
  files=(install.sh join-node.sh setup-bbr.sh load-image.sh hopaxis-node.service
         hopaxis-manage.sh hopaxis-manage-linux.py install-panel-docker.sh
         hopaxis-linux-arm64 hopaxis-docker-linux-arm64.tar.gz hopaxis-tools-linux-arm64.tar.gz)
  if [[ $version != v2.6.3 ]]; then files+=(hopaxis-claim-linux-arm64); fi
  args=()
  for name in SHA256SUMS "${files[@]}"; do args+=(-p "$name"); done
  gh release download "$version" --repo Loong1996/HopAxis -D "$dir" "${args[@]}"
  pin=$(cat "scripts/release-pins/$version.sha256")
  (cd "$dir" && printf '%s  SHA256SUMS\n' "$pin" | sha256sum -c -)
  for name in "${files[@]}"; do
    (cd "$dir" && awk -v n="$name" '$2==n {print}' SHA256SUMS | sha256sum -c -)
  done
done

python3 -B scripts/lab_linux/lab.py prepare --docker
test -x "$CADDY"
docker image inspect "$LAB_IMAGE" >/dev/null
lab=(python3 -B scripts/lab_linux/caddy_join.py --caddy "$CADDY"
     --runtime-image "$LAB_IMAGE" --packages "$root" --old-packages "$root"
     --version v2.18.0 --published --out "$root/report")
"${lab[@]}" --mode baseline
"${lab[@]}" --mode existing --watch
"${lab[@]}" --mode unused-token --watch
"${lab[@]}" --mode recovery --watch
"${lab[@]}" --mode recovery --lost-reply --watch
"${lab[@]}" --mode recovery --recovery-conflicts
"${lab[@]}" --mode native --faults --watch
"${lab[@]}" --mode native --signed --close-browser --watch
"${lab[@]}" --mode docker --watch
"${lab[@]}" --mode compose --watch
"${lab[@]}" --mode direct --measure 90
"${lab[@]}" --mode native --measure 90 --resilience
```

`existing` 和 `unused-token` 都先在 v2.6.3 创建节点，后者还会签发令牌。两者都保持目标机为空，升级面板后在原节点上复制新装命令。`recovery` 先在目标机安装原版 v2.6.3，再验证保留原身份的恢复路径。

`--lost-reply` 让原机生成签名请求并由旧控制器实际核发证书，在写入目标机前丢弃响应。`--signed` 使用测试生成的临时 Ed25519 签名，不代表正式发布配置了额外的签名身份。`--faults` 使用两台无路由的空白虚拟机和临时 Caddy 故障规则。`--watch` 只读采样目标机进程参数与环境，不把原始秘密作为检查参数传递。

### 日常回归

```bash
go test -race -count=1 ./internal/control ./internal/node ./internal/distribution \
  -run 'Test(NodeChannel|Channel|OnePaste|RecoveryIdentity|JoinSignature|LocalStatus|PermissionMatrixRoutes)'
go build -ldflags '-X main.version=v2.18.0' -o bin/check-panel ./cmd/hopaxis
python3 -B scripts/test_one_paste.py --binary bin/check-panel --browser both
python3 -B scripts/test_onboarding.py
python3 -B scripts/test_bootstrap_journey.py
python3 -B scripts/test_join_node.py
node --test scripts/test_install_controller_ca.mjs
```

## v2.7.1 正式包复测

使用 [v2.7.1 发布文件](https://github.com/Loong1996/HopAxis/releases/tag/v2.7.1)、原版 v2.6.3、Caddy 2.11.9 和独立的 Linux ARM64 虚拟机。每次从浏览器复制一份命令，粘贴后无需额外输入。下表记录单次从粘贴到确认认证心跳和驱动的时间。各场景均另验真实线路 TCP 回显。

| 起始状态 | 操作 | 耗时 |
| --- | --- | ---: |
| 旧面板已创建，机器未安装 | 原节点复制一键安装命令 | 5.984 秒 |
| 旧面板已签发未使用的令牌，机器未安装 | 作废旧令牌并新装 | 5.680 秒 |
| 原生 v2.6.3 已安装，反代公钥校验失败 | 原机恢复 | 4.779 秒 |
| 旧面板已签发证书，原机未收到登记回包 | 原机恢复，核对原证书 | 4.801 秒 |
| 新机 | 原生 / 独立 Docker / Docker Compose | 6.186 / 8.593 / 8.828 秒 |

原机恢复保留了节点 ID、私钥及数据库文件。错误 ID 或控制器公钥在停机前被拒绝。重复执行成功的命令未触发新登记。另验了两机争用、下载中断续办、Caddy 热重载、三次重启换证、轮询与事件流恢复、节点服务重启及虚拟机冷启动。

按下文同一口径顺序观察直连和经 Caddy 的两个实例，各 90.01 秒。两者都保持一条管理连接、零次新建连接和 20 个文件描述符。直连收发 1402 / 4742 字节，单核 CPU 0.1082%，RSS 75176–77612 KiB。经 Caddy 收发 1942 / 5884 字节，单核 CPU 0.1920%，RSS 77588–80080 KiB。结果限于隔离环境的短时测试，未覆盖生产公网、ACME 自动续期或其他架构实机。

## v2.7.0 候选版隔离验证记录

以下为 v2.7.0 发布前的候选构建结果，使用本仓库的控制器、节点、接入脚本和认领程序。它们在本地编译并使用独立的测试清单。原版 v2.6.3 使用官方原始 Linux 文件，未改写旧清单。正式制品应按上节从发布页单独核对。测试站点使用标准 Caddy v2.11.9，不使用实验桥接进程。HTTPS 上游、外部站点和节点各有自己的密钥。

### 安装与恢复

ARM64 Debian 12 虚拟机每次使用独立系统盘和 2 GiB 内存。新机初始无 HopAxis、令牌、业务数据或预装容器镜像。浏览器只访问临时站点，控制器作为 Linux ARM64 程序在独立容器中运行，只映射到本机回环。浏览器从真实向导复制，SSH 工具仅模拟粘贴到任意工作目录下的交互式 root 终端。只有复现 v2.6.3 基线时使用了旧版手工提示。下表时间均为秒，后三列从粘贴开始累计。

| 场景 | 复制次数 | 额外输入 | 点击到复制 | 已认领 | 进入启动检查 | 认证上线 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 原生，签名镜像，复制后关浏览器 | 1 | 0 | 0.318 | 0.749 | 3.085 | 5.898 |
| 新装 Docker Compose | 1 | 0 | 0.306 | 0.824 | 6.098 | 9.216 |
| 独立 Docker | 1 | 0 | 0.303 | 1.069 | 6.316 | 8.105 |
| 原生 v2.6.3 待登记恢复 | 1 | 0 | 0.297 | 1.079 | 2.294 | 4.915 |
| 原生 v2.6.3 丢失登记回包 | 1 | 0 | 0.308 | 1.066 | 2.273 | 4.814 |

- 基线确认原版下载并校验成功，systemd 仍运行，日志报告控制器公钥指纹不匹配，面板处于待登记且无认证心跳。恢复后原节点 ID、私钥摘要、数据库 inode 未变，控制器只有一条记录，丢包场景拿到逐字节相同的原证书。错误 ID 和错误控制器公钥在认领前即中止，服务 PID、程序和私钥未变。
- 各次安装均在真实控制器提交测试线路，并在虚拟机完成 TCP 回显。重放已成功的命令没有新发证书。三次 Caddy 重启并切换不同公钥的受信证书，均自动恢复 HTTP/2。另核对了热重载、代理中断时继续转发、轮询和 SSE 切换、Node 重启及虚拟机冷启动。
- 两台空白机争用同一命令时只有一台认领成功。故意中断程序下载后，临时目录清理，原机用原命令续办，认领时间未变。反代 403、404、502 和错误内层公钥在终端与面板有不同提示，均未消费授权。
- Chromium 和 WebKit 在 320 与 1360 像素下验证了中英文、拒绝剪贴板、重复点击、权限锁定、重新打开、撤销与重签。Linux 安装时只读抽样进程命令行及环境，检查服务、安装记录、容器和访问日志、浏览器持久存储，未发现本次票据。抽样不能保证所有审计或终端软件均无记录。
- Go 回归覆盖错误外层 CA、重定向、内层身份、过期、撤销、重签、同公钥幂等、长下载跨过首次截止时间、授权范围、控制器重启、伪造头、无证书、路径限制、帧上限、握手超时及降级保护。下载期限通过移动测试记录的时间边界验证。反复建立并释放 24 个管理连接后，认证中与活动槽位均归零，协程计数 50 → 50。重复上报同一计量批次 23 次，入账仍为接收 1024 字节、发送 2048 字节，改内容重放返回 409。

### 直连与反代开销

分别在同一台宿主机上顺序运行两个独立的 Linux 实例。两者都保持 HTTP/2 事件流，按 Linux TCP_INFO 中最外层管理连接的 TCP 载荷计数，不重复累计内层 TLS 和应用字节。CPU 取 Node 所属 systemd cgroup 的用时差占单核的百分比，RSS 和文件描述符取该组进程之和。配置耗时另测 5 次，包含浏览器发起预览、应用和控制器确认完成。

| 指标 | 直连双向 TLS | 自动选择，经 Caddy |
| --- | ---: | ---: |
| 空闲观察 | 90.03 秒 | 90.02 秒 |
| TCP 接收 / 发送 | 1365 / 4605 B | 1884 / 5693 B |
| 已建立连接 / 新主动连接 | 1 / 0 | 1 / 0 |
| 观察期间新增 TLS 握手 | 0 | 0 |
| 单核 CPU | 0.1521% | 0.2112% |
| RSS | 77044–80416 KiB | 78696–80012 KiB |
| 文件描述符 | 20 | 20 |
| 配置生效中位数 | 139.31 ms | 149.19 ms |

握手统计限于稳定连接窗口，根据无新增 TCP 连接、外层字节计数连续、事件流复用和连接测试得出，不含首次授权与建连。前一次并行采样中两个虚拟机的 SSH 检查进程异常退出，未纳入统计。这里记录的是隔离环境短时观察，未覆盖公网时延、生产证书自动续期、不同硬件吞吐或长期负载。

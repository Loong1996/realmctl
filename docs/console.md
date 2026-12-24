# 面板常驻、SSH 主机和第三方接口

v0.5.0 起，管理端 A 的本机所有者可以在浏览器里添加主机、验证登录、安装并配对 B，也能设置面板自启、HTTPS、管理员账号和独立 API。业务流量仍按每台机器已启用的规则转发。

| 入口 | 新安装的状态 | 使用方法 |
| --- | --- | --- |
| 核心服务 `realmctl.service` | 默认只下载程序 | `sudo ./realmctl service install` 启动并启用自启。核心服务负责转发、计量和本机 API |
| 本机控制接口 | 随核心服务运行，固定在 `127.0.0.1:8687` | 供 CLI、面板以及授权的本机应用使用。不要公开整个端口 |
| Web 面板 | 默认关闭，地址为 `127.0.0.1:8686` | `panel` 临时打开，`panel install` 开机自启 |
| 独立第三方 HTTP API | 默认关闭 | 「服务与登录 → 第三方 API」配置，仅提供应用 API、OAuth 及其元数据 |
| 目标机 B | SSH 安装后，管理入口默认在 B 的 `127.0.0.1:8688` | 由 A 通过 SSH 隧道或专用会话访问。B 无需开放新的公网管理端口 |

## 把管理面板设为开机自启

使用 Linux systemd。下面是**新安装**示例，选用仅可信管理员可写的目录。在已有机器上请先看[升级和恢复](#升级和恢复)，沿用实际程序路径和数据目录。

```sh
curl -fsSL https://github.com/Loong1996/realmctl/releases/latest/download/install.sh -o install.sh
less install.sh
sudo env REALMCTL_HOME=/opt/realmctl REALMCTL_INSTALL_PANEL=1 sh install.sh
cd /opt/realmctl
sudo ./realmctl panel account set admin
sudo ./realmctl panel status
```

`REALMCTL_INSTALL_PANEL=1` 同时安装或启用核心服务。设置账号时在可信终端输入两次密码，至少 12 个字符。若选择先从浏览器设置，在管理机可信终端运行 `sudo ./realmctl panel password` 取得本次常驻进程的临时口令。该命令只向终端输出，口令文件位于 `/run/realmctl-panel/login`，权限为 `0600`。重启面板会更换口令，固定账号生效后临时口令失效。

如果 A 已安装并运行新版核心服务，只需在程序目录执行 `sudo ./realmctl panel install`。已有临时面板时，也可以登录并进入「服务与登录 → 面板」，保存访问设置后点击「安装并启动」。切换到 systemd 时会关闭提供当前页面的临时面板，请按新地址重新登录。

在自己的电脑建立到 **A** 的隧道。将账号、地址和 SSH 端口换成管理机的实际值。

```sh
ssh -N -p 22 -L 127.0.0.1:18686:127.0.0.1:8686 ops@a.example.org
```

浏览器打开 `http://127.0.0.1:18686`。选择「服务与登录」，可以直接从状态页进入各项设置。隧道关闭只影响浏览器访问。管理机到目标机的 SSH 连接单独配置。

![服务状态与登录方式，隔离测试环境](images/console-services.webp)

### 访问设置和服务操作

在管理机的「设置」顶部进入「服务与登录 → 面板」。选择连接方式并填写面板端口。要指定网卡 IP 或自签名证书名称，展开「监听范围」。切换到本机 HTTP 时，非回环监听会改为 `127.0.0.1`。保存后重启面板生效。

服务器的 DNS、规则更新方式、程序路径、日志和超时在「设置 → 高级设置」。折叠后仍会提示未保存的修改。点「还原更改」可放弃本页未保存的服务器设置。

| 命令 | 效果 |
| --- | --- |
| `sudo ./realmctl panel` | 前台临时运行。没有固定账号时向终端打印随机口令 |
| `sudo ./realmctl panel install` | 安装、启用并启动常驻面板。依赖已安装的 `realmctl.service` |
| `sudo ./realmctl panel status` | 查询监听配置、服务状态、自启和账号模式 |
| `sudo ./realmctl panel start` / `stop` / `restart` | 改变当前运行状态。停止面板不停止转发 |
| `sudo ./realmctl panel enable` / `disable` | 设置或取消面板开机自启，不改变当前运行状态 |
| `sudo ./realmctl panel configure --listen 127.0.0.1:8686 --https=false` | 保存回环 HTTP 设置。重启面板后生效 |
| `sudo ./realmctl panel uninstall` | 移除 realmctl 创建的面板服务，保留数据、管理员设置和核心服务 |

常驻面板绑定端口并准备好登录后才向 [systemd 报告就绪](https://www.freedesktop.org/software/systemd/man/latest/sd_notify.html)。常驻面板仅允许回环地址使用 HTTP。直接远程访问时请配置浏览器信任的证书。面板填写的证书和私钥是 **A 上的绝对路径**。先保存再重启，在切换成功前保留 SSH 终端。若刚修改过端口，请同时更新 SSH 转发命令或访问链接。

```sh
sudo ./realmctl panel configure --listen 10.0.0.5:8686 \
  --cert /etc/realmctl/fullchain.pem --key /etc/realmctl/privkey.pem
sudo ./realmctl panel restart
```

自签名模式可用 `--https --tls-name panel.example.org`。常驻面板在启动时遇到自身生成的证书过期或指定名称不匹配，会重新签发。请在可信终端用 `sudo openssl x509 -in data/panel-https.pem -noout -fingerprint -sha256` 核对浏览器显示的证书。显式指定的证书由管理员续期，更新后重启面板。不要与机器间的配对证书共用私钥。

### 账号、动态验证码和恢复

[手机登录页](images/console-login.webp) · [深色服务页](images/console-dark.webp)

- 本机所有者在「服务与登录 → 登录」设置固定账号。已有账号时展开「修改账号或密码」。账号支持 1 至 48 位文字、数字和 `_ . - @`，密码至少 12 个字符、最多 1024 字节。修改时需要当前密码。保存后旧会话立即失效。固定账号的浏览器只持有最长 8 小时的会话令牌，重启面板后需重新登录。
- 登录页可切换到「使用个人访问码」。其他操作者在「登录安全」配置自己的验证器。SSH 主机、服务控制、接口证书和本机所有者账号仅由本机所有者维护。
- 绑定验证器时在 5 分钟内添加显示的密钥并输入 6 位动态验证码。使用 SHA-1、30 秒周期。刚使用的验证码不能重复使用，重新登录请等待下一枚。停用验证器需要一枚新验证码。
- 切回临时口令需要核对当前密码并二次确认。记下新口令再关闭窗口。已绑定的验证器继续生效。
- 忘记固定密码时，在管理机执行 `sudo ./realmctl panel account set admin` 重设。`panel account status` 查看状态。终端使用 `panel account disable` 移除固定账号后，需重启面板生成新口令。遗失验证器时参阅[本机恢复方式](operations.md#可选面板二次验证)。

## 用 SSH 安装目标机

管理端 A 上需要运行新版核心服务。B 需要 Linux amd64、arm64 或 armv7，运行 systemd，允许 SSH 登录并能以 root 或免交互 sudo 执行管理命令。从 v0.6.1 起通过「安装并配对」或「接管」自动配对时，若 B 禁用端口转发，A 会使用 realmctl 专用 SSH 会话。无需修改 B 的 sshd。SSH 密码用于登录，无法代替 sudo 的交互式提权密码。B 已手工安装时，v0.6.0 起可[接管并原地升级](adoption.md)。v0.6.0 接管后配对未完成时可[继续配对](adoption.md#继续上次未完成的配对)。B 允许 SSH 转发时也可手动[使用配对码](fleet.md#b-已有-realmctl)。

### 在面板中

在 A 的「全局总览」或「服务器管理」点 **添加服务器**。只有本机所有者可以使用 SSH 管理凭据。其他管理员可以[使用配对码](servers.md#在-a-上连接)或让目标机[主动连接](fleet.md#被控端主动连接)。

![添加服务器的三种连接方式](images/server-add.webp)

1. 选「通过 SSH 添加」。有已保存的登录信息就直接选择，并点「检查服务器」。未关联的 SSH 主机也可以在服务器列表里点「继续添加」。如果登录失败，点「重新选择 → 编辑登录信息」核对账号、端口和凭据。密码和私钥不会回显。
2. 新主机可直接粘贴 `root@edge.example.org:56530`。默认端口为 22。首次添加就能填中文别名，也可以留空自动生成或指定管理跳板。账号密码、独立私钥和系统 OpenSSH 均可使用。
3. 使用账号密码或独立私钥时，点「获取主机指纹」，**从可信的独立渠道核对完整指纹**后再勾选确认。指纹有变化请先核实原因。输入密码或私钥后点「保存并检查」。保存登录信息和检查环境不会安装或重启程序。
4. 选择「只读」或「可管理」。要增删规则，请选「可管理」。新机点「添加服务器」，需要时展开安装选项开启端口计量或补齐依赖。发现已有服务时点「预览接管」，核对程序和数据目录、版本与规则后确认。切换版本会重启 B 的服务，已有连接可能中断。
5. 配对后点「打开服务器」。到「服务器管理」设置该机的[对外访问地址](servers.md#对外访问地址)，以后添加规则就能选用。

**中文别名**可用 1 到 64 个字符，例如 `香港入口` 或 `东京中转 · 01`。开头使用汉字、英文字母、数字或下划线，中间支持空格、点、短横线、中点、下划线和中文圆括号。不使用 IP 地址或保留字 `none` 作别名。别名用于选择 SSH 登录记录，实际连接使用单独填写的主机地址、账号和端口。首次配对会沿用该别名，已配对主机在其他管理端的备注不变。

[在添加服务器时输入中文](images/ssh-alias.webp) · [配置服务器地址和检测](images/route-server-mobile.webp)

同时操作多台机器时，使用「全局总览」下方的「批量维护 → SSH 安装」或「批量升级」。原有的「添加主机 → 保存并测试」、管理跳板、分组、接管和回滚流程仍然可用。批量任务最多 64 台。

在可信控制台核对主机密钥的示例命令如下。

```sh
# 在目标机 B 的可信控制台执行，下面以 Ed25519 主机密钥为例
ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub -E sha256
```

![在管理端添加 SSH 主机和核对指纹](images/console-ssh.webp)

目标 SSH 端口可以是唯一对 A 开放的管理端口。真实业务还需放通所用转发端口和来源。内网机可先登记前置机，再将其选为目标的管理跳板。支持一层显式 SSH 跳板。跳板采用托管密码或私钥时，目标也要使用已核实指纹的托管凭据。跨多跳的业务链路请在[线路](paths.md)中建立。

### 在命令行中

以下命令使用示例地址，实际使用时替换为 B 的地址。`--password` 会先要求核对 SSH 指纹，再隐藏输入密码。不要把密码放到命令行参数、脚本、环境变量或 URL 中。

```sh
sudo ./realmctl ssh allow "东京中转 · 01" root@192.0.2.15:56530 --password
sudo ./realmctl ssh list --details
sudo ./realmctl ssh test "东京中转 · 01"
sudo ./realmctl ssh check "东京中转 · 01"
sudo ./realmctl ssh install --manage "东京中转 · 01"
```

同一台机器只需选择一种登记写法。省略 `--password` 和 `--identity-file` 时走管理机上运行核心服务的系统账号的 [OpenSSH 配置](https://man.openbsd.org/ssh_config)，要求该账号已配置可用密钥和可信的 `known_hosts`。

```sh
sudo ./realmctl ssh allow GuGuYunVPS root@192.0.2.15:56530
sudo ./realmctl ssh allow GuGuYunVPS=root@192.0.2.15:56530
sudo ./realmctl ssh allow --name GuGuYunVPS root@192.0.2.15:56530
sudo ./realmctl ssh allow --alias GuGuYunVPS --host 192.0.2.15 --user root --port 56530
```

| 场景 | 用法 |
| --- | --- |
| 导入受保护的私钥 | `sudo ./realmctl ssh allow edge ops@edge.example.org:2222 --identity-file /root/.ssh/edge --passphrase`。未加密的私钥省略 `--passphrase`。文件最多 24 KiB，不能允许组或其他用户访问 |
| 使用前置机 | `sudo ./realmctl ssh allow ix root@10.22.0.10:6022 --via edge --password`。需先准备好 `edge` |
| 自动化 | 先执行 `ssh fingerprint root@192.0.2.15:56530` 并独立核验。用 `--fingerprint SHA256:… --password-stdin` 从受控管道输入一行密码，不能和主机清单共用标准输入 |
| 改密或修改地址 | 在编辑页操作，或沿用原别名执行 `ssh allow --replace 别名 用户@主机:端口 --password`。切回系统配置时明确指定 `--system` |
| 一次加入两台独立主机 | `sudo ./realmctl ssh allow --batch edge-b ops@edge-c.example.org:2222`。也可以用 `ssh allow - < hosts.txt` 批量登记 |
| 移除 | `sudo ./realmctl ssh remove GuGuYunVPS`，同时移除该别名的托管凭据。依赖它的管理路径会中断。目标机已经生效的业务规则继续运行 |

**旧清单已经有两条记录时**，升级会保留原记录，避免改动现有配对或跳板。先用 `ssh list --details` 核对名称、地址和跳板，再查看服务器管理中的关联。如果两条都是误加、尚未用于配对或跳板，可用 `sudo ./realmctl ssh remove GuGuYunVPS root@192.0.2.15:56530` 一次移除这两条旧记录，再用上面的单主机写法登记。已关联的旧记录先保留，可通过「另存为别名」创建新项，核对配对及依赖后再清理。

## 第三方 API

只使用自带面板管理服务器或添加规则时，可以保持关闭。

| 要做什么 | 在哪里操作 |
|---|---|
| 让其他系统从网络上主动调用 realmctl | 在「设置 → 第三方 API」选择直接对外访问或反向代理 |
| 决定每个应用能看哪些服务器、能读写什么 | 在「应用接入」创建密钥、[按预设批量授权](open-api.md#在面板里分配权限)并设置[有效期](open-api.md#应用有效期) |
| 同机脚本读取流量 | 仅创建有相应权限的服务密钥，使用本机入口 |
| 管理端无法对外提供入口 | 在「应用接入」选择出站连接器，由管理端主动连接接收端 |

本机所有者可从「设置 → 第三方 API」或「服务与登录 → 第三方 API」进入。**首次打开预选「直接对外访问」，确认启用后才新增监听。** 顶部显示当前状态。已有配置会按原方式回填。

| 访问方式 | 需要填写 | 连接示例 |
|---|---|---|
| 直接对外访问 | 域名或 IP、对外端口（默认 `9443`）。默认自动生成证书 | 填 `api.example.org` 后，应用调用 `https://api.example.org:9443/api/v1`。默认监听 `0.0.0.0:9443` |
| 反向代理 | 外部域名，对外端口默认 `443` | HTTPS 由同机代理提供。把「反向代理上游」`http://127.0.0.1:9443` 填入代理配置 |
| 仅本机 | 无需填写 | 关闭独立入口，保留上次配置和应用授权。管理机脚本用 `http://127.0.0.1:8687/api/v1`，请勿将此控制端口公开 |

可粘贴完整的 HTTPS 地址或从面板复制的 `/api/v1` 调用地址，面板会提取域名和端口。直连时，监听端口留空就跟随对外端口。若外网 `443` 映射到本机 `9443`，把「对外端口」设为 `443`，再在「高级设置」填写监听端口 `9443`。指定网卡也在这里调整。

确认前核对调用地址、证书和访问范围。面板不会代配 DNS、反向代理或防火墙。应用设置立即生效，外部连接需要重连，修改对外地址后 OAuth 客户端需重新授权。变更端口或证书失败时，原监听继续服务。核心转发不受影响。点「管理应用授权」为调用方创建密钥和分配权限。

### 直连证书

从 v0.8.0 起，直连时只需填写客户端实际使用的域名或 IP 和端口。生成的证书会匹配该地址，监听 IP 可以不同。三种方式都使用 HTTPS。

| HTTPS 证书 | 适用场景 | 如何接入 |
| --- | --- | --- |
| 自动生成（默认） | 私网、只有 IP、只开放自定义端口，或希望离线部署 | 管理机生成独立的本地 CA 并自动签发服务证书。启用后点「下载 CA 证书」，核对指纹后让调用方信任该 CA |
| Let’s Encrypt | 第三方服务只能使用系统信任的证书 | 使用能从公网验证的域名或公网 IP，阅读并确认订户协议。申请与续期时需要公网能访问管理机的 TCP 80 |
| 自定义证书 | 已有证书或统一管理 TLS | 填管理机上的证书链和私钥文件绝对路径。已有面板证书覆盖 API 域名时可点「使用面板证书路径」。自行续期后重新应用设置 |

[自动生成界面](images/console-api.webp) · [手机上下载 CA](images/api-trust-mobile.webp) · [申请可信证书](images/api-acme-mobile.webp)

**自动生成**不需要域名、外部证书机构或额外的验证端口。首次连接时，从可信的 HTTPS 面板或 SSH 本机转发下载 `realmctl-api-ca.pem`，通过独立可信渠道核对 CA 的 SHA-256 指纹。将 CA 只配置在需要连接的应用中，保留证书链与主机名校验。服务证书通常有效 90 天，约在剩余 30 天时自动续期。只要本地 CA 没有更换，客户端不必重复导入。只支持公共信任库的应用请选择其信任的证书。

**Let’s Encrypt** 使用 [HTTP-01](https://letsencrypt.org/docs/challenge-types/#http-01-challenge)。TCP 80 需可绑定，验证请求要直达管理机所选监听 IP 的 80 端口。检查域名的 A 和 AAAA 记录、NAT 和防火墙。验证端口只临时响应指定的挑战路径，不提供管理接口或 API。若 80 已被占用，可改用现有 HTTPS 反向代理或自定义证书。申请会把域名或 IP 发送给证书机构，签发结果进入[公开透明度日志](https://letsencrypt.org/docs/ct-logs/)。[公网 IP 证书](https://letsencrypt.org/2026/01/15/6day-and-ip-general-availability/)使用短期证书配置，约在有效期过半时开始续签。

申请任务在管理机后台进行，关闭浏览器不会取消。面板显示申请进度，可点「取消申请」。新设置验证通过后才切换，申请失败时原服务保持不变。自动续期成功后，后续连接使用新证书。续期失败会保留原证书并定时重试，不会切换为明文或改用其他签发方式。原证书过期后新连接无法验证，请及时处理状态提示。

```sh
# 同机部署 HTTPS 反向代理，代理上游指向 127.0.0.1:9443
sudo ./realmctl api enable --listen 127.0.0.1:9443 --origin https://api.example.org
sudo ./realmctl api status
sudo ./realmctl api disable
# 复用上一次保存的配置
sudo ./realmctl api enable
```

新建非回环监听时，省略文件路径会自动生成证书。手工运行 `serve --api-*` 会覆盖持久化设置，此时面板只显示状态。外部应用请使用「应用接入」授权的密钥或 OAuth，详见[第三方接口](open-api.md#跨机接入)。

## 升级和恢复

1. 备份原程序、完整数据目录、服务单元及外部证书。运行 [README 的固定版本安装步骤](../README.md#一键安装)，保持原目录。默认不重启服务。旧核心仍在运行时请在维护窗口重启 `realmctl.service`，再打开新版面板。重启核心可能中断转发。
2. 确认 `version`、`panel status`、`api status`、`ssh list --details`，检查既有规则、流量和配对。旧版只有 `ssh_hosts` 时继续沿用系统 OpenSSH。原有临时面板与个人访问码仍可用。
3. 旧核心无法识别托管证书配置。回退到 v0.7.1 或更早版本前，先备份完整数据并切回自定义证书或同机反向代理。要彻底关闭时，执行 `sudo ./realmctl api disable` 后停服，将 `api-listener.disabled.json` 一并移入安全备份，避免旧核心读取不支持的字段。
4. 若回退到不支持常驻面板的版本，先停止并移除新版常驻面板单元。需要完整恢复时，在停服后还原同一份备份中的程序与数据，核对后再启动。

### 凭据放在哪里

- `data/api-tls/` 保存独立 API 的本地 CA、服务证书和 ACME 账号密钥。目录权限为 `0700`，文件权限为 `0600`。**这些文件含私钥，不要直接发给调用方。** 请通过面板下载或用 `realmctl api ca` 导出公开 CA。完整备份要包含该目录。恢复时先核对持有的 CA 指纹。本地 CA 有效期为 10 年，更换 CA 后需重新分发信任证书。只导出转发配置不会带出证书。

- 管理端在 `data/ssh-profiles/profiles.json` 保存主机元数据和加密的凭据，最多 512 个别名、12 MiB。`master.key` 在同一私有目录中独立保存。使用 [AES-GCM 随机 nonce](https://pkg.go.dev/crypto/cipher#NewGCMWithRandomNonce)，绑定别名、账号、地址、端口、认证方式和指纹。托管登录使用 [Go SSH 客户端](https://pkg.go.dev/golang.org/x/crypto/ssh)，在发送登录凭据前核对服务器公钥。
- 固定账号的 `data/panel-account/owner.json` 只保存用户名、版本标记、随机盐和 [Argon2id](https://pkg.go.dev/golang.org/x/crypto/argon2) 校验值。参数为 32 MiB、3 轮、并行度 1。认证器密钥位于 `data/panel-mfa/factors.json`。密码存储原则可参考 [OWASP](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html)。
- 能同时读取加密数据和本机密钥的管理员可以恢复 SSH 凭据。请限制管理机及其备份的访问，备份时加密整个目录，恢复时保留原权限。只导出转发配置无法恢复这些凭据。主机列表、个人账号和第三方 API 均不提供取回已存 SSH 密码或私钥的功能。

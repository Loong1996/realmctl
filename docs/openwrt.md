# OpenWrt Node 和 LuCI

HopAxis v2.18.1 提供 OpenWrt 24.10 的独立 Node 和可选的 LuCI 管理页。适用于使用 `opkg`、`procd`、`uci` 的设备，管理面板可以运行在其他 Linux 主机上。采用 `apk` 的固件不能安装本页的 IPK。精简版仅有控制器，请使用标准版 Node。

v2.18.1 的 LuCI 页面使用 React。路由器保存的是静态脚本，运行时随可选的 LuCI 包分发，由管理员的浏览器执行。无需在路由器安装 Node.js 或访问外部前端资源。UCI 继续负责公开配置的校验、保存和应用。敏感操作需要单独复核管理身份与来源。

## 确认架构和存储

在路由器上执行 `command -v opkg`、`opkg print-architecture`、`free` 和 `df -h /overlay`。为解包、程序、SQLite、流量历史和升级预留空间。低内存设备应先在同型机器验证启动、LuCI 查询和业务峰值。请先同步系统时间，否则 HTTPS 验证、令牌有效期和日志日期都可能不正确。

| 设备 | 构建参数示例 | 注意事项 |
| --- | --- | --- |
| x86-64 | `amd64=x86_64` | 64 位小端 Linux |
| ARM64 | `arm64=aarch64_generic` | 按设备实际列出的 `aarch64_*` 选择包架构 |
| ARMv7 | `armv7=arm_cortex-a9_vfpv3-d16` | 需兼容 ARMv7 和 VFPv3 |

不要强制跳过架构校验。安装前通过可信渠道取得同一版本的 IPK 和校验清单，核对下载文件的 SHA-256。自行构建见文末。

## 安装和配置

1. Node 依赖 `base-files`、`procd`、`uci` 和 `ca-bundle`。网页另需 `luci-base`、`rpcd`、`ucode-mod-fs`。网页登记与清理使用路由器直接提供的 HTTPS，例如配置了可信证书的 uHTTPd。请只从受控管理网络访问 LuCI，不要开放给公网。
2. 将校验通过的 IPK 放入路由器临时目录。以下以 ARM64 为例。全新安装默认不启动或启用开机自启，重载 rpcd 可能短暂影响其他会话。

```sh
cd /tmp
opkg install './hopaxis-node_2.18.1-1_aarch64_generic.ipk'
opkg install './luci-app-hopaxis_2.18.1-1_all.ipk'
/etc/init.d/rpcd reload
```

3. 在控制器「节点管理」保存机器，从可信渠道核对控制器的完整 SHA-256 公钥指纹。进入 LuCI「服务 → HopAxis」，填写带端口的控制器 HTTPS 地址、节点 ID 和 64 位十六进制指纹，点击「保存并应用」。也可以在 `/etc/config/hopaxis` 的 `main` 小节设置 `controller`、`id` 和 `fingerprint`。这三个字段只存公开设置，变更不会自动重启进程。
4. 在控制器为该节点签发单独的一次性令牌，有效期 10 分钟。以下两种方式任选其一，写入后尽快启动。不要使用批量发现密钥。

## 首次写入

### 通过 LuCI

用具有 HopAxis 写权限的 `root` 登录。使用顶层 HTTPS 页面，核实地址、证书和已应用的控制器设置。浏览器出现证书警告、需要手工跳过验证、使用他人代理或页面嵌在其他工具中时，请改用可信 SSH。页面脚本不能判断管理员是否手工信任过异常证书。

1. 在「登记与运行状态」点击「首次写入令牌」，确认已核实当前路由器的 HTTPS 证书。
2. 把令牌粘贴到专用密码框，点击「确认首次写入」。关闭浏览器保存密码提示。写入只保存登记文件，仍需手动启动。
3. 如果提交后未收到明确结果，先刷新页面，不要反复提交。已有登记文件、非空节点数据目录或权限异常都会阻止再次写入。

该操作只接受同源 HTTPS POST，服务端核验安全会话 Cookie、管理员身份、写权限、来源和 LuCI 的 CSRF 令牌。只经请求体和固定程序的标准输入传递登记凭据。它不会进入 UCI、ubus、URL、程序参数、状态返回或归档。不要开启 HTTP 请求体抓取、调试转储或录屏。缺少安全上下文、浏览器不发送来源、HTTPS 在外部代理终止、只读或非 root 登录时，网页写入和清理不可用。

### 通过 SSH

以 root 登录可信终端，确认没有会话录制。运行以下命令，在无回显状态下粘贴单行令牌，按回车，然后按 Ctrl+D 结束。不要把令牌写进命令、环境变量或 shell 历史。

```sh
(
  set -e
  old=$(stty -g)
  trap 'stty "$old"' EXIT
  stty -echo
  /usr/bin/hopaxis openwrt enroll
)
```

两种方式都只向 `/etc/hopaxis/enrollment-token` 原子创建新文件，权限为 `root:hopaxis 0640`。父目录须为 `root:hopaxis 0750`，`node`、`events` 子目录为 `hopaxis:hopaxis 0700`。身份目录必须为空，包含挂载点自带文件时请预先准备独立的空目录。不要以软链接代替这些目录。不要用通用令牌命令覆盖已存在的登记文件。

## 启动、停止和核实在线

使用「启动」「停止」「重启」「开机启动」和「取消开机启动」，或使用下列命令。停止与重启会中断连接。先确认控制器已收到心跳，再从业务端验证线路，最后决定是否开机启动。

```sh
/etc/init.d/hopaxis check && /etc/init.d/hopaxis start
/etc/init.d/hopaxis status
ubus call hopaxis status
```

`ubus call hopaxis` 需要安装 LuCI 包并重载 rpcd。页面每 10 秒分别查询 procd 运行状态、开机状态和 Node 私有 Unix 套接字。管理连接显示「在线」表示节点 ID 与指纹匹配，最近 20 秒内有成功的认证心跳、内置驱动可用且没有报告配置分歧或运行错误。低频心跳可能造成间歇显示超时。正在登记、登记被拒绝、已登记等待心跳、接口不可达和身份或驱动不匹配会分别提示。进程存在不能证明线路可用。

控制器确认已登记且持续在线后，才能在 SSH 中移除一次性令牌，保留节点身份。需要开机自启时再执行第二行。

```sh
rm -f /etc/hopaxis/enrollment-token
/etc/init.d/hopaxis enable
```

若首次登记被拒绝，先核对控制器时间、节点 ID、证书指纹和控制器登记状态。若确认**尚未登记**且本机 Node 仍在等待，可签发新令牌后通过受保护的标准输入调用 `hopaxis node-status --retry-token` 向该进程重试。该命令拒绝直接从终端明文读取，以下用无回显管道，不会重写身份或旧令牌文件。成功后按上文清理旧文件。已有身份或状态不明确时请先停止、备份并核实原设备，勿清空数据库强行重登。

```sh
(
  set -e
  old=$(stty -g)
  trap 'stty "$old"' EXIT
  stty -echo
  head -n 1 | /usr/bin/hopaxis node-status --data /etc/hopaxis/node \
    --id "$(uci -q get hopaxis.main.id)" \
    --fingerprint "$(uci -q get hopaxis.main.fingerprint)" --retry-token
)
```

## 按日查看和清理

在「HopAxis 按日日志」选择 UTC 日期。点「刷新日志」重新加载，可查看时间、事件、当日字节数及容量提示。SSH 也可直接查看，例如下列命令中的日期请换成已有归档日期。

```sh
/usr/bin/hopaxis openwrt days
printf '%s\n' '{"day":"2026-12-30"}' | /usr/bin/hopaxis openwrt read
```

- `/etc/hopaxis/events/YYYY-MM-DD.log` 只记录本 Node 的固定事件，如启动与退出、管理连接变化、登记状态、配置生效、续期失败和采样错误。只保存 UTC 时间与类别，查看时再次过滤，异常记录会被隐藏。页面不读取 `logread`、任意路径或其他服务日志。
- 关闭浏览器后 Node 仍会记录事件。每 10 秒检查一次连接状态，变化时记录，稳定时每 30 分钟记录一次。同类运行错误每分钟最多记一条。突发故障、锁冲突、设备断电或存储异常可能使事件缺失，不适合审计取证。
- 每日最多 16 KiB，最后不足一条记录的空间保留。写满暂停，次日或清理后恢复。每次写入清除早于最近 7 个 UTC 日的归档，总计最多 112 KiB 正文。停机期间旧文件会留到下次写入。时钟早于 2024、达到 2100 或日期回退至最近归档之前时暂停写入，请校时。无法列出时检查属主、权限、文件数量和是否混入软链接或外来文件。
- 只有符合上文 HTTPS 条件的 root 管理员可以在网页清除。选中并查看日期，点「清除所选日期」，逐字输入提示，例如 `清除 2026-12-30`。服务器核对日期、确认文字和整份日志的内容摘要。确认前有新记录时请刷新后再核对。一次只删除该日文件，操作不可撤销，运行中的节点可能在当天重新建档。没有批量清空、任意文件访问或通用命令执行权限。

## 运维边界

- Node 由 procd 以 `hopaxis` 低权限账户运行，数据目录是 `/etc/hopaxis/node`。默认使用内置转发，不开启远程升级，不自动改防火墙、授予内核 NAT 或系统网络管理权限。请核对高位业务端口、管理出站和业务入站。
- SQLite 和流量历史会持续写盘。空间有限时请准备可靠持久存储，确保启动前挂载且权限正确。备份包含节点私钥，不要将同一份数据恢复到两台在线设备。
- 升级前停止服务并备份，安装同一版本的两个包，重载 rpcd 并强制刷新 LuCI 后核对设置，再手动启动。卸载前先停止并禁用，再执行 `opkg remove luci-app-hopaxis hopaxis-node`，保留节点数据供核查。

## 自行构建和验证

在 v2.18.1 源码根目录执行，需 Go、Python 3 和 Node.js。可以只提供一个 `--arch`。`--bin` 指定 Linux 程序目录，`--out` 指定包目录。相同程序、许可文件、源码、`SOURCE_DATE_EPOCH` 和打包工具版本生成相同内容。

```sh
make -j3 VERSION=v2.18.1 linux
python3 -B scripts/openwrt.py --version '2.18.1-1' \
  --arch amd64=x86_64 --arch arm64=aarch64_generic \
  --arch armv7=arm_cortex-a9_vfpv3-d16
(cd bin/openwrt && shasum -a 256 -c SHA256SUMS)
python3 -B scripts/openwrt_test.py
go test -p 2 -mod=readonly -race ./internal/openwrt
```

修改 `frontend/openwrt.jsx` 后，先在仓库根目录执行 `make panel` 再打包。网页验收使用 Python Playwright、Chromium 和 WebKit。测试从 IPK 读取脚本，在本地模拟 LuCI 上下文中检查只读与访客权限、首次写入令牌、服务控制、归档日期切换、清除确认和退出页面后取消轮询，随后将两款浏览器提交的表单交给包内 ucode 处理逻辑核对。

本地测试另覆盖三架构构建、IPK 结构、隔离目录和真实 Node 回环 TLS 登记。尚未在实体 OpenWrt 运行 uHTTPd、LuCI、rpcd 或 procd 验收。

实现参考 OpenWrt 24.10 的 [包格式](https://github.com/openwrt/openwrt/blob/openwrt-24.10/scripts/ipkg-build)、[服务框架](https://github.com/openwrt/openwrt/blob/openwrt-24.10/package/base-files/files/etc/rc.common)、[默认安装行为](https://github.com/openwrt/openwrt/blob/openwrt-24.10/package/base-files/files/lib/functions.sh)和 [LuCI 请求分发](https://github.com/openwrt/luci/blob/openwrt-24.10/modules/luci-base/ucode/dispatcher.uc)。

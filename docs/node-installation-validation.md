# 新机安装与管理验收记录

2026-12-30 · HopAxis 开发版 · [安装步骤](onboarding.md) · [迁移检查](compatibility.md) · [接入 API](node-installation-api.md)

**新机主流程通过。** 从已核验的分发包开始，在真实控制台复制命令，粘贴到没有 HopAxis 的 Debian ARM64 虚拟机。服务从 SSH 终端接收指纹确认和隐藏输入，完成安装、持证心跳及真实业务回显。测试用系统盘、证书、账号和转发端点均独立于生产环境。

## 可核验的证据

| 材料 | 如何复核 |
| --- | --- |
| [实际生成的安装命令](examples/node-install.sh) | 原始剪贴板内容的 SHA-256 为 `2dcfd05289b034fd3a2105bf8ec8db67b7bc21a04f4e23e4e67d659b66a7988f`。自动化将原文发入 SSH 交互终端。展示文件另加说明，替换了两个地址、节点 ID、指纹和进度标识。样例不能用于实际安装 |
| [下载请求和逐文件核验](evidence/node-installation/downloads.json) | 共 13 组。`native`、`drivers`、`compose`、`docker`、`curl`、`wget`、`fallback` 记录镜像实际响应。`cache-*` 分开记录上游请求和客机安装器报告的路径，客机再匿名下载核实摘要。`failure-paths` 是故障注入记录，含预期的拒绝与断点续传 |
| [双前置关机切换](evidence/node-installation/dual-front.json) | 保留切换时间、当前前置、认证心跳、原 TCP 连接连续性和业务方案摘要 |
| [三架构程序执行](evidence/node-installation/architectures.json) | 对比原生程序、小包及 Docker 归档内文件的摘要，并记录真实认证、转发和重启结果 |

以上文件记录测试时的状态。镜像、驱动、SSH 和中继的主要样本使用 `dev` 清单 `724d61e2061ad83c6a6830096ccf47b1212f9cf4cb0ff57708309ea50f6e2093`。控制器在后续回归中重新构建。系统服务升级、凭据恢复等项目还使用了独立的较早构建和带测试版本号的本地程序。**安装时须核验实际交付批次的清单摘要**，不要复用本文的样本值。

[原始验收截图](https://github.com/Loong1996/HopAxis/tree/v2.18.1/docs/evidence/node-installation)与上表的测试记录一同保留。

## v2.18.1 经典主题操作图

下列截图于 2027 年 1 月 2 日在隔离环境重新拍摄，供查找当前界面中的操作入口。地址、端口和节点名称均为示例。

- 接入节点可查看[桌面安装向导](images/node-installation/wizard.png)、[手机安装向导](images/node-installation/wizard-mobile.png)和[上线回执](images/node-installation/online.png)。
- 批量部署可对照[安装包与缓存](images/node-installation/packages.png)、[SSH 批量结果](images/node-installation/ssh.png)和[一台前置离线后的中继切换](images/node-installation/relays.png)。
- 管理转发内核可参考[手机英文内核页](images/node-installation/kernels-mobile.png)和[只补装入口 C 的变更预览](images/node-installation/draft-mobile.png)。

## 已通过

### 1. 从空白 Linux 到第一条可用线路

- 在 Apple Silicon 的 Virtualization.framework 中使用独立 Debian 12.15 ARM64 系统盘，Linux 6.1、systemd 252。初始检查包括 HopAxis 程序、脚本、目录和镜像均不存在。没有外接网卡或默认路由。只通过虚拟机通信通道接入本次实验的 HTTPS、SSH 和回显端口。客机无法访问 GitHub、Release 资源域名、GHCR、Docker Hub 或其他公网主机。
- 登录真实控制台，从「接入节点」「安装新节点」及「批量接入」取回浏览器剪贴板内容。新机工作目录为空，未修改命令、预传接入脚本或创建登记令牌文件。控制器签发时机在终端进入隐藏输入之后。
- 原生 systemd、原生附带 Realm 与 GOST、独立 Docker、Compose 均确认服务状态、管理端登记、mTLS 认证心跳、版本、驱动及 65,536 字节 TCP 回显。原生与两种容器模式重复执行保留原身份与进程或容器，整机重启后再次收到心跳和 65,536 字节回显。容器使用 UID/GID 65532、只读根文件系统及独立数据卷，未挂载宿主 Docker 套接字。
- 单独保留 curl、单独保留 GNU wget 均完成新机安装。控制器内置 CA 模式在未预装该 CA 的客机上成功，证书库摘要保持一致。证书名称不符、手填镜像和未授权地址不能取得控制器的临时信任。

### 2. 国内下载与故障恢复

- 七组镜像正向用例共有 41 个成功响应和 8 个预期 404。第一份 `SHA256SUMS`、`join-node.sh` 及后续各层文件都核对了独立清单。原生取同版 `install.sh`、对应架构程序及服务定义。勾选驱动时只额外取得本架构驱动包。Docker 使用 `load-image.sh` 和本架构整镜像。
- 控制器缓存五组用例中，切断上游后二次准备分别复用原生 5 件、带驱动 7 件、Compose 4 件、独立 Docker 4 件及混合来源 5 件。每台客机登录后均通过 64 KiB TCP 回显。混合来源中，首选 HTTPS 站未获信任，7 次 TLS 尝试被拒，所有 5 件最终由已批准的同源控制器提供。
- 主站 TLS 超时两次，随后接入脚本、安装器、程序、服务和驱动分别遇到 404，备站补齐。程序传输中断后从同一站点的第 524,288 字节发出 Range 请求，收到 206 并完整核验。所需站点全不可达、跨站重定向、清单或程序被改动、缺少 `join-node.sh`、选错架构、实际 ELF 不符均停止安装。另测了篡改接入脚本和证书不受信。
- 非 root、缺少下载器、缺 CA 和没有 systemd 的原生环境返回对应提示。真实 SSH 本地转发下，向导拒绝把浏览器回环地址当作远端默认地址。初次登记中断后可接续。实等十分钟令牌过期并重启系统，旧凭据被拒，新令牌能完成登记。另一台机器重放已消费凭据未能接管 ID。
- 检查命令、终端、历史、控制器和服务日志、进程参数与环境快照。SSH 部署还检查任务、审计和控制器存储。未发现本次输入的登录密码、私钥和登记令牌明文泄漏。进程检查为抽样，不能覆盖每一个瞬时进程。

### 3. SSH、受限中继与转发连续性

- 真实浏览器导入无密钥 CSV。直连使用口令和已经授予的非交互 sudo，另一路经受限跳板使用加密私钥。主机指纹错误被拒。批量分别安装原生和两种 Docker 模式，每台确认心跳及 64 KiB TCP。重复安装已有身份、越权增加持续授权和旧预检均被拒绝。
- 专项覆盖排队取消、在登记中取消、控制器重启、未用凭据回收、原配置保留、单台失败和仅重试该台。新机仍能沿用首次启动的进程。已在线节点的身份未变。管理失联期间旧连接与新连接均能继续转发。
- 分别验证 IX 可以访问前置内网、IX 无任何主动远端路由且只有前置能 SSH 到 IX。后一场景经核验的跳板传包，前置使用专用权限维持回环通道。缺少持续授权时未建立账号或监听。前置断线重连、IX 重启、手动主备切换与自动备用均已覆盖。
- 三台独立虚拟机分别作为前置 A、前置 B 和 IX，使用各自的系统盘、SSH 密钥和 Node 身份。A 整机关机，约 5.24 秒后观察到经 B 的新认证心跳。B 接管及 A 恢复后确认切回都做了新连接校验。**原 TCP 套接字未重连，73 轮合计 4,784,128 字节全部匹配。** IX 进程、身份及业务方案保持一致。此时间只描述本次实验。

### 4. 内核、升级和原有业务

- 三个真实入口只有 C 缺少 Realm。浏览器只为 C 创建一项安装任务。预览返回后草稿、三条路径、端口和落地保持一致，旧确认返回 409。重新确认后，三路回显合计 196,608 字节，重启 C 后再次全部通过。无本机授权和在用卸载均被拒绝。
- 在 Debian 普通用户和非特权只读容器内覆盖 mTLS 取包、本地离线包、权限、失败补偿、升级和回退。目标程序使用真实 Realm 2.9.6 和 GOST 3.3.3。旧版本识别使用仅报告旧版本号的替身。容器生命周期专项使用只读挂载的测试入口，另有上文的真实镜像首装。
- 从 v2.1.0 标签 `1945f88` 的程序、安装器及单元开始，验证同机升级、缺失自有单元修复、授予更新权限，随后由控制器请求本地构建 v2.2.0 → v2.2.1 → v2.2.0。逐次检查运行程序摘要、进程和原节点公钥。带内核和前置授权的新安装也完成相同验证。这些测试使用本地构建，未用正式发行制品。
- 临时 Compose 项目和原生进程监管分别验证控制器及 Node 切换、回滚、候选启动失败恢复、备份和连接保持。实际部署参数、数据卷、挂载、用户及权限变化有单独拒绝用例。
- 隔离 Linux 容器 58 项通过，包括 TCP/UDP、共享端口、限速、配额、断网计量、监听恢复和低磁盘空间。MySQL 8.4、PostgreSQL 17 各 106 项通过。公开 SDK 的 Python、TypeScript、PHP 验证通过。普通读写 API 密钥对 22 个受限接口的 44 次请求均被拒。浏览器矩阵覆盖 Chromium 与 WebKit 的 320、390 和 1440 像素视口，合计 348 项通过。矩阵使用部分模拟响应，新机、SSH 和中继另以真实客机验收。

## 未通过及复测

| 首次异常 | 处置与结果 |
| --- | --- |
| 快速从新增节点表单切到接入向导，旧弹窗的关闭事件使轮询停止 | 复现时证书与心跳正常，页面停在等待登记。改为只清理已经移除的表单。新增 WebKit 回归由失败转为通过，手机深色新增节点及其他入口已重测 |
| systemd 的 DynamicUser 标准目录链接导致受管升级启动失败 | 只接受系统创建的固定路径、可信父目录和对应服务用户的 0700 目录。通用链接仍拒绝。真实升级与回滚已通过 |
| 过长的数据路径使本机状态套接字绑定失败 | 缩短绑定时的路径引用，实际套接字保留在原私有目录。macOS 长路径、Linux、旧接口重建及空凭据测试通过 |
| 首次上报内核清单影响了无关的 Native 批量作业 | 只核对本次依赖的节点与内核。相关授权变更仍中止，浏览器批量和组扩容通过 |
| 并发启动过多测试虚拟机时，客机出现 ext4 日志中断、文件系统只读、启动冻结或系统工具异常 | 回收客机，使用新系统盘串行或分阶段重建。相同测试包复测通过。虚拟化环境异常的底层原因仍未确定 |
| 早期容器测试的回显程序无执行位，旧控制器与新前端资源摘要不一致 | 固定测试镜像入口执行权限，重新编译同版控制器。真实容器恢复与 GET/HEAD 资源指纹检查均通过 |

## 环境未覆盖

- 新机从零安装全过程只在 Debian ARM64 虚拟机执行。amd64、armv7 运行验证使用本机 Docker 的仿真，未在这两种物理 CPU 上启动完整 systemd 新机。三台前置与 IX 测试机共享一台物理宿主，没有实测跨机房故障或公网吞吐。
- 未使用商业 CDN、真实运营商 IX、生产 SSH 账号和正式签名发布源。没有执行宿主防火墙变更、特权 NAT 写入或购买和分发 FXP。Nginx、socat、NAT 和 FXP 的操作边界见[内核支持表](kernels.md#支持范围)。
- 未使用真实旧版本 Realm/GOST 二进制验证全部迁移组合。移动端检查为窄屏浏览器和未签名 APK、IPA 的构建与结构检查，未验证真机安装或商店分发。

## 如何复测

只使用隔离主机。按[新机实验](linux-node-lab.md)、[SSH 实验](linux-ssh-lab.md)、[中继实验](linux-relay-lab.md)、[内核测试](kernels.md#验证)和[三架构检查](arch-acceptance.md)准备对应环境。先核实每个测试目录和清单的来源，跨构建时分别记录摘要。避免同时运行多个占用虚拟机的套件。

```sh
go vet ./...
go test -race -p 3 -count=1 -timeout 45m ./...
sh scripts/test_console.sh "$CONTROLLER"
python3 -B scripts/test_console_next.py --browser both --binary "$CONTROLLER"
python3 -B scripts/lab_linux/failure_paths.py --binary "$CONTROLLER" --packages "$PACKAGES" --sha256 "$PIN"
python3 -B scripts/lab_linux/kernel_draft.py --binary "$CONTROLLER" --packages "$PACKAGES" --sha256 "$PIN"
```

如需重新汇总请求，请先用同一份清单执行 `journey.py` 的 `native`、`drivers`、`compose`、`docker`、`curl`、`wget`、`fallback`，再执行 `cache_journey.py` 的 `native`、`drivers`、`compose`、`docker`、`fallback` 和全部 `failure_paths.py` 用例。汇总器先核验发布目录，再只导出白名单字段。`mirror-1`、`mirror-2` 按每个用例首次出现的顺序编号。

```sh
python3 -B scripts/lab_linux/download_report.py --packages "$PACKAGES" --sha256 "$PIN" --output downloads.json
```

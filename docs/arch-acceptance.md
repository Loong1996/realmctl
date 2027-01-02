# Linux 发行包架构验收

`scripts/test_release_arch.py` 使用本机 Docker 对 Linux amd64、arm64 和 armv7 的真实发行文件做离线验收。每个架构独占一个临时容器，容器里的控制器、Node、Realm 和 GOST 都运行该架构的程序。默认串行测试全部三个架构，任一阶段失败即返回非零状态。

## 准备

- 在 Linux 或 macOS 上使用 Python 3.10 或更高版本、Docker CLI 和本机 Unix 套接字。Docker 已能运行待测架构的 ELF 程序。跨架构需要本机已有的仿真支持。
- 使用可信的本机 `node:24-bookworm-slim` 镜像作为测试载体。也可用 `--image sha256:<64 位本地镜像 ID>` 指定等效的可信 Linux 镜像。要求镜像内有 `/usr/local/bin/node`，不声明数据卷。镜像 ID 指 `docker image inspect` 显示的本机 ID。
- 提供已准备好的发行目录和从独立可信渠道得到的 `SHA256SUMS` 文件摘要。不得将待验目录中临时计算的摘要当作独立信任依据。脚本只读取下表所列文件。

| 文件 | 核验内容 |
| --- | --- |
| `SHA256SUMS` | 与独立 SHA-256 完全一致，文件条目不重复 |
| `hopaxis-drivers.json` | Realm 和 GOST 的预期版本 |
| `hopaxis-linux-<arch>` | 文件摘要、ELF 类别及机器类型、实际运行版本 |
| `hopaxis-drivers-linux-<arch>.tar.gz` | 已核验归档中的两个程序及对应许可证 |
| `hopaxis-docker-linux-<arch>.tar.gz` | 单架构导出包的标签、系统与架构、入口、运行用户、配置和层摘要，以及三个程序与原生文件是否逐件一致 |

## 运行

从仓库根目录执行。将环境变量替换为已经批准的发行目录及其独立清单摘要，报告文件需使用一个新路径。

```sh
python3 -B scripts/test_release_arch.py \
  --packages "$TRUSTED_RELEASE_DIRECTORY" \
  --sha256 "$APPROVED_MANIFEST_SHA256" \
  --work bin/release-arch \
  --report bin/release-arch/dev-result.json
```

默认版本是 `dev`。正式版使用 `--version "$APPROVED_VERSION"`，版本格式为 `v2.x.y`。如需只验收某些架构，追加 `--arch amd64 --arch armv7` 等参数。未指定 `--report` 时只显示各架构的通过结果。工作目录需位于本机且允许 Docker 只读挂载其中的临时目录。

## 实际检查

1. 先按独立摘要校验发布清单和所有选中制品。读取归档时只处理受限的普通文件和目录，拒绝路径跳转、符号链接、重复文件名和异常大小。不会在宿主执行 ELF 或将发行镜像加载到 Docker。
2. 固定本地载体镜像 ID。每次只挂载单个架构已核验的三个公开程序和仓库内的测试脚本。容器设置 `--network none`、`--pull never`、`--read-only`、`--user 65532:65532`、`--cap-drop ALL` 和 `no-new-privileges`，只使用容器回环地址，不发布端口。脚本不下载文件、安装宿主软件、修改镜像标签或变更 binfmt。
3. 控制器未登录请求应返回 HTTP 401。测试读取本次临时控制器的公开 CA，校验证书和公钥指纹。首次登录后，未完成初始化时访问节点安装包应返回 HTTP 428。完成改密后检查原会话失效，重新登录并复核指纹，再申请一次性令牌。Node 通过 mTLS 登记并上报两个外置驱动。`node-status --drivers` 必须返回在线，错误指纹必须被拒绝。
4. 分别为原生、Realm、GOST 建立实际转发计划。每条路径回显 65,536 字节随机 TCP 数据和 1,200 字节随机 UDP 数据并逐字节核对。删除一次性登记文件，重启 Node，检查同一注册身份及配置版本的最新心跳，再复测三条路径。
5. 私密文件只写入容器内的临时内存文件系统，凭据不作为命令行参数，不转发控制器或节点日志。报告只保存核验摘要、运行版本、检查结果和流量计数。容器退出后清理本次临时文件。

## 判读与边界

- 如果清单摘要、文件、版本或 Docker 归档不匹配，请核对同一批次的原始制品和独立审批记录。
- 如提示本机 Docker 连接、镜像或 `version_*` 阶段不可用，先核对本机 Unix 套接字、已准备的镜像和仿真能力。脚本不会为缺少的架构安装模拟器或跳过测试。
- Docker 归档采用仓库打包脚本生成的单架构 `manifest.json` 和 `blobs/sha256/` 格式。运行时直接使用核验一致的独立程序。此测试覆盖当前宿主内核或仿真条件下的用户态行为。物理设备兼容性、真实 Linux 安装、自启、Docker 或 Compose 镜像加载、跨机网络和吞吐量需另行验证，可参考[隔离 Linux 实验室](linux-node-lab.md)和[节点安装包验收](node-packages.md)。

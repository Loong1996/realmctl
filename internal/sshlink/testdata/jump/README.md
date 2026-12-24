# 无公网 IX 的 SSH 生命周期测试

仅用于本地 ARM64 Docker。初次构建从 Debian 源安装 QEMU、Linux 内核、OpenSSH、systemd 等。运行时使用 Docker 内部网络，不发布宿主端口，不挂载任何用户数据、用户 SSH 目录、生产凭据或 Docker 套接字。管理端和跳板容器只读挂载测试套件自动建立的临时目录。密钥在容器内部临时生成，测试结束移除容器和专用内部网络。

在仓库根目录准备可信的 v0.3.0 至 v0.6.0 ARM64 程序和官方 Realm 2.9.6 ARM64 原始压缩包。管理端会再次核对固定摘要。Linux 来宾在 QEMU 软件模拟中启动，建议为 Docker 留出至少 4 GiB 内存、6 GiB 磁盘。

```sh
lab=internal/sshlink/testdata/jump
work=$(mktemp -d)
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath \
  -ldflags '-s -w -X realmctl/internal/version.Version=v0.6.1' \
  -o "$work/realmctl" ./cmd/realmctl
docker build -t realmctl-jump:lab "$lab"
python3 "$lab/run.py" --image realmctl-jump:lab \
  --candidate "$work/realmctl" --realm-archive "$REALM_ARM64_ARCHIVE"
python3 "$lab/run.py" --image realmctl-jump:lab \
  --candidate "$work/realmctl" --realm-archive "$REALM_ARM64_ARCHIVE" \
  --previous "$PREVIOUS_ARM64_BINARY"
python3 "$lab/run.py" --image realmctl-jump:lab \
  --candidate "$work/realmctl" --realm-archive "$REALM_ARM64_ARCHIVE" --password
```

先确认管理端不能直连 IX。该机的 22 只通过跳板本机回环的 2223 进入，前置机 2222 只允许转发到这一目的地。`-J` 使用不同的账号和密钥，两端都必须在 `known_hosts` 中。首先验证全新安装。传 `--previous` 时再用旧版管理端和原生 ProxyJump 安装旧程序，保留配对、应用授权、规则和配额，切换到当前构建及清单跳板。测试涵盖真实 systemd 安装、自检、管理端升级、IX 预览与升级、手工回滚、TCP 回显、禁用和启用、撤销跳板和清除路线。虚拟机不具备出站访问 GitHub 的条件。

`--password` 分别为跳板和目标生成随机密码，并独立核对两端的 SSH 公钥。测试还会在隔离来宾中执行仓库里的 `install.sh`。使用当前程序的固定版本和 SHA-256，重复启用面板、核心和独立 API，核对两个进程未重启，测试登录口令、固定账号、API 隔离、服务重启、开机自启与卸载。该模式需要候选程序的版本字符串符合 `vX.Y.Z`。

不要单独在宿主机运行 `boot.sh`、`web_service.py` 或 `manage.py`。手工中断后只检查本次运行创建的 `rctl-ix-<随机值>` 网络及两个同前缀容器。

## 接管旧安装

使用 `--adopt` 和 `--previous` 在隔离来宾中按手动安装方式建立旧服务。实际 SSH 安装和批量升级必须拒绝覆盖。接管预检应发现原目录并保持程序、配置和服务进程不变。测试验证原地升级、已有规则、私有配置快照、自动配对、同版本重复接管、回滚和后续普通升级。

```sh
python3 "$lab/run.py" --image realmctl-jump:lab \
  --candidate "$work/realmctl" --realm-archive "$REALM_ARM64_ARCHIVE" \
  --previous "$PREVIOUS_ARM64_BINARY" --adopt --custom-data --fail-once
```

- `--custom-data` 使用带空格的安装目录和独立数据目录。
- `--fail-once` 只在临时来宾中更改 systemd 测试单元，先验证过期预览被拒绝，再让新程序第一次启动失败，核对自动恢复旧程序且未配对，最后移除模拟故障并继续。
- 可组合 `--password` 和 `--browser-image <本机镜像:标签>` 使用主机密钥已核对的两层 SSH 密码登录，在真实 Firefox 面板完成接管和回滚。浏览器镜像需要 node 非特权用户、Python 3、Playwright 及 Firefox。浏览器复用测试管理容器的隔离网络，仅只读挂载测试文件，密码通过标准输入提供。不要在生产机上执行测试脚本。

## 禁用目标机的 SSH 端口转发

`--no-forward` 在隔离来宾首次启动前设置 `AllowTcpForwarding no`。前置机只能连接目标机的 SSH 端口。测试比较来宾 sshd 的有效策略、配置文件摘要和主进程 PID，检查实际配对所选的传输方式、管理权限、真实转发与回滚。旧版回滚后不能用专用会话，重新升级后需能沿用原授权。

```sh
python3 "$lab/run.py" --image realmctl-jump:lab \
  --candidate "$work/realmctl" --realm-archive "$REALM_ARM64_ARCHIVE" --no-forward
python3 "$lab/run.py" --image realmctl-jump:lab \
  --candidate "$work/realmctl" --realm-archive "$REALM_ARM64_ARCHIVE" \
  --previous "$V060_ARM64_BINARY" --adopt --password --no-forward --retry-pairing \
  --browser-image "$BROWSER_IMAGE"
```

`--retry-pairing` 先在 v0.6.0 上创建三条规则和一次真实失败的配对，再更新管理端。指定浏览器镜像时通过 Firefox 的「继续配对」恢复，确认只选择失败的主机和原权限。最后重启管理端，验证不必重新配对。测试只在第一个用例中使用系统 OpenSSH 密钥，第二个用例使用临时密码。

## 从添加服务器开始

在本地测试中加上 `--guided --browser-image "$BROWSER_IMAGE"`，可通过 Firefox 点击「添加服务器 → 通过 SSH 添加」，新机配合 `--password` 时，浏览器从零添加目标，独立核对主机指纹并使用一次性实验密码，检查后确认安装和配对。手工安装的旧版复用已保存的 SSH 身份，检查后直接进入接管预览。两种测试均可与 `--password --no-forward` 组合。

```sh
python3 "$lab/run.py" --image realmctl-jump:lab \
  --candidate "$work/realmctl" --realm-archive "$REALM_ARM64_ARCHIVE" \
  --password --no-forward --guided --browser-image "$BROWSER_IMAGE"
python3 "$lab/run.py" --image realmctl-jump:lab \
  --candidate "$work/realmctl" --realm-archive "$REALM_ARM64_ARCHIVE" \
  --previous "$V060_ARM64_BINARY" --adopt --password --no-forward \
  --guided --browser-image "$BROWSER_IMAGE"
```

在 v0.11.0 及以后版本，`--guided --password` 的全新安装测试会在 Firefox 初次填写「东京中转 · 01」，核对配对后的服务器名称和 SSH 别名，并用同一名称测试移除和恢复跳板。`--no-forward` 场景验证目标机保持禁止 SSH 端口转发。

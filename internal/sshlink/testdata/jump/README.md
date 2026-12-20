# 无公网 IX 的 SSH 生命周期测试

仅用于本地 ARM64 Docker。初次构建从 Debian 源安装 QEMU、Linux 内核、OpenSSH、systemd 等。运行时使用 Docker 内部网络，不发布宿主端口，不挂载任何用户数据、用户 SSH 目录、生产凭据或 Docker 套接字。管理端和跳板容器只读挂载测试套件自动建立的临时目录。密钥在容器内部临时生成，测试结束移除容器和专用内部网络。

在仓库根目录准备可信的 v0.3.0 ARM64 程序和官方 Realm 2.9.6 ARM64 原始压缩包。管理端会再次核对固定摘要。Linux 来宾在 QEMU 软件模拟中启动，建议为 Docker 留出至少 4 GiB 内存、6 GiB 磁盘。

```sh
lab=internal/sshlink/testdata/jump
work=$(mktemp -d)
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath \
  -ldflags '-s -w -X realmctl/internal/version.Version=dev-jump' \
  -o "$work/realmctl" ./cmd/realmctl
docker build -t realmctl-jump:lab "$lab"
python3 "$lab/run.py" --image realmctl-jump:lab \
  --candidate "$work/realmctl" --realm-archive "$REALM_ARM64_ARCHIVE"
python3 "$lab/run.py" --image realmctl-jump:lab \
  --candidate "$work/realmctl" --realm-archive "$REALM_ARM64_ARCHIVE" \
  --previous "$PREVIOUS_ARM64_BINARY"
```

先确认管理端不能直连 IX。该机的 22 只通过跳板本机回环的 2223 进入，前置机 2222 只允许转发到这一目的地。`-J` 使用不同的账号和密钥，两端都必须在 `known_hosts` 中。首先验证全新安装。传 `--previous` 时再用旧版管理端和原生 ProxyJump 安装旧程序，保留配对、应用授权、规则和配额，切换到当前构建及清单跳板。测试涵盖真实 systemd 安装、自检、管理端升级、IX 预览与升级、手工回滚、TCP 回显、禁用和启用、撤销跳板和清除路线。虚拟机不具备出站访问 GitHub 的条件。

不要单独在宿主机运行 `boot.sh` 或 `manage.py`。手工中断后只检查本次运行创建的 `rctl-ix-<随机值>` 网络及两个同前缀容器。
